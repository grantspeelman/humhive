package tailnet

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"tailscale.com/envknob"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/logtail"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
	"tailscale.com/types/logid"

	"github.com/grantspeelman/humhive/internal/core"
)

// domain is the node's ts.net name on the test control server.
const domain = "humhive.tail-test.ts.net"

// The tests here run tsnet against Tailscale's test control server, with an
// in-process DERP and STUN server, as tsnet's own tests do. Nothing reaches
// the internet: certificates are the tests' own (never Let's Encrypt).

// startControl starts a test control server whose tailnet's MagicDNS domain
// is magicDNS ("" for a tailnet without HTTPS certificates).
func startControl(t *testing.T, magicDNS string) (url string, control *testcontrol.Server) {
	t.Helper()
	// Don't use the host's network namespaces or socket marks (as tsnet's
	// tests do).
	netns.SetEnabled(false)
	t.Cleanup(func() { netns.SetEnabled(true) })
	control = &testcontrol.Server{
		DERPMap:        integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"),
		DNSConfig:      &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: magicDNS,
		Logf:           logger.Discard,
	}
	control.HTTPTestServer = httptest.NewServer(control)
	t.Cleanup(control.HTTPTestServer.Close)
	return control.HTTPTestServer.URL, control
}

// testServer returns a tsnet node for the test control server at url, in
// memory.
func testServer(t *testing.T, url, hostname string) *tsnet.Server {
	t.Helper()
	return &tsnet.Server{
		Dir:        filepath.Join(t.TempDir(), hostname),
		ControlURL: url,
		Hostname:   hostname,
		// An in-memory store needs an ephemeral node.
		Store:     new(mem.Store),
		Ephemeral: true,
		UserLogf:  logger.Discard,
	}
}

// syncBuffer is a bytes.Buffer safe to write from the node's goroutines
// while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// selfSigned returns a certificate for domain and a pool that trusts it.
func selfSigned(t *testing.T) (*tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// testCerts is the tests' certificate source: GetCertificate gives cert,
// and CertPair (the fetch Serve starts once it's up) records the domain
// asked for and returns what fetch does (nil for success).
type testCerts struct {
	cert  *tls.Certificate
	fetch func(ctx context.Context) error

	mu    sync.Mutex
	asked []string
}

func (c *testCerts) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return c.cert, nil
}

func (c *testCerts) CertPair(ctx context.Context, domain string) ([]byte, []byte, error) {
	c.mu.Lock()
	c.asked = append(c.asked, domain)
	c.mu.Unlock()
	if c.fetch == nil {
		return nil, nil, nil
	}
	return nil, nil, c.fetch(ctx)
}

func (c *testCerts) fetched() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.asked...)
}

// started is a node serving in the background.
type started struct {
	node *Node
	out  *syncBuffer
	// owners gets who the node reported it joined as.
	owners chan core.Person
	// done gets Serve's error.
	done   chan error
	cancel context.CancelFunc
}

// start runs node.Serve with handler in the background. The test's cleanup
// stops it.
func start(t *testing.T, node *Node, handler http.Handler) *started {
	t.Helper()
	out := &syncBuffer{}
	node.out = out
	ctx, cancel := context.WithCancel(t.Context())
	s := &started{node: node, out: out, owners: make(chan core.Person, 1), done: make(chan error, 1), cancel: cancel}
	joined := func(_ context.Context, p core.Person) error {
		s.owners <- p
		return nil
	}
	go func() { s.done <- node.Serve(ctx, handler, echoApp, joined) }()
	t.Cleanup(func() {
		cancel()
		s.wait(t)
	})
	return s
}

// wait returns Serve's error, once it has returned.
func (s *started) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.done:
		s.done <- err
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("Serve didn't return")
		return nil
	}
}

// eventually waits for cond, failing the test with what after 30 s.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// echoApp is the handler of the app on the port: it answers with the port
// and who is calling.
func echoApp(port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := core.CallerOf(r.Context())
		fmt.Fprintf(w, "app %d to %q, %v", port, c.Login, err)
	})
}

// echoHost answers with the request's Host.
var echoHost = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "host "+r.Host) })

func TestNewIsTheStoresNode(t *testing.T) {
	var out bytes.Buffer

	n := New("/state/humhive/tsnet", &out)

	s := n.server
	if s.Dir != "/state/humhive/tsnet" || s.Hostname != "humhive" || s.Store != nil || s.Ephemeral ||
		s.ControlURL != "" || s.AuthKey != "" || s.UserLogf == nil || s.Logf != nil {
		t.Errorf("New's server = %+v, want humhive with its state in the directory and tsnet's logs dropped", s)
	}
	if n.certs != nil || n.out != &out || n.Domain() != "" || n.LoginLink() != "" {
		t.Errorf("New = %+v, want Tailscale's certificates, out and no domain yet", n)
	}
}

// A second node on the tailnet (the phone) opens the store over HTTPS at its
// ts.net name.
func TestServesOverHTTPSOnTheTailnet(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, pool := selfSigned(t)
	certs := &testCerts{cert: cert}
	node := &Node{server: testServer(t, url, Hostname), certs: certs}

	s := start(t, node, echoHost)

	// The node has joined by the time it says where the store page is.
	where := "humhive: on your tailnet; the store page is at https://" + domain + "/\n"
	eventually(t, "the node to say where it is", func() bool { return strings.HasSuffix(s.out.String(), where) })
	if node.Domain() != domain {
		t.Errorf("Domain() = %q once the node said where it is, want %q", node.Domain(), domain)
	}
	joining := "humhive: joining your tailnet as " + Hostname + " (Tailscale state in " + node.server.Dir + ")\n"
	if out := s.out.String(); out != joining+where {
		t.Errorf("the node said %q, want that it's joining, then where it is", out)
	}
	// The certificate is fetched as soon as the node serves.
	eventually(t, "the certificate to be fetched", func() bool { return len(certs.fetched()) > 0 })
	if asked := certs.fetched(); asked[0] != domain {
		t.Errorf("certificate fetched for %q, want %q", asked[0], domain)
	}

	phone := testServer(t, url, "phone")
	defer phone.Close()
	if _, err := phone.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	ip4, _ := node.server.TailscaleIPs()
	// There's no MagicDNS resolver in tests: dial the node's address, and
	// name it in SNI and Host.
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return phone.Dial(ctx, network, net.JoinHostPort(ip4.String(), "443"))
		},
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: domain},
	}}
	var body []byte
	// The first request can race the nodes' connection to DERP.
	eventually(t, "a page over the tailnet", func() bool {
		resp, err := client.Get("https://" + domain + "/")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		body, _ = io.ReadAll(resp.Body)
		return true
	})
	if string(body) != "host "+domain {
		t.Errorf("the page = %q, want it served with Host %s", body, domain)
	}

	s.cancel()
	if err := s.wait(t); !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v after cancel, want context.Canceled", err)
	}
	if got := node.Domain(); got != "" {
		t.Errorf("Domain() after Serve = %q, want none", got)
	}
}

// On a tailnet that needs a login, the owner gets the link, once.
func TestShowsTheLoginLink(t *testing.T) {
	url, control := startControl(t, "tail-test.ts.net")
	control.RequireAuth = true
	cert, _ := selfSigned(t)
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}}

	s := start(t, node, echoHost)

	login := regexp.MustCompile(`(?m)^humhive: to put the store on your tailnet, open this link and log in to Tailscale: (\S+/auth/\S+)\n`)
	var link string
	eventually(t, "the login link", func() bool {
		m := login.FindStringSubmatch(s.out.String())
		if m != nil {
			link = m[1]
		}
		return m != nil
	})
	if node.Domain() != "" {
		t.Errorf("Domain() before the login = %q, want none", node.Domain())
	}
	// The link is printed after it's set, so it's there by now.
	if got := node.LoginLink(); got != link {
		t.Errorf("LoginLink() before the login = %q, want %q", got, link)
	}
	if !control.CompleteAuth(link) {
		t.Fatalf("the test control server doesn't know the link %s", link)
	}
	where := "humhive: on your tailnet; the store page is at https://" + domain + "/\n"
	eventually(t, "the node to say where it is", func() bool { return strings.HasSuffix(s.out.String(), where) })

	out := s.out.String()
	if strings.Count(out, "log in to Tailscale") != 1 || !strings.HasPrefix(out, "humhive: joining your tailnet as ") {
		t.Errorf("the node said %q, want that it's joining, the login link once, then where it is", out)
	}
	// Joined, so there's no login to wait for.
	if got := node.LoginLink(); got != "" || node.Domain() != domain {
		t.Errorf("after the login: LoginLink() = %q, Domain() = %q; want no link, and joined", got, node.Domain())
	}
}

// Stopping while waiting for the owner's login clears the login link.
func TestStoppingBeforeTheLoginClearsTheLink(t *testing.T) {
	url, control := startControl(t, "tail-test.ts.net")
	control.RequireAuth = true
	node := &Node{server: testServer(t, url, Hostname)}
	s := start(t, node, echoHost)
	eventually(t, "the login link", func() bool { return node.LoginLink() != "" })

	s.cancel()

	if err := s.wait(t); !errors.Is(err, context.Canceled) {
		t.Errorf("Serve = %v after cancel, want context.Canceled", err)
	}
	if got := node.LoginLink(); got != "" {
		t.Errorf("LoginLink() after Serve = %q, want none", got)
	}
}

func TestTailnetWithoutHTTPSCertificates(t *testing.T) {
	url, _ := startControl(t, "")
	// No certificate function: the node's own, which is never asked for
	// one here.
	node := &Node{server: testServer(t, url, Hostname)}

	s := start(t, node, echoHost)

	err := s.wait(t)
	if !errors.Is(err, ErrNoCertificates) || !strings.Contains(err.Error(), "turn on MagicDNS and HTTPS certificates in the Tailscale admin console") {
		t.Errorf("Serve = %v, want ErrNoCertificates", err)
	}
	if node.Domain() != "" {
		t.Errorf("Domain() = %q, want none", node.Domain())
	}
}

func TestServeFailsWhenTailscaleCantStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Tailscale's state directory is a file.
	node := New(file, io.Discard)

	err := node.Serve(t.Context(), echoHost, echoApp, nil)

	if err == nil || !strings.HasPrefix(err.Error(), "start Tailscale: ") {
		t.Errorf("Serve = %v, want the start error", err)
	}
}

func TestServeFailsWhenItCantJoin(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	node := &Node{server: testServer(t, url, Hostname), out: io.Discard}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := node.Serve(ctx, echoHost, echoApp, nil)

	if err == nil || !strings.HasPrefix(err.Error(), "join the tailnet: ") {
		t.Errorf("Serve = %v, want the join error", err)
	}
}

func TestServeFailsWhenItCantListen(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	server := testServer(t, url, Hostname)
	// Something else on the node has port 443.
	taken, err := server.Listen("tcp", ":443")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	node := &Node{server: server}

	s := start(t, node, echoHost)

	if err := s.wait(t); err == nil || !strings.HasPrefix(err.Error(), "listen on the tailnet: ") {
		t.Errorf("Serve = %v, want the listen error", err)
	}
}

func TestServeStopsWhenItsListenerCloses(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, _ := selfSigned(t)
	// The certificate fetch never ends by itself: stopping must end it.
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert, fetch: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}}
	s := start(t, node, echoHost)
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })

	// Closing the node closes its listeners.
	node.server.Close()

	if err := s.wait(t); err == nil || !strings.HasPrefix(err.Error(), "serve on the tailnet: ") {
		t.Errorf("Serve = %v, want the serve error", err)
	}
}

func TestSaysWhenTheCertificateCantBeFetched(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{fetch: func(context.Context) error {
		return errors.New("rate limited")
	}}}

	s := start(t, node, echoHost)

	want := "humhive: couldn't get the HTTPS certificate for " + domain + " yet (rate limited); it's tried again on the first visit\n"
	eventually(t, "the certificate error", func() bool { return strings.HasSuffix(s.out.String(), want) })
}

// Stopping ends a certificate fetch in progress (the first one can take a
// minute), and a fetch stopped that way isn't worth telling.
func TestStoppingEndsACertificateFetch(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	fetching := make(chan struct{})
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{fetch: func(ctx context.Context) error {
		close(fetching)
		<-ctx.Done()
		return ctx.Err()
	}}}
	s := start(t, node, echoHost)
	<-fetching

	s.cancel()
	stopped := time.Now()
	err := s.wait(t)

	if !errors.Is(err, context.Canceled) || time.Since(stopped) > 10*time.Second {
		t.Errorf("Serve = %v %v after cancel, want context.Canceled promptly", err, time.Since(stopped))
	}
	if out := s.out.String(); strings.Contains(out, "couldn't get") {
		t.Errorf("the node said %q, want nothing of the certificate", out)
	}
}

// The log uploader tsnet starts outside tests uploads nothing once New has
// run: no request reaches the log server.
func TestNewTurnsOffTheLogUpload(t *testing.T) {
	var mu sync.Mutex
	got := 0
	logServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got++
		mu.Unlock()
	}))
	defer logServer.Close()

	// Clear TS_NO_LOGS_NO_SUPPORT, whatever the developer's environment
	// says, to see that New doesn't set it (envknob reads the environment
	// on every call).
	t.Setenv("TS_NO_LOGS_NO_SUPPORT", "")

	New(t.TempDir(), io.Discard)
	lg := logtail.NewLogger(logtail.Config{
		Collection: "test.log.tailscale.io",
		PrivateID:  logid.PrivateID{1},
		BaseURL:    logServer.URL,
		HTTPC:      logServer.Client(),
		Stderr:     io.Discard,
	}, logger.Discard)
	lg.Logf("hello from the node")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	lg.Shutdown(ctx)

	mu.Lock()
	defer mu.Unlock()
	if got != 0 {
		t.Errorf("the log server got %d uploads, want none", got)
	}
	// No-logs-no-support would stop the node on a tailnet with flow logs.
	if envknob.NoLogsNoSupport() {
		t.Error("TS_NO_LOGS_NO_SUPPORT is set, want it left alone")
	}
}
