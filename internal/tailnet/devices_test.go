package tailnet

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"

	"github.com/grantspeelman/humhive/internal/core"
)

// testAPI is the tests' own Tailscale local API: Status gives status (or
// statusErr), and QueryFeature records the feature asked about and gives
// feature (or featureErr).
type testAPI struct {
	status     *ipnstate.Status
	statusErr  error
	feature    *tailcfg.QueryFeatureResponse
	featureErr error
	asked      []string
}

func (a *testAPI) Status(context.Context) (*ipnstate.Status, error) {
	return a.status, a.statusErr
}

func (a *testAPI) QueryFeature(_ context.Context, feature string) (*tailcfg.QueryFeatureResponse, error) {
	a.asked = append(a.asked, feature)
	return a.feature, a.featureErr
}

// A device that joins the tailnet shows up in Devices, with who it belongs
// to (none for a tagged one), and the store's own node never does.
func TestDevicesAreTheOtherDevicesOnTheTailnet(t *testing.T) {
	url, _, s := servingEchoCaller(t)
	node := s.node
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })
	alone, err := node.Devices(t.Context())
	require.NoError(t, err)
	assert.Empty(t, alone, "the devices before any other joins")

	phone := up(t, url, "phone")
	up(t, url, "tagged", "tag:shared")

	var devices []core.Device
	eventually(t, "both devices", func() bool {
		devices, err = node.Devices(t.Context())
		return err == nil && len(devices) == 2
	})
	slices.SortFunc(devices, func(a, b core.Device) int { return strings.Compare(a.Name, b.Name) })
	phoneID, _ := phone.LocalClient()
	self, err := phoneID.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []core.Device{
		{ID: string(self.Self.ID), Name: "phone", Owner: core.Person{Login: "user-2@fake-control.example.net", Name: "User 2"}},
		{ID: devices[1].ID, Name: "tagged"},
	}, devices)
	assert.NotEmpty(t, devices[1].ID, "the tagged device's ID")
	// The tailnet gives out HTTPS certificates, so HTTPS isn't off, and
	// Tailscale isn't asked for a link to turn it on.
	off, link, err := node.HTTPSOff(t.Context())
	require.NoError(t, err)
	assert.False(t, off, "HTTPSOff() with HTTPS on")
	assert.Empty(t, link)
}

// runningStatus is the status of a node that's on the tailnet, with HTTPS
// certificates for certDomains.
func runningStatus(certDomains ...string) *ipnstate.Status {
	return &ipnstate.Status{BackendState: "Running", CertDomains: certDomains}
}

func TestDevicesAndHTTPSOffNeedTheNodeOnTheTailnet(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, _ := selfSigned(t)
	api := &testAPI{status: runningStatus(domain)}
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}, api: api}
	_, err := node.Devices(t.Context())
	assert.ErrorIs(t, err, core.ErrNotOnTailnet, "Devices() before Serve")
	_, _, err = node.HTTPSOff(t.Context())
	assert.ErrorIs(t, err, core.ErrNotOnTailnet, "HTTPSOff() before Serve")

	s := start(t, node, echoCaller)
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })
	// The node asks the API it was given.
	devices, err := node.Devices(t.Context())
	require.NoError(t, err)
	assert.Empty(t, devices, "Devices() while serving")
	s.cancel()
	s.wait(t)

	_, err = node.Devices(t.Context())
	assert.ErrorIs(t, err, core.ErrNotOnTailnet, "Devices() after Serve")
}

// Until Tailscale is running (while it waits for the owner's login, say),
// its status lists no devices to go by.
func TestDevicesAndHTTPSOffNeedTailscaleRunning(t *testing.T) {
	for _, state := range []string{"NeedsLogin", "Starting", "Stopped", ""} {
		node := running(&testAPI{status: &ipnstate.Status{BackendState: state}})

		_, err := node.Devices(t.Context())
		assert.ErrorIs(t, err, core.ErrNotOnTailnet, "Devices() while %q", state)
		_, _, err = node.HTTPSOff(t.Context())
		assert.ErrorIs(t, err, core.ErrNotOnTailnet, "HTTPSOff() while %q", state)
	}
}

// running returns a node whose Tailscale is running, answered by api.
func running(api *testAPI) *Node {
	return &Node{running: api}
}

func TestDevicesReportsWhenTailscaleCantTell(t *testing.T) {
	node := running(&testAPI{statusErr: errors.New("no status")})

	_, err := node.Devices(t.Context())

	assert.EqualError(t, err, "ask Tailscale about the tailnet: no status")
}

func TestHTTPSOff(t *testing.T) {
	serve := "https://login.tailscale.com/f/serve?node=nABC"
	tests := []struct {
		name  string
		api   *testAPI
		off   bool
		link  string
		err   string
		asked []string
	}{
		{"HTTPS on", &testAPI{status: runningStatus(domain)}, false, "", "", nil},
		{"HTTPS off", &testAPI{status: runningStatus(), feature: &tailcfg.QueryFeatureResponse{URL: serve}}, true, serve, "", []string{"serve"}},
		{"HTTPS off, but Tailscale says it's on", &testAPI{status: runningStatus(), feature: &tailcfg.QueryFeatureResponse{Complete: true, URL: serve}}, true, "", "", []string{"serve"}},
		{"HTTPS off, with no link", &testAPI{status: runningStatus(), feature: &tailcfg.QueryFeatureResponse{}}, true, "", "", []string{"serve"}},
		// The link is as Tailscale gave it; the core decides whether it's safe.
		{"HTTPS off, a link elsewhere", &testAPI{status: runningStatus(), feature: &tailcfg.QueryFeatureResponse{URL: "https://evil.example/"}}, true, "https://evil.example/", "", []string{"serve"}},
		{"HTTPS off, no answer about the feature", &testAPI{status: runningStatus(), featureErr: errors.New("control unreachable")}, true, "", "", []string{"serve"}},
		{"no status", &testAPI{statusErr: errors.New("no status")}, false, "", "ask Tailscale about the tailnet: no status", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			off, link, err := running(tt.api).HTTPSOff(t.Context())

			if tt.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tt.err)
			}
			assert.Equal(t, tt.off, off)
			assert.Equal(t, tt.link, link)
			assert.Equal(t, tt.asked, tt.api.asked, "the features asked about")
		})
	}
}

func TestDevicesFromTheStatus(t *testing.T) {
	tags := views.SliceOf([]string{"tag:server"})
	noTags := views.SliceOf([]string{})
	status := &ipnstate.Status{
		Self: &ipnstate.PeerStatus{ID: "nSelf", HostName: "humhive", UserID: 7},
		User: map[tailcfg.UserID]tailcfg.UserProfile{
			7: {LoginName: "gman@example.com", DisplayName: "Gman"},
			8: {LoginName: "sam@example.com", DisplayName: "<b>Sam</b>"},
		},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {ID: "nPhone", HostName: "Family phone", DNSName: "family-phone.tail1234.ts.net.", UserID: 8},
			// An iPhone's Tailscale reports its host name as localhost: the
			// admin console's name for it is its MagicDNS name.
			key.NewNode().Public(): {ID: "nKimsPhone", HostName: "localhost", DNSName: "kims-phone.tail1234.ts.net.", UserID: 8},
			key.NewNode().Public(): {ID: "nLaptop", HostName: "laptop", DNSName: "laptop.tail1234.ts.net.", UserID: 7, Tags: &noTags},
			key.NewNode().Public(): {ID: "nServer", HostName: "server", DNSName: "server.tail1234.ts.net.", UserID: 9, Tags: &tags},
			// No MagicDNS name: its host name.
			key.NewNode().Public(): {ID: "nNoProfile", HostName: "old", UserID: 10},
		},
	}

	got := devices(status)

	slices.SortFunc(got, func(a, b core.Device) int { return strings.Compare(a.ID, b.ID) })
	assert.Equal(t, []core.Device{
		{ID: "nKimsPhone", Name: "kims-phone", Owner: core.Person{Login: "sam@example.com", Name: "<b>Sam</b>"}},
		{ID: "nLaptop", Name: "laptop", Owner: core.Person{Login: "gman@example.com", Name: "Gman"}},
		{ID: "nNoProfile", Name: "old"},
		{ID: "nPhone", Name: "family-phone", Owner: core.Person{Login: "sam@example.com", Name: "<b>Sam</b>"}},
		{ID: "nServer", Name: "server"},
	}, got)
}
