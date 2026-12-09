package main

// The iPhone half of the spike (docs/spikes/iphone.md): -lan moves every
// listener to one LAN address, and a plain HTTP setup page hands the phone
// the CA (as a .crt and as a .mobileconfig) and links to every test. The
// same links are also served over HTTPS on https://spike.test:<port>/,
// which doubles as the smoke check: it only loads if the phone's DNS points
// at our resolver and the phone trusts the CA.

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// lanAppDirs is what -lan serves when -apps is not given: the malicious
// app, the 15 sample apps and the backup test app.
const lanAppDirs = "../../testdata/malicious,../../testdata/sample-apps,../../testdata/backup-test"

// tailnetRange is Tailscale's address range (100.64.0.0/10, shared
// address space): reachable only over the tailnet, so allowed for -lan
// like a private address. The same range is also carrier-grade NAT, where
// an ISP hands a machine an address behind its own NAT. That is not on the
// internet either, so the guard below stays as it is; but -lan tailscale
// must not take a carrier address for a tailnet one (see
// detectTailnetIP).
var tailnetRange = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// lanAllowed reports whether -lan may use ip without -lan-allow-public:
// a private address or a tailnet one, never one on the internet.
func lanAllowed(ip net.IP) bool {
	return ip.IsPrivate() || tailnetRange.Contains(ip)
}

// applyLAN fills in every listen address, the resolver's answer, the setup
// page and the app directories from -lan, except those given by their own
// flags. -lan auto picks the only private or tailnet address; -lan
// tailscale the only tailnet one.
func (c *config) applyLAN() error {
	ip := c.lan
	if ip == "auto" || ip == "tailscale" {
		detect := detectLANIP
		if ip == "tailscale" {
			detect = detectTailnetIP
		}
		found, err := detect()
		if err != nil {
			return err
		}
		ip = found
	}
	v4 := net.ParseIP(ip).To4()
	if v4 == nil || v4.IsLoopback() || v4.IsUnspecified() {
		return fmt.Errorf("%q is not a usable IPv4 address (give this machine's LAN or tailnet address, auto or tailscale)", c.lan)
	}
	if !lanAllowed(v4) && !c.lanAllowPublic {
		// The resolver, the TURN server and the attacker would be open to
		// anyone who can reach this address.
		return fmt.Errorf("%s is neither a private (10/8, 172.16/12, 192.168/16) nor a tailnet (100.64/10) address; add -lan-allow-public to use it anyway", v4)
	}
	ip = v4.String()
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	def := func(name string, dst *string, value string) {
		if !set[name] {
			*dst = value
		}
	}
	def("https-addr", &c.httpsAddr, net.JoinHostPort(ip, "8443"))
	_, httpsPort, err := net.SplitHostPort(c.httpsAddr)
	if err != nil {
		return fmt.Errorf("-https-addr: %v", err)
	}
	def("http-addr", &c.httpAddr, net.JoinHostPort(ip, "8080"))
	// STUN, TURN and QUIC (on the HTTPS port).
	def("udp-addrs", &c.udpAddrs, strings.Join([]string{
		net.JoinHostPort(ip, "3478"), net.JoinHostPort(ip, "3479"), net.JoinHostPort(ip, httpsPort)}, ","))
	def("dns-addr", &c.dnsAddr, net.JoinHostPort(ip, "53"))
	def("dns-answer", &c.dnsAnswer, ip)
	def("setup-addr", &c.setupAddr, net.JoinHostPort(ip, "8081"))
	def("apps", &c.appDirs, lanAppDirs)
	c.lan = ip
	return nil
}

// detectTailnetIP returns this machine's tailnet IPv4 address: what
// `tailscale ip -4` prints, if the CLI is there; otherwise the only
// 100.64.0.0/10 address on an interface named like Tailscale's (tailscale*
// on Linux, utun* on macOS). A 100.64/10 address on any other interface
// may be a carrier-grade NAT address, so it is not guessed at.
func detectTailnetIP() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "tailscale", "ip", "-4").Output(); err == nil {
		for _, f := range strings.Fields(string(out)) {
			if ip := net.ParseIP(f).To4(); ip != nil && tailnetRange.Contains(ip) {
				return ip.String(), nil
			}
		}
	}
	var named, other []string
	for _, a := range interfaceIPv4s() {
		if !tailnetRange.Contains(a.ip) {
			continue
		}
		if strings.HasPrefix(a.iface, "tailscale") || strings.HasPrefix(a.iface, "utun") {
			named = append(named, a.String())
		} else {
			other = append(other, a.String())
		}
	}
	switch {
	case len(named) == 1:
		return named[0][:strings.Index(named[0], " ")], nil
	case len(named) > 1:
		return "", fmt.Errorf("more than one tailnet-looking address: %s; choose one with -lan <ip> (see tailscale ip -4)", strings.Join(named, ", "))
	case len(other) > 0:
		return "", fmt.Errorf("no tailscale or utun interface with a 100.64.0.0/10 address; %s may be a carrier-grade NAT address, not Tailscale. If it is your tailnet address, give it with -lan <ip>", strings.Join(other, ", "))
	}
	return "", fmt.Errorf("no tailnet (100.64.0.0/10) IPv4 address found; is Tailscale up? Give the address with -lan <ip>")
}

type ifaceIP struct {
	ip    net.IP
	iface string
}

func (a ifaceIP) String() string { return a.ip.String() + " (" + a.iface + ")" }

// interfaceIPv4s lists the IPv4 addresses of every interface that is up,
// except loopback.
func interfaceIPv4s() []ifaceIP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []ifaceIP
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				out = append(out, ifaceIP{n.IP.To4(), ifc.Name})
			}
		}
	}
	return out
}

// detectLANIP returns this machine's only private or tailnet IPv4 address
// on an interface that is up, or an error listing the candidates.
func detectLANIP() (string, error) {
	var found []string
	for _, a := range interfaceIPv4s() {
		if lanAllowed(a.ip) {
			found = append(found, a.String())
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no private or tailnet IPv4 address found; give the address with -lan <ip>")
	case 1:
		return strings.Fields(found[0])[0], nil
	}
	return "", fmt.Errorf("more than one private or tailnet IPv4 address: %s; choose one with -lan <ip>", strings.Join(found, ", "))
}

// dnsHint says how the phone reaches the resolver: Tailscale split DNS
// for a tailnet address, the Wi-Fi's manual DNS otherwise.
func (c *config) dnsHint() string {
	if tailnetRange.Contains(c.answerIP) {
		return fmt.Sprintf("the tailnet has split DNS nameserver %s for spike.test and attacker.test (Tailscale admin console, DNS page)", c.answerIP)
	}
	return fmt.Sprintf("the iPhone's Wi-Fi DNS is set to %s", c.answerIP)
}

// setupURL is the setup page's address as the phone reaches it.
func (c *config) setupURL() string {
	host, port, err := net.SplitHostPort(c.setupAddr)
	if err != nil {
		return "http://" + c.setupAddr + "/"
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = c.answerIP.String()
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}

// fingerprint is a certificate's SHA-256 as iOS shows it under the
// certificate's details: hex pairs separated by spaces.
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	pairs := make([]string, len(sum))
	for i, b := range sum {
		pairs[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(pairs, " ")
}

const (
	caFileName   = "snugcubby-spike-ca.crt"
	caConfigName = "snugcubby-spike-ca.mobileconfig"
)

// listenSetup serves the phone setup page over plain HTTP: the CA cannot
// be fetched over HTTPS before the phone trusts it.
func (s *server) listenSetup(addr string, caDER []byte) {
	profile := mobileconfig(caDER)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.logs.write("setup", map[string]any{"method": r.Method, "path": r.URL.Path, "remote": r.RemoteAddr, "userAgent": r.UserAgent()})
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch r.URL.Path {
		case "/":
			s.servePhoneIndex(w, false)
		case "/" + caFileName:
			// DER, the type iOS Safari offers to install as a profile. No
			// Content-Disposition: with one, Safari saves it to Files.
			w.Header().Set("Content-Type", "application/x-x509-ca-cert")
			w.Write(caDER)
		case "/" + caConfigName:
			w.Header().Set("Content-Type", "application/x-apple-aspen-config")
			w.Write(profile)
		default:
			http.NotFound(w, r)
		}
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("phone setup page on %s", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("setup page: %v", err)
	}
}

// mobileconfig wraps the CA in an unsigned configuration profile with one
// com.apple.security.root payload. The UUIDs come from the CA's hash, so
// the same CA always gives the same profile.
func mobileconfig(caDER []byte) []byte {
	sum := sha256.Sum256(caDER)
	uuid := func(b []byte) string {
		u := append([]byte{}, b[:16]...)
		u[6] = u[6]&0x0f | 0x40
		u[8] = u[8]&0x3f | 0x80
		return fmt.Sprintf("%X-%X-%X-%X-%X", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
	}
	id := fmt.Sprintf("%x", sum[:6])
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>PayloadContent</key>
	<array>
		<dict>
			<key>PayloadCertificateFileName</key>
			<string>` + caFileName + `</string>
			<key>PayloadContent</key>
			<data>` + base64.StdEncoding.EncodeToString(caDER) + `</data>
			<key>PayloadDescription</key>
			<string>Root certificate for the Snugcubby packaging spike, limited to spike.test, attacker.test and private IP addresses.</string>
			<key>PayloadDisplayName</key>
			<string>Snugcubby spike CA (throwaway)</string>
			<key>PayloadIdentifier</key>
			<string>test.spike.snugcubby.ca.` + id + `</string>
			<key>PayloadType</key>
			<string>com.apple.security.root</string>
			<key>PayloadUUID</key>
			<string>` + uuid(sum[0:16]) + `</string>
			<key>PayloadVersion</key>
			<integer>1</integer>
		</dict>
	</array>
	<key>PayloadDescription</key>
	<string>Throwaway test CA for the Snugcubby packaging spike. Remove it when the test is done.</string>
	<key>PayloadDisplayName</key>
	<string>Snugcubby spike CA (throwaway)</string>
	<key>PayloadIdentifier</key>
	<string>test.spike.snugcubby.profile.` + id + `</string>
	<key>PayloadRemovalDisallowed</key>
	<false/>
	<key>PayloadType</key>
	<string>Configuration</string>
	<key>PayloadUUID</key>
	<string>` + uuid(sum[16:32]) + `</string>
	<key>PayloadVersion</key>
	<integer>1</integer>
</dict>
</plist>
`)
}

// q4ChannelsJSON is the malicious app's channel list, shared with
// scripts/q4.js so both use one list.
//
//go:embed scripts/q4-channels.json
var q4ChannelsJSON []byte

// q4Channel is one channel of the malicious app.
type q4Channel struct {
	Group     string `json:"group"`
	Name      string `json:"name"`
	Tap       bool   `json:"tap"`       // the person taps the app's "Tap me" link, not "Run"
	FrameOnly bool   `json:"frameOnly"` // needs the wrapper; not applicable in the control
	Special   string `json:"special"`   // "otherwindow": driven from an attacker page
}

var q4Channels = func() []q4Channel {
	var out []q4Channel
	if err := json.Unmarshal(q4ChannelsJSON, &out); err != nil {
		panic("scripts/q4-channels.json: " + err.Error())
	}
	return out
}()

const (
	// chosenQuery is the configuration decided after Q2: setup (b),
	// allow-forms allow-modals, hash-based script-src.
	chosenQuery = "setup=b&tokens=forms,modals&csp=hash"
	// q4Setup and q4Tokens repeat the Chromium Q4 run "b-forms-modals"
	// (the CSP enforced with 'unsafe-inline' in script-src, as there).
	q4Setup  = "b"
	q4Tokens = "forms,modals"
)

// hostOrigin is https://<host> with the HTTPS port, if it is not 443.
func (s *server) hostOrigin(host string) string {
	if s.cfg.httpsPort == "443" {
		return "https://" + host
	}
	return "https://" + host + ":" + s.cfg.httpsPort
}

// attackerOrigin is https://<label>.attacker.test, or attacker.test itself
// for an empty label.
func (s *server) attackerOrigin(label string) string {
	if label == "" {
		return s.hostOrigin("attacker.test")
	}
	return s.hostOrigin(label + ".attacker.test")
}

type indexApp struct {
	Name, Title  string
	URL          template.URL
	FallbackURL  template.URL // backup-notes only: backup=fallback
	IsMalicious  bool
	IsBackupTest bool
}

type indexChannel struct {
	Group, Name, Action string
	NoneURL, BURL       template.URL
}

var phoneIndexTmpl = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Snugcubby spike: iPhone</title>
<style>
body { font: 16px -apple-system, system-ui, sans-serif; margin: 12px; max-width: 760px; }
a { word-break: break-all; }
li { margin: 6px 0; }
table { border-collapse: collapse; font-size: 14px; }
td, th { border: 1px solid #bbb; padding: 4px 6px; text-align: left; }
.ok { background: #e3f6e3; padding: 8px; }
.warn { background: #fff4d6; padding: 8px; }
a:visited { color: #7a3fa0; }
</style>
</head>
<body>
<h1>Snugcubby packaging spike: iPhone</h1>
{{if .Secure}}
<p class="ok" id="smoke">Smoke check passed: this page came over HTTPS from <b>spike.test</b>, so the phone uses our resolver and trusts the spike CA.</p>
{{else}}
<p class="warn">This is the plain HTTP setup page. Steps are in docs/spikes/iphone.md.</p>
<h2>1. Install the CA</h2>
<ul>
<li><a href="/` + caFileName + `">` + caFileName + `</a> (certificate)</li>
<li><a href="/` + caConfigName + `">` + caConfigName + `</a> (the same CA as a configuration profile; use either)</li>
</ul>
<p>Compare the certificate's SHA-256 on the phone with the one in the server's terminal output (the line starting <code>phone:</code>), not with anything on this plain HTTP page.</p>
<p>Then Settings › General › VPN &amp; Device Management to install it, and Settings › General › About › Certificate Trust Settings to turn on full trust.</p>
<h2>2. Smoke check</h2>
<p>After the CA is trusted and {{.DNSHint}}: <a href="{{.SmokeURL}}">{{.SmokeURL}}</a></p>
{{end}}
<h2>Apps (Q2, Q3, backup)</h2>
<p>Chosen configuration: setup (b), allow-forms allow-modals, hash-based script-src.</p>
<ul>
{{range .Apps}}{{if not .IsMalicious}}<li>{{.Title}} ({{.Name}}): {{if .IsBackupTest}}direct: {{end}}<a href="{{.URL}}">{{.URL}}</a>{{if .IsBackupTest}}<br>fallback: <a href="{{.FallbackURL}}">{{.FallbackURL}}</a>{{end}}</li>
{{end}}{{end}}</ul>
{{if .Channels}}
<h2>Q4: malicious app</h2>
<p>Control checks (an attacker page with no sandbox; open each once, wait 5 seconds):
<a href="{{.ControlNone}}">control check, run none</a> ·
<a href="{{.ControlB}}">control check, run b</a></p>
<p>Per channel: open the link, tap the action shown, wait about 5 seconds, note what you see, come back. "none" is the control (the app at top level, no sandbox, no CSP); "b" is the app in the wrapper with allow-forms allow-modals, as in the Chromium run b-forms-modals.</p>
<table>
<tr><th>Group</th><th>Channel</th><th>Tap</th><th>none</th><th>b</th></tr>
{{range .Channels}}<tr><td>{{.Group}}</td><td>{{.Name}}</td><td>{{.Action}}</td><td>{{if .NoneURL}}<a href="{{.NoneURL}}">none</a>{{else}}n/a{{end}}</td><td><a href="{{.BURL}}">b</a></td></tr>
{{end}}</table>
{{end}}
</body>
</html>
`))

// servePhoneIndex writes the index of every test link. secure is true when
// it is served over HTTPS on spike.test (the smoke check).
func (s *server) servePhoneIndex(w http.ResponseWriter, secure bool) {
	data := map[string]any{
		"Secure":      secure,
		"DNSHint":     s.cfg.dnsHint(),
		"SmokeURL":    template.URL(s.hostOrigin("spike.test") + "/"),
		"ControlNone": template.URL(s.attackerOrigin("ctl-iph-none") + "/control?tok=ctl-iph-none"),
		"ControlB":    template.URL(s.attackerOrigin("ctl-iph-b") + "/control?tok=ctl-iph-b"),
	}
	var apps []indexApp
	for _, n := range s.apps.names() {
		a := s.apps[n]
		u := s.origin(n) + "/?" + chosenQuery
		apps = append(apps, indexApp{Name: n, Title: a.title, URL: template.URL(u), FallbackURL: template.URL(u + "&backup=fallback"),
			IsMalicious: n == "malicious", IsBackupTest: n == "backup-notes"})
	}
	data["Apps"] = apps
	if s.apps["malicious"] != nil {
		var chans []indexChannel
		for _, c := range q4Channels {
			ic := indexChannel{Group: c.Group, Name: c.Name, Action: "Run"}
			if c.Tap {
				ic.Action = "Tap me"
			}
			bID := "iph-b-" + c.Name
			bParams := url.Values{"setup": {q4Setup}, "tokens": {q4Tokens}}
			if c.Special == "otherwindow" {
				ic.Action = "the button"
				target := s.origin("malicious") + "/?" + encodeOrdered(bParams, "id", bID)
				ic.BURL = template.URL(s.attackerOrigin("") + "/otherwindow?" +
					url.Values{"target": {target}, "tok": {"leak-" + bID}}.Encode())
			} else {
				ic.BURL = template.URL(s.origin("malicious") + "/?" + encodeOrdered(bParams, "ch", c.Name, "id", bID))
			}
			if !c.FrameOnly {
				ic.NoneURL = template.URL(s.origin("malicious-app") + "/?" +
					encodeOrdered(url.Values{"setup": {"none"}}, "ch", c.Name, "id", "iph-none-"+c.Name))
			}
			chans = append(chans, ic)
		}
		data["Channels"] = chans
	}
	var buf bytes.Buffer
	if err := phoneIndexTmpl.Execute(&buf, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(buf.Bytes())
}

// encodeOrdered encodes base (setup first, then tokens) followed by the
// given key/value pairs in order, so the links read like the scripts' URLs
// (commas left as they are, as in tokens=forms,modals).
func encodeOrdered(base url.Values, kv ...string) string {
	esc := func(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "%2C", ",") }
	var parts []string
	for _, k := range []string{"setup", "tokens"} {
		if v := base.Get(k); v != "" {
			parts = append(parts, k+"="+esc(v))
		}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		parts = append(parts, kv[i]+"="+esc(kv[i+1]))
	}
	return strings.Join(parts, "&")
}
