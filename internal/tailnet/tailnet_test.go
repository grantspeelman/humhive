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
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/envknob"
	"tailscale.com/ipn/ipnstate"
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
	require.NoError(t, err)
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
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)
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
		require.FailNow(t, "Serve didn't return")
		return nil
	}
}

// eventually waits for cond, failing the test with what after 30 s.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	require.Eventually(t, cond, 30*time.Second, 10*time.Millisecond, "timed out waiting for %s", what)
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
	// humhive, with its state in the directory and tsnet's logs dropped.
	assert.Equal(t, "/state/humhive/tsnet", s.Dir)
	assert.Equal(t, "humhive", s.Hostname)
	assert.Nil(t, s.Store)
	assert.False(t, s.Ephemeral)
	assert.Empty(t, s.ControlURL)
	assert.Empty(t, s.AuthKey)
	assert.NotNil(t, s.UserLogf)
	assert.Nil(t, s.Logf)
	// Tailscale's certificates, out and no domain yet.
	assert.Nil(t, n.certs)
	assert.Same(t, &out, n.out)
	assert.Empty(t, n.Domain())
	assert.Empty(t, n.LoginLink())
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
	assert.Equal(t, domain, node.Domain(), "Domain() once the node said where it is")
	joining := "humhive: joining your tailnet as " + Hostname + " (Tailscale state in " + node.server.Dir + ")\n"
	assert.Equal(t, joining+where, s.out.String())
	// The certificate is fetched as soon as the node serves.
	eventually(t, "the certificate to be fetched", func() bool { return len(certs.fetched()) > 0 })
	assert.Equal(t, domain, certs.fetched()[0], "the domain the certificate was fetched for")

	phone := testServer(t, url, "phone")
	defer phone.Close()
	_, err := phone.Up(t.Context())
	require.NoError(t, err)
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
	assert.Equal(t, "host "+domain, string(body))

	s.cancel()
	assert.ErrorIs(t, s.wait(t), context.Canceled, "Serve after cancel")
	assert.Empty(t, node.Domain(), "Domain() after Serve")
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
	assert.Empty(t, node.Domain(), "Domain() before the login")
	// The link is printed after it's set, so it's there by now.
	assert.Equal(t, link, node.LoginLink(), "LoginLink() before the login")
	require.True(t, control.CompleteAuth(link), "the test control server doesn't know the link %s", link)
	where := "humhive: on your tailnet; the store page is at https://" + domain + "/\n"
	eventually(t, "the node to say where it is", func() bool { return strings.HasSuffix(s.out.String(), where) })

	out := s.out.String()
	assert.Equal(t, 1, strings.Count(out, "log in to Tailscale"), "times the node gave the login link in %q", out)
	assert.True(t, strings.HasPrefix(out, "humhive: joining your tailnet as "), "the node said %q, want that it's joining first", out)
	// Joined, so there's no login to wait for.
	assert.Empty(t, node.LoginLink(), "LoginLink() after the login")
	assert.Equal(t, domain, node.Domain(), "Domain() after the login")
}

// Stopping while waiting for the owner's login clears the login link.
func TestStoppingBeforeTheLoginClearsTheLink(t *testing.T) {
	url, control := startControl(t, "tail-test.ts.net")
	control.RequireAuth = true
	node := &Node{server: testServer(t, url, Hostname)}
	s := start(t, node, echoHost)
	eventually(t, "the login link", func() bool { return node.LoginLink() != "" })

	s.cancel()

	assert.ErrorIs(t, s.wait(t), context.Canceled, "Serve after cancel")
	assert.Empty(t, node.LoginLink(), "LoginLink() after Serve")
}

// offLine is what the node says while the tailnet gives out no HTTPS
// certificates, with what to click at the link.
func offLine(click, link string) string {
	return "humhive: HTTPS certificates are off in your tailnet; to turn them on, open this link and " + click + ": " + link +
		" (the store waits, and carries on by itself once they're on)\n"
}

// Without HTTPS certificates the node says where to turn them on, once,
// and waits, until it's stopped.
func TestTailnetWithoutHTTPSCertificatesWaits(t *testing.T) {
	url, control := startControl(t, "")
	// The test control server knows nothing of turning HTTPS on; here it
	// says so, so the node points to the admin console's DNS page.
	control.MaybeRejectRequest = func(r *http.Request) (int, string, string) {
		if r.URL.Path == "/machine/feature/query" {
			return http.StatusNotFound, "", "no such feature"
		}
		return 0, "", ""
	}
	// No certificate function or local API: the node's own.
	node := &Node{server: testServer(t, url, Hostname)}

	s := start(t, node, echoHost)

	want := offLine(`click Enable under "HTTPS Certificates" (and turn on MagicDNS if it's off)`, "https://login.tailscale.com/admin/dns")
	eventually(t, "the line about HTTPS", func() bool { return strings.HasSuffix(s.out.String(), want) })
	assert.Empty(t, node.Domain(), "Domain() while it waits")
	s.cancel()
	assert.ErrorIs(t, s.wait(t), context.Canceled, "Serve after cancel")
}

// certsTurnedOn is a local API whose tailnet gives out HTTPS certificates
// for domain once on is set, whose status Tailscale can't give before
// then (until on), and which gives link to turn them on.
type certsTurnedOn struct {
	on   atomic.Bool
	link string
	// asked counts the statuses asked for.
	asked atomic.Int32
}

func (a *certsTurnedOn) Status(context.Context) (*ipnstate.Status, error) {
	a.asked.Add(1)
	if !a.on.Load() {
		return nil, errors.New("not yet")
	}
	return &ipnstate.Status{BackendState: "Running", CertDomains: []string{domain}}, nil
}

func (a *certsTurnedOn) QueryFeature(context.Context, string) (*tailcfg.QueryFeatureResponse, error) {
	return &tailcfg.QueryFeatureResponse{URL: a.link}, nil
}

// Once the owner turns HTTPS certificates on, the node carries on by
// itself and serves.
func TestTailnetCarriesOnOnceHTTPSCertificatesAreOn(t *testing.T) {
	url, _ := startControl(t, "")
	cert, _ := selfSigned(t)
	link := "https://login.tailscale.com/f/serve?node=nHumhive"
	api := &certsTurnedOn{link: link}
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}, api: api, certificatePoll: 10 * time.Millisecond}

	s := start(t, node, echoHost)
	eventually(t, "the line about HTTPS", func() bool { return strings.HasSuffix(s.out.String(), offLine(`click "Enable HTTPS"`, link)) })
	// Asked again, Tailscale can't say yet: it waits on.
	eventually(t, "the node to ask again", func() bool { return api.asked.Load() >= 2 })
	assert.Empty(t, node.Domain(), "Domain() before HTTPS is on")

	api.on.Store(true)

	eventually(t, "the node to serve", func() bool { return node.Domain() == domain })
	where := "humhive: on your tailnet; the store page is at https://" + domain + "/\n"
	eventually(t, "where the store page is", func() bool { return strings.HasSuffix(s.out.String(), where) })
}

// A link to turn HTTPS on that isn't on Tailscale's own site isn't shown,
// nor one Tailscale can't give: the admin console's DNS page is.
func TestTailnetGivesTheDNSPageForNoSafeHTTPSLink(t *testing.T) {
	for name, api := range map[string]*testAPI{
		"a link elsewhere": {status: &ipnstate.Status{}, feature: &tailcfg.QueryFeatureResponse{URL: "https://evil.example/f/serve"}},
		"no link":          {status: &ipnstate.Status{}, featureErr: errors.New("control unreachable")},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			node := &Node{out: &out, certificatePoll: time.Millisecond}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			defer cancel()

			_, err := node.certificateDomain(ctx, api, &ipnstate.Status{})

			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Equal(t, offLine(`click Enable under "HTTPS Certificates" (and turn on MagicDNS if it's off)`, core.DNSPage), out.String())
		})
	}
}

func TestServeFailsWhenTailscaleCantStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	// Tailscale's state directory is a file.
	node := New(file, io.Discard)

	err := node.Serve(t.Context(), echoHost, echoApp, nil)

	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "start Tailscale: "), "Serve = %v, want the start error", err)
}

func TestServeFailsWhenItCantJoin(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	node := &Node{server: testServer(t, url, Hostname), out: io.Discard}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := node.Serve(ctx, echoHost, echoApp, nil)

	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "join the tailnet: "), "Serve = %v, want the join error", err)
}

func TestServeFailsWhenItCantListen(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	server := testServer(t, url, Hostname)
	// Something else on the node has port 443.
	taken, err := server.Listen("tcp", ":443")
	require.NoError(t, err)
	defer taken.Close()
	node := &Node{server: server}

	s := start(t, node, echoHost)

	err = s.wait(t)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "listen on the tailnet: "), "Serve = %v, want the listen error", err)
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

	err := s.wait(t)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "serve on the tailnet: "), "Serve = %v, want the serve error", err)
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
	took := time.Since(stopped)

	assert.ErrorIs(t, err, context.Canceled, "Serve after cancel")
	assert.LessOrEqual(t, took, 10*time.Second, "time Serve took to return after cancel")
	assert.NotContains(t, s.out.String(), "couldn't get", "the node told of the certificate")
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
	assert.Zero(t, got, "uploads the log server got")
	// No-logs-no-support would stop the node on a tailnet with flow logs.
	assert.False(t, envknob.NoLogsNoSupport(), "TS_NO_LOGS_NO_SUPPORT is set, want it left alone")
}
