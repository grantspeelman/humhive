// Command spikeserver is the throwaway server for the packaging spike
// (docs/spikes/packaging.md). It serves:
//
//   - each app's wrapper page on <app>.spike.test and its app document on
//     <app>-app.spike.test (setup b) or <app>.spike.test/app/ (setup a);
//   - an "attacker" on attacker.spike.test and *.attacker.spike.test that
//     logs every request, over HTTPS and plain HTTP;
//   - UDP listeners that log every packet (STUN for WebRTC, and QUIC);
//   - a DNS-over-HTTPS resolver at https://127.0.0.1:<port>/dns-query that
//     answers *.spike.test with -dns-answer and logs every query, plus an
//     optional plain DNS listener for devices such as the iPhone.
//
// All HTTPS hosts share one port and one certificate, signed by a CA that
// is generated on first start and kept in -state.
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
	stateDir  string
	logDir    string
	httpsPort string
	answerIP  net.IP
}

func main() {
	var c config
	flag.StringVar(&c.httpsAddr, "https-addr", ":8443", "HTTPS listen address for every *.spike.test host")
	flag.StringVar(&c.httpAddr, "http-addr", ":8080", "plain HTTP listen address (attacker only)")
	flag.StringVar(&c.udpAddrs, "udp-addrs", ":3478,:8443", "comma-separated UDP addresses that log every packet (STUN, QUIC)")
	flag.StringVar(&c.dnsAddr, "dns-addr", "", "optional plain DNS (UDP) listen address, e.g. :53 for a phone")
	flag.StringVar(&c.dnsAnswer, "dns-answer", "127.0.0.1", "IPv4 address returned for *.spike.test")
	flag.StringVar(&c.appDirs, "apps", "../../testdata/malicious", "comma-separated directories of <app>.html files to serve")
	flag.StringVar(&c.stateDir, "state", ".state", "directory for the generated CA and leaf certificate")
	flag.StringVar(&c.logDir, "logdir", "results/logs", "directory for the JSON-lines logs")
	flag.Parse()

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

	s := &server{cfg: c, logs: logs, apps: apps}

	for _, addr := range strings.Split(c.udpAddrs, ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			go s.listenUDP(addr)
		}
	}
	if c.dnsAddr != "" {
		go s.listenDNS(c.dnsAddr)
	}

	go func() {
		plain := &http.Server{Addr: c.httpAddr, Handler: http.HandlerFunc(s.serveAttackerPlain), ReadHeaderTimeout: 10 * time.Second}
		log.Printf("attacker plain HTTP on %s", c.httpAddr)
		if err := plain.ListenAndServe(); err != nil {
			log.Fatalf("plain HTTP: %v", err)
		}
	}()

	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{certs.leaf},
		// Logs the SNI of every handshake, so a preconnect that never sends
		// a request still shows up.
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			logs.write("tls", map[string]any{"sni": hello.ServerName, "remote": hello.Conn.RemoteAddr().String()})
			return nil, nil
		},
		NextProtos: []string{"h2", "http/1.1"},
	}
	ln, err := tls.Listen("tcp", c.httpsAddr, tlsConf)
	if err != nil {
		log.Fatalf("HTTPS listen: %v", err)
	}
	log.Printf("HTTPS for *.spike.test on %s; apps: %s", c.httpsAddr, strings.Join(apps.names(), ", "))
	log.Printf("CA: %s; leaf SPKI (for --ignore-certificate-errors-spki-list): %s", filepath.Join(c.stateDir, "ca.pem"), certs.spki)
	log.Printf("logs in %s", c.logDir)
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
