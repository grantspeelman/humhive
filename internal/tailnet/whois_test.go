package tailnet

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
	"tailscale.com/types/views"

	"github.com/grantspeelman/humhive/internal/core"
)

// echoCaller answers with the request's Host and who the store would say
// is calling.
var echoCaller = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	c, err := core.CallerOf(r.Context())
	fmt.Fprintf(w, "host %s: login %q, loopback %v, %v", r.Host, c.Login, c.Loopback, err)
})

// get fetches https://<domain>/ from the device, at the node's tailnet
// address, with the Host given (the domain when "").
func get(t *testing.T, device *tsnet.Server, node *Node, host string) string {
	t.Helper()
	ip4, _ := node.server.TailscaleIPs()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return device.Dial(ctx, network, net.JoinHostPort(ip4.String(), "443"))
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	defer client.CloseIdleConnections()
	var body []byte
	// The first request can race the nodes' connection to DERP.
	eventually(t, "a page over the tailnet", func() bool {
		r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+domain+"/", nil)
		if host != "" {
			r.Host = host
		}
		resp, err := client.Do(r)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		body, _ = io.ReadAll(resp.Body)
		return true
	})
	return string(body)
}

// up brings a device onto the test tailnet, signed in, with the tags.
func up(t *testing.T, url, hostname string, tags ...string) *tsnet.Server {
	t.Helper()
	device := testServer(t, url, hostname)
	device.AdvertiseTags = tags
	t.Cleanup(func() { device.Close() })
	if _, err := device.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	return device
}

// On the test control server each node gets its own user, numbered in the
// order they sign up: the store's node is user 1, the phone user 2.
func TestCallersAreWhoWhoIsSays(t *testing.T) {
	url, control := startControl(t, "tail-test.ts.net")
	control.TagOwners = map[string][]string{"tag:shared": nil}
	cert, _ := selfSigned(t)
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}}
	s := start(t, node, echoCaller)

	// The node reports the login it joined as.
	owner := <-s.owners
	if want := (core.Person{Login: "user-1@fake-control.example.net", Name: "User 1"}); owner != want {
		t.Errorf("joined as %+v, want %+v", owner, want)
	}
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })

	phone := up(t, url, "phone")
	phoneIs := `login "user-2@fake-control.example.net", loopback false, <nil>`
	if got := get(t, phone, node, ""); got != "host "+domain+": "+phoneIs {
		t.Errorf("the phone: %q, want it to be its own login", got)
	}
	// Naming the store's laptop as its address makes no difference: the
	// caller is still whoever WhoIs says, never the laptop's.
	for _, host := range []string{"localhost", "127.0.0.1:4747"} {
		if got := get(t, phone, node, host); got != "host "+host+": "+phoneIs {
			t.Errorf("the phone naming %s: %q, want it to be its own login", host, got)
		}
	}

	// A tagged device belongs to no login, so the store can't tell who it
	// is.
	tagged := up(t, url, "tagged", "tag:shared")
	if !slices.ContainsFunc(control.AllNodes(), func(n *tailcfg.Node) bool {
		return strings.HasPrefix(n.Name, "tagged.") && n.IsTagged()
	}) {
		t.Fatal("the test control server didn't tag the device")
	}
	if got, want := get(t, tagged, node, "localhost"), `host localhost: login "", loopback false, the store can't tell who you are`; got != want {
		t.Errorf("a tagged device: %q, want %q", got, want)
	}
}

// A tagged node belongs to no login, so it reports joining as no one.
func TestATaggedNodeJoinsAsNoOne(t *testing.T) {
	url, control := startControl(t, "tail-test.ts.net")
	control.TagOwners = map[string][]string{"tag:humhive": nil}
	cert, _ := selfSigned(t)
	server := testServer(t, url, Hostname)
	server.AdvertiseTags = []string{"tag:humhive"}
	node := &Node{server: server, certs: &testCerts{cert: cert}}

	s := start(t, node, echoCaller)

	if owner := <-s.owners; owner != (core.Person{}) {
		t.Errorf("joined as %+v, want no one", owner)
	}
}

// Serve records who joined before it listens; when that fails, it stops.
func TestServeFailsWhenItCantRecordWhoJoined(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	node := &Node{server: testServer(t, url, Hostname), out: io.Discard}
	boom := errors.New("boom")

	err := node.Serve(t.Context(), echoCaller, echoApp, func(context.Context, core.Person) error { return boom })

	if !errors.Is(err, boom) || !strings.HasPrefix(err.Error(), "record who joined the store: ") {
		t.Errorf("Serve = %v, want the joined error", err)
	}
}

func TestOwner(t *testing.T) {
	users := map[tailcfg.UserID]tailcfg.UserProfile{7: {LoginName: "gman@example.com", DisplayName: "Gman"}}
	tags := views.SliceOf([]string{"tag:humhive"})
	noTags := views.SliceOf([]string{})
	tests := []struct {
		name string
		self *ipnstate.PeerStatus
		want core.Person
	}{
		{"owned by a login", &ipnstate.PeerStatus{UserID: 7}, core.Person{Login: "gman@example.com", Name: "Gman"}},
		{"an empty tag list", &ipnstate.PeerStatus{UserID: 7, Tags: &noTags}, core.Person{Login: "gman@example.com", Name: "Gman"}},
		{"tagged", &ipnstate.PeerStatus{UserID: 7, Tags: &tags}, core.Person{}},
		{"no profile for its user", &ipnstate.PeerStatus{UserID: 8}, core.Person{}},
		{"no self", nil, core.Person{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := owner(&ipnstate.Status{Self: tt.self, User: users}); got != tt.want {
				t.Errorf("owner() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPerson(t *testing.T) {
	node := &tailcfg.Node{}
	taggedNode := &tailcfg.Node{Tags: []string{"tag:shared"}}
	sam := &tailcfg.UserProfile{LoginName: "sam@example.com", DisplayName: "Sam"}
	tests := []struct {
		name string
		who  *apitype.WhoIsResponse
		err  error
		want core.Person
		ok   bool
	}{
		{"a person", &apitype.WhoIsResponse{Node: node, UserProfile: sam}, nil, core.Person{Login: "sam@example.com", Name: "Sam"}, true},
		{"WhoIs failed", nil, errors.New("no match for IP:port"), core.Person{}, false},
		{"no node", &apitype.WhoIsResponse{UserProfile: sam}, nil, core.Person{}, false},
		{"a tagged device", &apitype.WhoIsResponse{Node: taggedNode, UserProfile: &tailcfg.UserProfile{LoginName: "tagged-devices"}}, nil, core.Person{}, false},
		{"no profile", &apitype.WhoIsResponse{Node: node}, nil, core.Person{}, false},
		{"no login", &apitype.WhoIsResponse{Node: node, UserProfile: &tailcfg.UserProfile{DisplayName: "Sam"}}, nil, core.Person{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := person(tt.who, tt.err); got != tt.want || ok != tt.ok {
				t.Errorf("person() = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// failingWhoIs is a WhoIs that always fails, as Tailscale's does for an
// address it doesn't know.
type failingWhoIs struct{}

func (failingWhoIs) WhoIs(context.Context, string) (*apitype.WhoIsResponse, error) {
	return nil, errors.New("no match for IP:port")
}

// When WhoIs fails, the caller gets no caller, so the store turns them away.
func TestARequestWhoIsCantPlaceGetsNoCaller(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, _ := selfSigned(t)
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}, who: failingWhoIs{}}
	start(t, node, echoCaller)
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })
	phone := up(t, url, "phone")

	if got, want := get(t, phone, node, "localhost"), `host localhost: login "", loopback false, the store can't tell who you are`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
