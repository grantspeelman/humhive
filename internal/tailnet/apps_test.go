package tailnet

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"tailscale.com/tsnet"
)

// clientOf is an HTTPS client on the device that reaches the node's port,
// whatever address a request names, trusting any certificate.
func clientOf(device *tsnet.Server, node *Node, port int) *http.Client {
	ip4, _ := node.server.TailscaleIPs()
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return device.Dial(ctx, network, net.JoinHostPort(ip4.String(), strconv.Itoa(port)))
			},
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		Timeout: 5 * time.Second,
	}
}

// getApp fetches / from the app port of the node, from the device, or
// returns why it couldn't. It tries once.
func getApp(t *testing.T, device *tsnet.Server, node *Node, port int) (string, error) {
	t.Helper()
	client := clientOf(device, node, port)
	defer client.CloseIdleConnections()
	resp, err := client.Get("https://" + node.AppHost(port) + "/")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

// appPage waits for the app port to answer, and returns what it said.
func appPage(t *testing.T, device *tsnet.Server, node *Node, port int) string {
	t.Helper()
	var body string
	// The first request can race the nodes' connection to DERP.
	eventually(t, "app port "+strconv.Itoa(port), func() bool {
		var err error
		body, err = getApp(t, device, node, port)
		return err == nil
	})
	return body
}

// Each app is served on its own port, with its own handler, opened and
// closed while the node runs; callers there are who WhoIs says, as on 443.
func TestServesEachAppOnItsOwnPort(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, _ := selfSigned(t)
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}}
	// Asked for before the node serves: it's opened once it does.
	node.ServeApp(8400)
	if got := node.AppHost(8400); got != "" {
		t.Errorf("AppHost(8400) before joining = %q, want none", got)
	}

	s := start(t, node, echoCaller)
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })
	if got, want := node.AppHost(8400), domain+":8400"; got != want {
		t.Errorf("AppHost(8400) = %q, want %q", got, want)
	}
	phone := up(t, url, "phone")
	phoneIs := `"user-2@fake-control.example.net", <nil>`
	if got := appPage(t, phone, node, 8400); got != "app 8400 to "+phoneIs {
		t.Errorf("app port 8400 = %q, want the app's handler, to the phone's login", got)
	}
	// Port 443 is still the store's handler, not an app's.
	if got := get(t, phone, node, ""); !strings.HasPrefix(got, "host "+domain+": ") {
		t.Errorf("port 443 = %q, want the store's handler", got)
	}

	// A port asked for while it serves opens at once; asking twice opens it
	// once.
	node.ServeApp(8401)
	node.ServeApp(8401)
	if got := appPage(t, phone, node, 8401); got != "app 8401 to "+phoneIs {
		t.Errorf("app port 8401 = %q, want the app's handler", got)
	}

	// A stopped port closes.
	node.StopApp(8400)
	node.StopApp(8999)
	if body, err := getApp(t, phone, node, 8400); err == nil {
		t.Errorf("app port 8400 once stopped = %q, want nothing listening", body)
	}

	// A port something else holds is told, and the rest serve on.
	taken, err := node.server.Listen("tcp", ":8402")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	node.ServeApp(8402)
	want := "humhive: couldn't open the app port 8402 on the tailnet ("
	if out := s.out.String(); !strings.Contains(out, want) || !strings.Contains(out, "it's tried again at the next start\n") {
		t.Errorf("the node said %q, want %q...", out, want)
	}
	if got := appPage(t, phone, node, 8401); got != "app 8401 to "+phoneIs {
		t.Errorf("app port 8401 after the failure = %q, want the app's handler", got)
	}

	s.cancel()
	s.wait(t)
	if got := node.AppHost(8401); got != "" {
		t.Errorf("AppHost(8401) after Serve = %q, want none", got)
	}
	// The ports still asked for are kept, not open, for the next Serve.
	node.mu.Lock()
	defer node.mu.Unlock()
	if len(node.apps) != 2 || node.apps[8401] != nil || node.apps[8402] != nil {
		t.Errorf("apps after Serve = %v, want 8401 and 8402, neither open", node.apps)
	}
}
