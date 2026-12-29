package fake_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
)

func TestClockReturnsItsTime(t *testing.T) {
	when := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	clock := &fake.Clock{T: when}

	assert.WithinDuration(t, when, clock.Now(), 0)
}

func TestIDsCountUp(t *testing.T) {
	var ids fake.IDs

	for _, want := range []string{"id-1", "id-2", "id-3"} {
		assert.Equal(t, want, ids.NewID())
	}
}

// deployTwo deploys two new apps, "one" and "two", to store.
func deployTwo(t *testing.T, store *fake.StoreAPI) {
	t.Helper()
	for _, html := range []string{"one", "two"} {
		_, err := store.Deploy(t.Context(), []byte(html), "")
		require.NoError(t, err)
	}
}

func TestStoreAPIDeploysAndLists(t *testing.T) {
	var store fake.StoreAPI

	apps, err := store.Apps(t.Context())
	require.NoError(t, err)
	assert.Empty(t, apps, "Apps on an empty store")
	deployTwo(t, &store)

	apps, err = store.Apps(t.Context())
	want := []mcpserver.App{
		{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"},
		{Slug: "app-2", Name: "App 2", Link: "https://humhive.tail-test.ts.net:8401/"},
	}
	require.NoError(t, err)
	assert.Equal(t, want, apps)
	require.Len(t, store.Deployed, 2, "Deployed, want both files")
	assert.Equal(t, "two", string(store.Deployed[1]))
}

func TestStoreAPIHasNoLinksBeforeJoiningTheTailnet(t *testing.T) {
	store := fake.StoreAPI{NotJoined: true}

	app, err := store.Deploy(t.Context(), []byte("one"), "")
	apps, _ := store.Apps(t.Context())

	want := mcpserver.App{Slug: "app-1", Name: "App 1"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Deploy, want no link")
	assert.Equal(t, []mcpserver.App{want}, apps, "Apps, want no link")
	domain, err := store.Domain(t.Context())
	require.NoError(t, err)
	assert.Empty(t, domain)
}

func TestStoreAPIDomain(t *testing.T) {
	var store fake.StoreAPI

	domain, err := store.Domain(t.Context())
	require.NoError(t, err)
	assert.Equal(t, fake.TailnetDomain, domain)
}

func TestStoreAPIFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	store := fake.StoreAPI{Err: boom}

	_, err := store.Deploy(t.Context(), []byte("x"), "")
	assert.Same(t, boom, err, "Deploy")
	_, err = store.Apps(t.Context())
	assert.Same(t, boom, err, "Apps")
	_, err = store.Remove(t.Context(), "app-1")
	assert.Same(t, boom, err, "Remove")
	_, err = store.Domain(t.Context())
	assert.Same(t, boom, err, "Domain")
	assert.Empty(t, store.Deployed)
}

func TestStoreAPIUpdatesAnAppAndKeepsItsVersions(t *testing.T) {
	var store fake.StoreAPI
	deployTwo(t, &store)

	app, err := store.Deploy(t.Context(), []byte("one again"), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Deploy with a slug")
	apps, _ := store.Apps(t.Context())
	require.Len(t, apps, 2, "Apps, want the two apps")
	assert.Equal(t, want, apps[0], "Apps, want app-1 first")
	assert.Equal(t, [][]byte{[]byte("one"), []byte("one again")}, store.Versions("app-1"))
	assert.Len(t, store.Deployed, 3, "Deployed, want all three files")
}

func TestStoreAPIUpdateOfAnUnknownSlug(t *testing.T) {
	var store fake.StoreAPI

	_, err := store.Deploy(t.Context(), []byte("one"), "nope")

	assert.Same(t, mcpserver.ErrNoAppToUpdate, err, "Deploy with an unknown slug")
	apps, _ := store.Apps(t.Context())
	assert.Empty(t, apps)
	assert.Empty(t, store.Deployed)
	assert.Nil(t, store.Versions("nope"))
}

func TestStoreAPIRemovesAnApp(t *testing.T) {
	var store fake.StoreAPI
	deployTwo(t, &store)

	app, err := store.Remove(t.Context(), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Remove")
	apps, _ := store.Apps(t.Context())
	require.Len(t, apps, 1, "Apps, want only app-2")
	assert.Equal(t, "app-2", apps[0].Slug)
	assert.Nil(t, store.Versions("app-1"))
	_, err = store.Remove(t.Context(), "app-1")
	assert.Same(t, mcpserver.ErrNoSuchApp, err, "Remove again")
	// As in the real store, a removed app's slug is free again, but not its
	// port.
	next, _ := store.Deploy(t.Context(), []byte("three"), "")
	assert.Equal(t, "app-1", next.Slug, "the next app")
	assert.Equal(t, "App 1", next.Name, "the next app")
	assert.Equal(t, "https://humhive.tail-test.ts.net:8402/", next.Link, "the next app, on port 8402")
	next, _ = store.Deploy(t.Context(), []byte("four"), "")
	assert.Equal(t, "app-3", next.Slug, "the app after that")
}

func TestTailnetJoins(t *testing.T) {
	tailnet := fake.NewTailnet("")
	assert.Empty(t, tailnet.Domain(), "Domain() before joining")

	assert.Empty(t, tailnet.LoginLink(), "LoginLink() before any")
	tailnet.ShowLoginLink("https://login.example/a/1")
	assert.Equal(t, "https://login.example/a/1", tailnet.LoginLink())

	tailnet.Join(fake.TailnetDomain)

	assert.Equal(t, fake.TailnetDomain, tailnet.Domain(), "Domain() after joining")
	assert.Empty(t, tailnet.LoginLink(), "LoginLink() after joining")
	assert.Equal(t, "x.ts.net", fake.NewTailnet("x.ts.net").Domain())
}

func TestTailnetServeWaitsForItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false

	err := fake.NewTailnet("").Serve(ctx, nil, nil, func(context.Context, core.Person) error {
		called = true
		return nil
	})

	assert.Same(t, context.Canceled, err)
	assert.False(t, called, "joined called, want no join to report")
}

func TestTailnetServeReportsWhoItJoinedAs(t *testing.T) {
	tailnet := fake.NewTailnet("")
	tailnet.JoinAs(fake.TailnetDomain, gman)
	ctx, cancel := context.WithCancel(t.Context())
	var got core.Person

	err := tailnet.Serve(ctx, nil, nil, func(_ context.Context, p core.Person) error {
		got = p
		cancel()
		return nil
	})

	assert.Same(t, context.Canceled, err)
	assert.Equal(t, gman, got, "joined as")
}

func TestTailnetServeFailsWhenItCantRecordWhoJoined(t *testing.T) {
	boom := errors.New("boom")

	err := fake.NewTailnet(fake.TailnetDomain).Serve(t.Context(), nil, nil, func(context.Context, core.Person) error { return boom })

	require.ErrorIs(t, err, boom)
	assert.True(t, strings.HasPrefix(err.Error(), "record who joined the store: "), "got %q", err)
}

func TestTailnetServeFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	tailnet := &fake.Tailnet{Err: boom}

	assert.Same(t, boom, tailnet.Serve(t.Context(), nil, nil, nil))
}

var (
	gman = core.Person{Login: "gman@example.com", Name: "Gman"}
	sam  = core.Person{Login: "sam@example.com", Name: "Sam"}
)

func TestTailnetOwner(t *testing.T) {
	tailnet := fake.NewTailnet("")
	assert.Zero(t, tailnet.Owner(), "Owner() before joining")

	tailnet.JoinAs(fake.TailnetDomain, gman)
	assert.Equal(t, gman, tailnet.Owner(), "Owner() after JoinAs")
	assert.Equal(t, fake.TailnetDomain, tailnet.Domain(), "Domain() after JoinAs")
	tailnet.Join("other.ts.net")
	assert.Equal(t, gman, tailnet.Owner(), "Owner() after Join")

	tailnet.Tag()
	assert.Zero(t, tailnet.Owner(), "Owner() once tagged")
}

func TestTailnetWhoIs(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	tailnet.AddPeer("100.64.0.2", sam)
	tailnet.AddPeer("100.64.0.9", core.Person{})

	tests := []struct {
		addr string
		want core.Person
		ok   bool
	}{
		{"100.64.0.2:41234", sam, true},
		{"100.64.0.2", sam, true},
		{"100.64.0.9:41234", core.Person{}, false}, // a tagged device
		{"100.64.0.3:41234", core.Person{}, false}, // no one there
		{"127.0.0.1:41234", core.Person{}, false},  // looking local makes no one
	}
	for _, tt := range tests {
		got, ok := tailnet.WhoIs(tt.addr)
		assert.Equal(t, tt.want, got, "WhoIs(%q)", tt.addr)
		assert.Equal(t, tt.ok, ok, "WhoIs(%q) ok", tt.addr)
	}
}

func TestTailnetIdentifyGivesEachRequestItsCaller(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	tailnet.AddPeer("100.64.0.2", sam)
	h := tailnet.Identify(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := core.CallerOf(r.Context())
		fmt.Fprintf(w, "%+v %v", c, err)
	}))
	ask := func(remoteAddr, host string) string {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = remoteAddr
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}

	assert.Equal(t, "{Person:{Login:sam@example.com Name:Sam} Loopback:false} <nil>", ask("100.64.0.2:41234", "localhost"), "Sam naming localhost")
	assert.Equal(t, "{Person:{Login: Name:} Loopback:false} the store can't tell who you are", ask("127.0.0.1:41234", "localhost"), "an unknown caller from 127.0.0.1")
}

func TestCommandsRecordAndAnswer(t *testing.T) {
	boom := errors.New("boom")
	commands := &fake.Commands{
		Missing: []string{"systemctl"},
		Results: map[string]fake.Result{"claude mcp remove humhive": {Output: "not there", Err: boom}},
	}

	path, err := commands.LookPath("claude")
	require.NoError(t, err)
	assert.Equal(t, "/usr/bin/claude", path)
	_, err = commands.LookPath("systemctl")
	assert.ErrorIs(t, err, exec.ErrNotFound)
	out, err := commands.Run(t.Context(), "claude", "mcp", "remove", "humhive")
	assert.Same(t, boom, err, "Run(scripted), want the script's answer")
	assert.Equal(t, "not there", out, "Run(scripted), want the script's answer")
	out, err = commands.Run(t.Context(), "systemctl", "--user", "daemon-reload")
	require.NoError(t, err)
	assert.Empty(t, out, "Run(unscripted)")
	assert.Equal(t, []string{"claude mcp remove humhive", "systemctl --user daemon-reload"}, commands.Ran())
}

func TestStoreAPIRefusesSomeoneElsesApp(t *testing.T) {
	store := fake.StoreAPI{Theirs: []string{"app-1"}}
	_, err := store.Deploy(t.Context(), []byte("one"), "")
	require.NoError(t, err)

	_, deployErr := store.Deploy(t.Context(), []byte("one again"), "app-1")
	_, removeErr := store.Remove(t.Context(), "app-1")

	assert.Same(t, mcpserver.ErrNotYours, deployErr, "Deploy of someone else's app")
	assert.Same(t, mcpserver.ErrNotYours, removeErr, "Remove of someone else's app")
	assert.Len(t, store.Versions("app-1"), 1, "Versions(app-1), want only the first")
	assert.Len(t, store.Deployed, 1, "Deployed, want only the first")
	// An unknown slug is still not found.
	_, err = store.Remove(t.Context(), "nope")
	assert.Same(t, mcpserver.ErrNoSuchApp, err, "Remove(nope)")
}

func TestTailnetServesTheAppPortsAskedFor(t *testing.T) {
	tailnet := fake.NewTailnet("")
	tailnet.ServeApp(8400)
	tailnet.ServeApp(8401)

	// Before the join, nothing listens, and apps have no host.
	assert.False(t, tailnet.Serves(8400), "before joining: Serves(8400)")
	assert.Empty(t, tailnet.AppHost(8400), "before joining: AppHost(8400)")
	tailnet.Join(fake.TailnetDomain)
	assert.True(t, tailnet.Serves(8400), "after joining: Serves(8400)")
	assert.True(t, tailnet.Serves(8401), "after joining: Serves(8401)")
	assert.False(t, tailnet.Serves(8402), "after joining: Serves(8402)")
	assert.Equal(t, "humhive.tail-test.ts.net:8401", tailnet.AppHost(8401))

	tailnet.StopApp(8400)
	tailnet.StopApp(8402)

	assert.False(t, tailnet.Serves(8400), "after StopApp(8400): Serves(8400)")
	assert.True(t, tailnet.Serves(8401), "after StopApp(8400): Serves(8401)")
}

func TestTailnetDevicesAreThoseThatJoined(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	none, err := tailnet.Devices(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)
	laptop := core.Device{ID: "n1", Name: "laptop", Owner: core.Person{Login: "gman@example.com", Name: "Gman"}}
	phone := core.Device{ID: "n2", Name: "Family phone", Owner: core.Person{Login: "sam@example.com", Name: "Sam"}}

	tailnet.AddDevice(laptop)
	tailnet.AddDevice(phone)

	devices, err := tailnet.Devices(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []core.Device{laptop, phone}, devices)
	// A copy: changing it changes nothing on the tailnet.
	devices[0].Name = "changed"
	again, err := tailnet.Devices(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []core.Device{laptop, phone}, again)

	tailnet.DevicesErr = errors.New("not running")
	_, err = tailnet.Devices(t.Context())
	assert.EqualError(t, err, "not running")
}

func TestTailnetHTTPSOff(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	off, link, err := tailnet.HTTPSOff(t.Context())
	require.NoError(t, err)
	assert.False(t, off, "HTTPSOff() while HTTPS is on")
	assert.Empty(t, link)

	tailnet.TurnHTTPSOff("https://login.tailscale.com/f/serve?node=n1")

	off, link, err = tailnet.HTTPSOff(t.Context())
	require.NoError(t, err)
	assert.True(t, off, "HTTPSOff() once HTTPS is off")
	assert.Equal(t, "https://login.tailscale.com/f/serve?node=n1", link)
	tailnet.HTTPSErr = errors.New("not running")
	_, _, err = tailnet.HTTPSOff(t.Context())
	assert.EqualError(t, err, "not running")
}

// Until the store's node is on the tailnet, it can't tell the devices on
// it, nor whether HTTPS is off; with HTTPS off it's on the tailnet, with no
// name there.
func TestTailnetNeedsTheStoreOnIt(t *testing.T) {
	tailnet := fake.NewTailnet("")

	_, err := tailnet.Devices(t.Context())
	assert.ErrorIs(t, err, core.ErrNotOnTailnet, "Devices() before joining")
	_, _, err = tailnet.HTTPSOff(t.Context())
	assert.ErrorIs(t, err, core.ErrNotOnTailnet, "HTTPSOff() before joining")

	tailnet.TurnHTTPSOff("")

	_, err = tailnet.Devices(t.Context())
	assert.NoError(t, err, "Devices() while HTTPS is off")
	off, _, err := tailnet.HTTPSOff(t.Context())
	require.NoError(t, err)
	assert.True(t, off)
}
