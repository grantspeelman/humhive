// Command spikeserver is the throwaway server for the packaging spike
// (docs/spikes/packaging.md). It serves:
//
//   - each app's wrapper page on <app>.spike.test and its app document on
//     <app>-app.spike.test (setup b) or <app>.spike.test/app/ (setup a);
//   - an "attacker" on attacker.test and *.attacker.test (a different site
//     from the apps) that logs every request, over HTTPS and plain HTTP;
//   - UDP listeners that log every packet (STUN and TURN for WebRTC, and
//     QUIC);
//   - an optional plain DNS resolver (-dns-addr) that answers spike.test and
//     attacker.test names with -dns-answer, refuses everything else and logs
//     every query;
//   - with -setup-addr (or -lan), a plain HTTP page for a phone: the CA as
//     a .crt and a .mobileconfig, and links to every test (phone.go).
//
// All HTTPS hosts share one port. Apps and attacker have separate leaf
// certificates, signed by a CA that is generated on first start and kept
// in -state. By default everything listens on loopback only; -lan <ip>
// moves every listener to that LAN address for the iPhone run.
package main

import (
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type config struct {
	httpsAddr string
	httpAddr  string
	udpAddrs  string
	dnsAddr   string
	dnsAnswer string
	appDirs   string
	vendorDir string
	stateDir  string
	logDir    string
	setupAddr string
	lan       string
	// lanAllowPublic lets -lan use an address that is neither private nor
	// a tailnet one.
	lanAllowPublic bool
	httpsPort      string
	answerIP       net.IP
}

func main() {
	var c config
	flag.StringVar(&c.httpsAddr, "https-addr", "127.0.0.1:8443", "HTTPS listen address for every *.spike.test host")
	flag.StringVar(&c.httpAddr, "http-addr", "127.0.0.1:8080", "plain HTTP listen address (attacker only)")
	flag.StringVar(&c.udpAddrs, "udp-addrs", "127.0.0.1:3478,127.0.0.1:3479,127.0.0.1:8443", "comma-separated UDP addresses that log every packet (STUN, TURN, QUIC)")
	flag.StringVar(&c.dnsAddr, "dns-addr", "", "optional plain DNS (UDP) listen address, e.g. :53 for a phone")
	flag.StringVar(&c.dnsAnswer, "dns-answer", "127.0.0.1", "IPv4 address returned for spike.test and attacker.test names")
	flag.StringVar(&c.appDirs, "apps", "../../testdata/malicious", "comma-separated directories of <app>.html files to serve")
	flag.StringVar(&c.vendorDir, "vendor", ".vendor", "directory of vendored libraries and their manifest.json (from scripts/vendor.js)")
	flag.StringVar(&c.stateDir, "state", ".state", "directory for the generated CA and leaf certificates")
	flag.StringVar(&c.logDir, "logdir", "results/logs", "directory for the JSON-lines logs")
	flag.StringVar(&c.setupAddr, "setup-addr", "", "optional plain HTTP listen address for the phone setup page (CA download and test links)")
	flag.StringVar(&c.lan, "lan", "", "phone mode: a private or tailnet IPv4 address of this machine, auto (the only one) or tailscale (the only 100.64.0.0/10 one); every listener, the resolver's answer and the setup page (port 8081) use it, unless set by their own flags")
	flag.BoolVar(&c.lanAllowPublic, "lan-allow-public", false, "let -lan use an address that is neither private nor tailnet (puts the resolver, TURN and attacker on it)")
	flag.Parse()

	if c.lan != "" {
		if err := c.applyLAN(); err != nil {
			log.Fatalf("-lan: %v", err)
		}
	}

	c.answerIP = net.ParseIP(c.dnsAnswer).To4()
	if c.answerIP == nil {
		log.Fatalf("-dns-answer %q is not an IPv4 address", c.dnsAnswer)
	}
	_, port, err := net.SplitHostPort(c.httpsAddr)
	if err != nil {
		log.Fatalf("-https-addr: %v", err)
	}
	c.httpsPort = port

	if err := os.MkdirAll(c.logDir, 0o755); err != nil {
		log.Fatal(err)
	}
	logs := newLogs(c.logDir)

	certs, err := loadOrCreateCerts(c.stateDir)
	if err != nil {
		log.Fatalf("certificates: %v", err)
	}

	apps, err := loadApps(strings.Split(c.appDirs, ","))
	if err != nil {
		log.Fatalf("apps: %v", err)
	}

	s := &server{cfg: c, logs: logs, apps: apps, caFingerprint: fingerprint(certs.caDER)}
	libs, err := loadVendored(c.vendorDir)
	if err != nil {
		log.Fatalf("vendored libraries: %v", err)
	}
	if err := s.packAll(libs); err != nil {
		log.Fatalf("packager: %v", err)
	}

	for _, addr := range strings.Split(c.udpAddrs, ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			go s.listenUDP(addr)
		}
	}
	if c.dnsAddr != "" {
		go s.listenDNS(c.dnsAddr)
	}
	if c.setupAddr != "" {
		go s.listenSetup(c.setupAddr, certs.caDER)
	}

	go func() {
		plain := &http.Server{Addr: c.httpAddr, Handler: http.HandlerFunc(s.serveAttackerPlain), ReadHeaderTimeout: 10 * time.Second}
		log.Printf("attacker plain HTTP on %s", c.httpAddr)
		if err := plain.ListenAndServe(); err != nil {
			log.Fatalf("plain HTTP: %v", err)
		}
	}()

	appTLS := &tls.Config{Certificates: []tls.Certificate{certs.app}, NextProtos: []string{"h2", "http/1.1"}}
	// The attacker speaks HTTP/1.1 only, so Chromium cannot pool one
	// attacker host's connection for another: each host shows up as its own
	// handshake in the TLS log.
	attackerTLS := &tls.Config{Certificates: []tls.Certificate{certs.attacker}, NextProtos: []string{"http/1.1"}}
	tlsConf := &tls.Config{
		// Logs the SNI of every handshake, so a preconnect that never sends
		// a request still shows up.
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			logs.write("tls", map[string]any{"sni": hello.ServerName, "remote": hello.Conn.RemoteAddr().String()})
			if isAttackerHost(strings.ToLower(hello.ServerName)) {
				return attackerTLS, nil
			}
			return appTLS, nil
		},
	}
	ln, err := tls.Listen("tcp", c.httpsAddr, tlsConf)
	if err != nil {
		log.Fatalf("HTTPS listen: %v", err)
	}
	log.Printf("HTTPS for *.spike.test on %s; apps: %s", c.httpsAddr, strings.Join(apps.names(), ", "))
	log.Printf("CA: %s; leaf SPKIs (for --ignore-certificate-errors-spki-list): %s", filepath.Join(c.stateDir, "ca.pem"), certs.spki)
	log.Printf("logs in %s", c.logDir)
	if c.lan != "" {
		log.Printf("phone: CA at %s; DNS: %s; CA SHA-256 %s", c.setupURL(), c.dnsHint(), s.caFingerprint)
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
