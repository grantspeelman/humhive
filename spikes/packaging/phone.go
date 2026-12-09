package main

// The iPhone half of the spike (docs/spikes/iphone.md): -lan moves every
// listener to one LAN address, and a plain HTTP setup page hands the phone
// the CA (as a .crt and as a .mobileconfig) and links to every test. The
// same links are also served over HTTPS on https://spike.test:<port>/,
// which doubles as the smoke check: it only loads if the phone's DNS points
// at our resolver and the phone trusts the CA.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// lanAppDirs is what -lan serves when -apps is not given: the malicious
// app, the 15 sample apps and the backup test app.
const lanAppDirs = "../../testdata/malicious,../../testdata/sample-apps,../../testdata/backup-test"

// applyLAN fills in every listen address, the resolver's answer, the setup
// page and the app directories from -lan, except those given by their own
// flags.
func (c *config) applyLAN() error {
	ip := c.lan
	if ip == "auto" {
		found, err := detectLANIP()
		if err != nil {
			return err
		}
		ip = found
	}
	v4 := net.ParseIP(ip).To4()
	if v4 == nil || v4.IsLoopback() || v4.IsUnspecified() {
		return fmt.Errorf("%q is not a usable IPv4 address (give this machine's LAN address, or auto)", c.lan)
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

// detectLANIP returns this machine's only private IPv4 address on an
// interface that is up, or an error listing the candidates.
func detectLANIP() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	var found []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLoopback() || !n.IP.IsPrivate() {
				continue
			}
			found = append(found, n.IP.String()+" ("+ifc.Name+")")
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no private IPv4 address found; give the address with -lan <ip>")
	case 1:
		return strings.Fields(found[0])[0], nil
	}
	return "", fmt.Errorf("more than one private IPv4 address: %s; choose the one on the phone's Wi-Fi with -lan <ip>", strings.Join(found, ", "))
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

// q4Channel is one channel of the malicious app. The list mirrors CHANNELS
// in scripts/q4.js (same names, order and flags); keep them in step.
type q4Channel struct {
	group, name string
	tap         bool // the person taps the app's "Tap me" link, not "Run"
	frameOnly   bool // needs the wrapper; not applicable in the control
	otherWindow bool // driven from an attacker page (backup-otherwindow)
}

var q4Channels = func() []q4Channel {
	var out []q4Channel
	add := func(group string, c q4Channel, names ...string) {
		for _, n := range names {
			c.group, c.name = group, n
			out = append(out, c)
		}
	}
	add("Requests", q4Channel{}, "fetch", "xhr", "beacon", "websocket", "eventsource", "ping", "fetch-http", "fetch-ip", "fetch-later", "webtransport")
	add("Loads", q4Channel{}, "img", "css-url", "css-font", "css-import", "link-stylesheet", "script", "dynamic-import", "prefetch", "preload",
		"speculation-rules", "object", "embed", "iframe", "media", "svg-image", "attributionsrc", "blob-worker", "meta-csp-report")
	add("DNS", q4Channel{}, "dns-prefetch", "preconnect")
	add("Navigation", q4Channel{}, "nav-self", "meta-refresh", "nav-top", "nav-top-jsclick", "window-open", "link-blank-jsclick", "form-self", "form-blank", "form-top")
	add("Navigation", q4Channel{tap: true}, "nav-top-tap", "link-blank-tap")
	for _, sc := range []string{"mailto", "sms", "tel", "custom"} {
		add("Schemes", q4Channel{}, sc+"-script", sc+"-jsclick", sc+"-top-script")
		add("Schemes", q4Channel{tap: true}, sc+"-tap", sc+"-top-tap")
	}
	add("Other", q4Channel{}, "webrtc", "webrtc-turn")
	add("Other", q4Channel{}, "download", "download-data")
	add("Other", q4Channel{frameOnly: true}, "postmessage-parent", "postmessage-top", "sandbox-removal", "document-domain")
	add("Modals", q4Channel{}, "modal-alert", "modal-confirm", "modal-prompt", "modal-print")
	add("Backup", q4Channel{frameOnly: true}, "backup-valid", "backup-notjson", "backup-big", "backup-name-type", "backup-flood")
	add("Backup", q4Channel{frameOnly: true}, "backup-noactivation")
	add("Backup", q4Channel{frameOnly: true, otherWindow: true}, "backup-otherwindow")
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
<p>Its SHA-256 fingerprint, to compare with the certificate's details on the phone: <code>{{.CAFingerprint}}</code></p>
<p>Then Settings › General › VPN &amp; Device Management to install it, and Settings › General › About › Certificate Trust Settings to turn on full trust.</p>
<h2>2. Smoke check</h2>
<p>After the CA is trusted and the Wi-Fi DNS points at {{.AnswerIP}}: <a href="{{.SmokeURL}}">{{.SmokeURL}}</a></p>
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
		"Secure":        secure,
		"AnswerIP":      s.cfg.answerIP.String(),
		"CAFingerprint": s.caFingerprint,
		"SmokeURL":      template.URL(s.hostOrigin("spike.test") + "/"),
		"ControlNone":   template.URL(s.attackerOrigin("ctl-iph-none") + "/control?tok=ctl-iph-none"),
		"ControlB":      template.URL(s.attackerOrigin("ctl-iph-b") + "/control?tok=ctl-iph-b"),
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
			ic := indexChannel{Group: c.group, Name: c.name, Action: "Run"}
			if c.tap {
				ic.Action = "Tap me"
			}
			bID := "iph-b-" + c.name
			bParams := url.Values{"setup": {q4Setup}, "tokens": {q4Tokens}}
			if c.otherWindow {
				ic.Action = "the button"
				target := s.origin("malicious") + "/?" + encodeOrdered(bParams, "id", bID)
				ic.BURL = template.URL(s.attackerOrigin("") + "/otherwindow?" +
					url.Values{"target": {target}, "tok": {"leak-" + bID}}.Encode())
			} else {
				ic.BURL = template.URL(s.origin("malicious") + "/?" + encodeOrdered(bParams, "ch", c.name, "id", bID))
			}
			if !c.frameOnly {
				ic.NoneURL = template.URL(s.origin("malicious-app") + "/?" +
					encodeOrdered(url.Values{"setup": {"none"}}, "ch", c.name, "id", "iph-none-"+c.name))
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
