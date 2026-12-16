package fake_test

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"testing"
	"time"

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
		{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"},
		{Slug: "app-2", Name: "App 2", Link: "https://humhive.tail-test.ts.net/apps/app-2/"},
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

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"}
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

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"}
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
	// As in the real store, a removed app's slug is free again.
	if next, _ := store.Deploy(t.Context(), []byte("three"), ""); next.Slug != "app-1" || next.Name != "App 1" {
		t.Errorf("the next app = %+v, want app-1 again", next)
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

	if err := fake.NewTailnet("").Serve(ctx, nil); err != context.Canceled {
		t.Errorf("Serve() = %v, want context.Canceled", err)
	}
}

func TestTailnetServeFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	tailnet := &fake.Tailnet{Err: boom}

	if err := tailnet.Serve(t.Context(), nil); err != boom {
		t.Errorf("Serve() = %v, want Err", err)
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
