package fake_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
)

func TestClockReturnsItsTime(t *testing.T) {
	when := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	clock := &fake.Clock{T: when}

	if got := clock.Now(); !got.Equal(when) {
		t.Errorf("Now() = %v, want %v", got, when)
	}
}

func TestIDsCountUp(t *testing.T) {
	var ids fake.IDs

	for _, want := range []string{"id-1", "id-2", "id-3"} {
		if got := ids.NewID(); got != want {
			t.Errorf("NewID() = %q, want %q", got, want)
		}
	}
}

func TestStoreAPIDeploysAndLists(t *testing.T) {
	var store fake.StoreAPI

	if apps, err := store.Apps(t.Context()); err != nil || len(apps) != 0 {
		t.Errorf("Apps on an empty store = %v, %v; want none", apps, err)
	}
	for _, html := range []string{"one", "two"} {
		if _, err := store.Deploy(t.Context(), []byte(html), ""); err != nil {
			t.Fatal(err)
		}
	}

	apps, err := store.Apps(t.Context())
	want := []mcpserver.App{
		{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"},
		{Slug: "app-2", Name: "App 2", Link: "https://humhive.tail-test.ts.net:8401/"},
	}
	if err != nil || len(apps) != 2 || apps[0] != want[0] || apps[1] != want[1] {
		t.Errorf("Apps = %+v, %v; want %+v", apps, err, want)
	}
	if len(store.Deployed) != 2 || string(store.Deployed[1]) != "two" {
		t.Errorf("Deployed = %q, want both files", store.Deployed)
	}
}

func TestStoreAPIHasNoLinksBeforeJoiningTheTailnet(t *testing.T) {
	store := fake.StoreAPI{NotJoined: true}

	app, err := store.Deploy(t.Context(), []byte("one"), "")
	apps, _ := store.Apps(t.Context())

	want := mcpserver.App{Slug: "app-1", Name: "App 1"}
	if err != nil || app != want || len(apps) != 1 || apps[0] != want {
		t.Errorf("Deploy = %+v, %v; Apps = %+v; want %+v without a link", app, err, apps, want)
	}
	if domain, err := store.Domain(t.Context()); err != nil || domain != "" {
		t.Errorf("Domain = %q, %v; want none", domain, err)
	}
}

func TestStoreAPIDomain(t *testing.T) {
	var store fake.StoreAPI

	if domain, err := store.Domain(t.Context()); err != nil || domain != fake.TailnetDomain {
		t.Errorf("Domain = %q, %v; want %q", domain, err, fake.TailnetDomain)
	}
}

func TestStoreAPIFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	store := fake.StoreAPI{Err: boom}

	if _, err := store.Deploy(t.Context(), []byte("x"), ""); err != boom {
		t.Errorf("Deploy = %v, want Err", err)
	}
	if _, err := store.Apps(t.Context()); err != boom {
		t.Errorf("Apps = %v, want Err", err)
	}
	if _, err := store.Remove(t.Context(), "app-1"); err != boom {
		t.Errorf("Remove = %v, want Err", err)
	}
	if _, err := store.Domain(t.Context()); err != boom {
		t.Errorf("Domain = %v, want Err", err)
	}
	if len(store.Deployed) != 0 {
		t.Errorf("Deployed = %q, want nothing", store.Deployed)
	}
}

func TestStoreAPIUpdatesAnAppAndKeepsItsVersions(t *testing.T) {
	var store fake.StoreAPI
	for _, html := range []string{"one", "two"} {
		if _, err := store.Deploy(t.Context(), []byte(html), ""); err != nil {
			t.Fatal(err)
		}
	}

	app, err := store.Deploy(t.Context(), []byte("one again"), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"}
	if err != nil || app != want {
		t.Errorf("Deploy with a slug = %+v, %v; want %+v", app, err, want)
	}
	if apps, _ := store.Apps(t.Context()); len(apps) != 2 || apps[0] != want {
		t.Errorf("Apps = %+v, want the two apps, app-1 first", apps)
	}
	if v := store.Versions("app-1"); len(v) != 2 || string(v[0]) != "one" || string(v[1]) != "one again" {
		t.Errorf("Versions(app-1) = %q, want both versions", v)
	}
	if len(store.Deployed) != 3 {
		t.Errorf("Deployed = %q, want all three files", store.Deployed)
	}
}

func TestStoreAPIUpdateOfAnUnknownSlug(t *testing.T) {
	var store fake.StoreAPI

	_, err := store.Deploy(t.Context(), []byte("one"), "nope")

	if err != mcpserver.ErrNoAppToUpdate {
		t.Errorf("Deploy with an unknown slug = %v, want ErrNoAppToUpdate", err)
	}
	if apps, _ := store.Apps(t.Context()); len(apps) != 0 || len(store.Deployed) != 0 || store.Versions("nope") != nil {
		t.Errorf("Apps = %+v, Deployed = %q; want nothing", apps, store.Deployed)
	}
}

func TestStoreAPIRemovesAnApp(t *testing.T) {
	var store fake.StoreAPI
	for _, html := range []string{"one", "two"} {
		if _, err := store.Deploy(t.Context(), []byte(html), ""); err != nil {
			t.Fatal(err)
		}
	}

	app, err := store.Remove(t.Context(), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net:8400/"}
	if err != nil || app != want {
		t.Errorf("Remove = %+v, %v; want %+v", app, err, want)
	}
	if apps, _ := store.Apps(t.Context()); len(apps) != 1 || apps[0].Slug != "app-2" {
		t.Errorf("Apps = %+v, want only app-2", apps)
	}
	if v := store.Versions("app-1"); v != nil {
		t.Errorf("Versions(app-1) = %q, want none", v)
	}
	if _, err := store.Remove(t.Context(), "app-1"); err != mcpserver.ErrNoSuchApp {
		t.Errorf("Remove again = %v, want ErrNoSuchApp", err)
	}
	// As in the real store, a removed app's slug is free again, but not its
	// port.
	if next, _ := store.Deploy(t.Context(), []byte("three"), ""); next.Slug != "app-1" || next.Name != "App 1" ||
		next.Link != "https://humhive.tail-test.ts.net:8402/" {
		t.Errorf("the next app = %+v, want app-1 again, on port 8402", next)
	}
	if next, _ := store.Deploy(t.Context(), []byte("four"), ""); next.Slug != "app-3" {
		t.Errorf("the app after that = %+v, want app-3", next)
	}
}

func TestTailnetJoins(t *testing.T) {
	tailnet := fake.NewTailnet("")
	if got := tailnet.Domain(); got != "" {
		t.Errorf("Domain() before joining = %q, want none", got)
	}

	if got := tailnet.LoginLink(); got != "" {
		t.Errorf("LoginLink() before any = %q, want none", got)
	}
	tailnet.ShowLoginLink("https://login.example/a/1")
	if got := tailnet.LoginLink(); got != "https://login.example/a/1" {
		t.Errorf("LoginLink() = %q, want the link shown", got)
	}

	tailnet.Join(fake.TailnetDomain)

	if got := tailnet.Domain(); got != fake.TailnetDomain {
		t.Errorf("Domain() after joining = %q, want %q", got, fake.TailnetDomain)
	}
	if got := tailnet.LoginLink(); got != "" {
		t.Errorf("LoginLink() after joining = %q, want none", got)
	}
	if got := fake.NewTailnet("x.ts.net").Domain(); got != "x.ts.net" {
		t.Errorf("NewTailnet(x.ts.net).Domain() = %q", got)
	}
}

func TestTailnetServeWaitsForItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false

	err := fake.NewTailnet("").Serve(ctx, nil, nil, func(context.Context, core.Person) error {
		called = true
		return nil
	})

	if err != context.Canceled || called {
		t.Errorf("Serve() = %v, joined called %v; want context.Canceled, and no join to report", err, called)
	}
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

	if err != context.Canceled || got != gman {
		t.Errorf("Serve() = %v, joined as %+v; want context.Canceled, joined as Gman", err, got)
	}
}

func TestTailnetServeFailsWhenItCantRecordWhoJoined(t *testing.T) {
	boom := errors.New("boom")

	err := fake.NewTailnet(fake.TailnetDomain).Serve(t.Context(), nil, nil, func(context.Context, core.Person) error { return boom })

	if !errors.Is(err, boom) || !strings.HasPrefix(err.Error(), "record who joined the store: ") {
		t.Errorf("Serve() = %v, want the joined error", err)
	}
}

func TestTailnetServeFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	tailnet := &fake.Tailnet{Err: boom}

	if err := tailnet.Serve(t.Context(), nil, nil, nil); err != boom {
		t.Errorf("Serve() = %v, want Err", err)
	}
}

var (
	gman = core.Person{Login: "gman@example.com", Name: "Gman"}
	sam  = core.Person{Login: "sam@example.com", Name: "Sam"}
)

func TestTailnetOwner(t *testing.T) {
	tailnet := fake.NewTailnet("")
	if got := tailnet.Owner(); got != (core.Person{}) {
		t.Errorf("Owner() before joining = %+v, want no one", got)
	}

	tailnet.JoinAs(fake.TailnetDomain, gman)
	if got := tailnet.Owner(); got != gman || tailnet.Domain() != fake.TailnetDomain {
		t.Errorf("after JoinAs: Owner() = %+v, Domain() = %q; want Gman at %s", got, tailnet.Domain(), fake.TailnetDomain)
	}
	tailnet.Join("other.ts.net")
	if got := tailnet.Owner(); got != gman {
		t.Errorf("Owner() after Join = %+v, want Gman still", got)
	}

	tailnet.Tag()
	if got := tailnet.Owner(); got != (core.Person{}) {
		t.Errorf("Owner() once tagged = %+v, want no one", got)
	}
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
		if got, ok := tailnet.WhoIs(tt.addr); got != tt.want || ok != tt.ok {
			t.Errorf("WhoIs(%q) = %+v, %v; want %+v, %v", tt.addr, got, ok, tt.want, tt.ok)
		}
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

	if got, want := ask("100.64.0.2:41234", "localhost"), "{Person:{Login:sam@example.com Name:Sam} Loopback:false} <nil>"; got != want {
		t.Errorf("Sam naming localhost: %q, want %q", got, want)
	}
	if got, want := ask("127.0.0.1:41234", "localhost"), "{Person:{Login: Name:} Loopback:false} the store can't tell who you are"; got != want {
		t.Errorf("an unknown caller from 127.0.0.1: %q, want %q", got, want)
	}
}

func TestCommandsRecordAndAnswer(t *testing.T) {
	boom := errors.New("boom")
	commands := &fake.Commands{
		Missing: []string{"systemctl"},
		Results: map[string]fake.Result{"claude mcp remove humhive": {Output: "not there", Err: boom}},
	}

	if path, err := commands.LookPath("claude"); path != "/usr/bin/claude" || err != nil {
		t.Errorf("LookPath(claude) = %q, %v; want /usr/bin/claude", path, err)
	}
	if _, err := commands.LookPath("systemctl"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("LookPath(systemctl) error = %v, want exec.ErrNotFound", err)
	}
	if out, err := commands.Run(t.Context(), "claude", "mcp", "remove", "humhive"); out != "not there" || err != boom {
		t.Errorf("Run(scripted) = %q, %v; want the script's answer", out, err)
	}
	if out, err := commands.Run(t.Context(), "systemctl", "--user", "daemon-reload"); out != "" || err != nil {
		t.Errorf("Run(unscripted) = %q, %v; want success", out, err)
	}
	if got, want := commands.Ran(), []string{"claude mcp remove humhive", "systemctl --user daemon-reload"}; !slices.Equal(got, want) {
		t.Errorf("Ran() = %q, want %q", got, want)
	}
}

func TestStoreAPIRefusesSomeoneElsesApp(t *testing.T) {
	store := fake.StoreAPI{Theirs: []string{"app-1"}}
	if _, err := store.Deploy(t.Context(), []byte("one"), ""); err != nil {
		t.Fatal(err)
	}

	_, deployErr := store.Deploy(t.Context(), []byte("one again"), "app-1")
	_, removeErr := store.Remove(t.Context(), "app-1")

	if deployErr != mcpserver.ErrNotYours || removeErr != mcpserver.ErrNotYours {
		t.Errorf("Deploy, Remove of someone else's app = %v, %v; want ErrNotYours", deployErr, removeErr)
	}
	if v := store.Versions("app-1"); len(v) != 1 || len(store.Deployed) != 1 {
		t.Errorf("Versions(app-1) = %q, Deployed = %q; want only the first", v, store.Deployed)
	}
	// An unknown slug is still not found.
	if _, err := store.Remove(t.Context(), "nope"); err != mcpserver.ErrNoSuchApp {
		t.Errorf("Remove(nope) = %v, want ErrNoSuchApp", err)
	}
}

func TestTailnetServesTheAppPortsAskedFor(t *testing.T) {
	tailnet := fake.NewTailnet("")
	tailnet.ServeApp(8400)
	tailnet.ServeApp(8401)

	// Before the join, nothing listens, and apps have no host.
	if tailnet.Serves(8400) || tailnet.AppHost(8400) != "" {
		t.Errorf("before joining: Serves(8400) = %v, AppHost(8400) = %q; want neither", tailnet.Serves(8400), tailnet.AppHost(8400))
	}
	tailnet.Join(fake.TailnetDomain)
	if !tailnet.Serves(8400) || !tailnet.Serves(8401) || tailnet.Serves(8402) {
		t.Error("after joining: want 8400 and 8401 served, and not 8402")
	}
	if got, want := tailnet.AppHost(8401), "humhive.tail-test.ts.net:8401"; got != want {
		t.Errorf("AppHost(8401) = %q, want %q", got, want)
	}

	tailnet.StopApp(8400)
	tailnet.StopApp(8402)

	if tailnet.Serves(8400) || !tailnet.Serves(8401) {
		t.Error("after StopApp(8400): want 8400 closed and 8401 still served")
	}
}
