package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/storetest"
)

var now = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// deploy adds an app from doc, deployed on the store's laptop.
func deploy(t *testing.T, service *core.Service, doc string) {
	t.Helper()
	_, err := service.Deploy(onLaptop(t), []byte(doc))
	require.NoError(t, err)
}

// onLaptop is the test's context with a caller on the store's laptop (the
// loopback listener), who deploys as the admin.
func onLaptop(t *testing.T) context.Context {
	return core.WithCaller(t.Context(), core.Caller{Loopback: true})
}

// newService returns a Service over an empty in-memory store, and the store.
func newService(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	return storetest.NewService(t, now, fake.NewTailnet(fake.TailnetDomain))
}

func TestDeployNamesTheAppAfterItsTitle(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")

	app, err := service.Deploy(onLaptop(t), doc)
	require.NoError(t, err)

	// The HTML is stored as uploaded.
	assert.Equal(t, "id-1", app.ID)
	assert.Equal(t, "todo-list", app.Slug)
	assert.Equal(t, "Todo list", app.Name)
	assert.Equal(t, string(doc), string(app.HTML))
	assert.WithinDuration(t, now, app.CreatedAt, 0)
	got, err := service.App(onLaptop(t), "todo-list")
	require.NoError(t, err)
	assert.Equal(t, string(doc), string(got.HTML), "App(todo-list), want the HTML as uploaded")
}

func TestPageLinksTheManifestAndIcon(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")
	_, err := service.Deploy(onLaptop(t), doc)
	require.NoError(t, err)

	page, err := service.Page(onLaptop(t), 8400)
	require.NoError(t, err)

	// The page links to the app's manifest and icon, for the Home Screen.
	want := `<html><head><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo list</title></head><h1>Todo</h1>`
	assert.Equal(t, want, string(page))
	// The stored HTML stays as uploaded, so nothing is injected twice.
	app, err := service.App(onLaptop(t), "todo-list")
	require.NoError(t, err)
	assert.Equal(t, string(doc), string(app.HTML), "App(todo-list).HTML, want the HTML as uploaded")
	again, err := service.Page(onLaptop(t), 8400)
	require.NoError(t, err)
	assert.Equal(t, want, string(again), "Page(todo-list) again")
}

func TestDeployAddsASuffixForATakenSlug(t *testing.T) {
	service, _ := newService(t)
	ctx := onLaptop(t)

	var slugs []string
	for _, doc := range []string{
		"<title>Todo</title>",
		"<title>Todo</title>",
		"<title>todo!</title>",
		"<title>Todo 2</title>", // todo-2 is taken by now
	} {
		app, err := service.Deploy(ctx, []byte(doc))
		require.NoError(t, err)
		slugs = append(slugs, app.Slug)
	}

	assert.Equal(t, []string{"todo", "todo-2", "todo-3", "todo-2-2"}, slugs)
}

func TestDeployWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)

	for _, doc := range []string{"<h1>No title</h1>", "<title> </title>"} {
		_, err := service.Deploy(onLaptop(t), []byte(doc))

		assert.ErrorIs(t, err, core.ErrNoTitle, "Deploy(%q)", doc)
	}
	assert.ErrorContains(t, core.ErrNoTitle, "add one")
	assert.ErrorContains(t, core.ErrNoTitle, "<title>")
	apps, err := service.Apps(onLaptop(t))
	require.NoError(t, err)
	assert.Empty(t, apps, "Apps(), want none added")
}

func TestDeployReportsAStoreFailure(t *testing.T) {
	// From the tailnet, the owner is the caller, so the first to fail is
	// the add; on the laptop, it's reading the admin.
	for name, ctx := range map[string]context.Context{"tailnet": onTailnet(t, sam), "laptop": onLaptop(t)} {
		service, store := newService(t)
		store.Close()

		_, err := service.Deploy(ctx, []byte("<title>Todo</title>"))

		assert.Error(t, err, "Deploy() %s on a closed store, want the store's error", name)
		assert.NotErrorIs(t, err, core.ErrSlugTaken, "Deploy() %s on a closed store", name)
	}
}

func TestAppsListsOldestFirst(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>B</title>", "<title>A</title>"} {
		deploy(t, service, doc)
	}

	apps, err := service.Apps(onLaptop(t))
	require.NoError(t, err)

	require.Len(t, apps, 2)
	assert.Equal(t, "B", apps[0].Name)
	assert.Equal(t, "A", apps[1].Name)
}

func TestAppIsNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	_, err := service.App(onLaptop(t), "nope")

	assert.ErrorIs(t, err, core.ErrNotFound)
}

func TestManifest(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Monthly Budget Tracker</title>")

	b, err := service.Manifest(onLaptop(t), 8400)
	require.NoError(t, err)

	var m struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
	}
	require.NoError(t, json.Unmarshal(b, &m), "Manifest() = %s", b)
	// The app is the whole of its own origin.
	assert.Equal(t, "/", m.ID)
	assert.Equal(t, m.ID, m.StartURL)
	assert.Equal(t, "Monthly Budget Tracker", m.Name)
	assert.Equal(t, "Monthly Budg", m.ShortName)
}

func TestPageManifestAndIconAreNotFoundOnAPortWithNoApp(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Page(onLaptop(t), 8400)
	assert.ErrorIs(t, err, core.ErrNotFound, "Page(8400)")
	_, err = service.Manifest(onLaptop(t), 8400)
	assert.ErrorIs(t, err, core.ErrNotFound, "Manifest(8400)")
	_, err = service.Icon(onLaptop(t), 8400, 192)
	assert.ErrorIs(t, err, core.ErrNotFound, "Icon(8400, 192)")
}

func TestIcon(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	for _, size := range []int{192, 512} {
		b, err := service.Icon(onLaptop(t), 8400, size)
		require.NoError(t, err)
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		require.NoError(t, err, "Icon(todo, %d) isn't a PNG", size)
		assert.Equal(t, size, cfg.Width, "Icon(todo, %d) width", size)
		assert.Equal(t, size, cfg.Height, "Icon(todo, %d) height", size)
	}
	for _, size := range []int{0, 180, 1024} {
		_, err := service.Icon(onLaptop(t), 8400, size)
		assert.ErrorIs(t, err, core.ErrNoIconSize, "Icon(todo, %d)", size)
	}
}

func TestLinksAreOnTheTailnet(t *testing.T) {
	service, _ := newService(t)

	assert.Equal(t, fake.TailnetDomain, service.Domain())
	// An app opens at the root of its own port.
	assert.Equal(t, "https://humhive.tail-test.ts.net:8400/", service.Link(core.App{Slug: "todo-list", Port: 8400}))
}

func TestNoLinkBeforeJoiningTheTailnet(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	require.NoError(t, err)
	defer store.Close()
	tailnet := fake.NewTailnet("")
	service := core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	assert.Empty(t, service.Domain(), "before joining: Domain()")
	assert.Empty(t, service.Link(core.App{Port: 8400}), "before joining: Link(port 8400)")
	assert.Empty(t, service.LoginLink(), "before joining: LoginLink()")
	// The store waits for the owner's Tailscale login.
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	assert.Equal(t, "https://login.tailscale.com/a/abc123", service.LoginLink(), "waiting for the login")
	tailnet.Join("humhive.example.ts.net")
	assert.Equal(t, "https://humhive.example.ts.net:8400/", service.Link(core.App{Port: 8400}), "after joining")
	assert.Empty(t, service.LoginLink(), "after joining: LoginLink()")
}

func TestUpdateKeepsTheSlugAndLink(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")
	doc := []byte("<title>Shopping list</title><p>new")

	app, err := service.Update(onLaptop(t), "todo", doc)
	require.NoError(t, err)

	// The name follows the new <title>; the slug, ID and creation time stay.
	assert.Equal(t, "id-1", app.ID)
	assert.Equal(t, "todo", app.Slug)
	assert.Equal(t, "Shopping list", app.Name)
	assert.Equal(t, string(doc), string(app.HTML))
	assert.WithinDuration(t, now, app.CreatedAt, 0)
	// It keeps its port, and so its link.
	assert.Equal(t, 8400, app.Port, "Update() should keep the port")
	page, err := service.Page(onLaptop(t), 8400)
	require.NoError(t, err)
	assert.Contains(t, string(page), "<p>new", "Page(8400), want the new HTML")
	apps, err := service.Apps(onLaptop(t))
	require.NoError(t, err)
	require.Len(t, apps, 1, "Apps(), want only the updated app")
	assert.Equal(t, "Shopping list", apps[0].Name)
}

func TestUpdateOfAnUnknownSlugSaysHowToAddTheApp(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Update(onLaptop(t), "nope", []byte("<title>Todo</title>"))

	assert.ErrorIs(t, err, core.ErrNoAppToUpdate)
	assert.ErrorIs(t, err, core.ErrNotFound)
	assert.EqualError(t, err, "no app with that slug; omit slug to create one")
	apps, _ := service.Apps(onLaptop(t))
	assert.Empty(t, apps, "Apps(), want none added")
}

func TestUpdateWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	_, err := service.Update(onLaptop(t), "todo", []byte("<h1>No title</h1>"))

	assert.ErrorIs(t, err, core.ErrNoTitle, "Update() without a <title>")
	app, err := service.App(onLaptop(t), "todo")
	require.NoError(t, err)
	assert.Equal(t, "Todo", app.Name, "App(todo), want it unchanged")
}

func TestUpdateReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Update(onLaptop(t), "todo", []byte("<title>Todo</title>"))

	require.Error(t, err, "Update() on a closed store, want the store's error")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

func TestRemoveTakesTheAppAway(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>Todo</title>", "<title>Notes</title>"} {
		deploy(t, service, doc)
	}

	app, err := service.Remove(onLaptop(t), "todo")

	require.NoError(t, err)
	assert.Equal(t, "todo", app.Slug)
	assert.Equal(t, "Todo", app.Name)
	apps, err := service.Apps(onLaptop(t))
	require.NoError(t, err)
	require.Len(t, apps, 1, "Apps(), want only notes")
	assert.Equal(t, "notes", apps[0].Slug)
	_, err = service.Page(onLaptop(t), 8400)
	assert.ErrorIs(t, err, core.ErrNotFound, "Page(8400) after Remove()")
	_, err = service.Remove(onLaptop(t), "todo")
	assert.ErrorIs(t, err, core.ErrNotFound, "Remove(todo) again")
}

// joinedWithSamsTodo returns a Service whose store has joined the tailnet as Gman, the
// admin, with an app titled Todo that Sam deployed from the tailnet.
func joinedWithSamsTodo(t *testing.T) *core.Service {
	t.Helper()
	service, _ := newService(t)
	require.NoError(t, service.Joined(t.Context(), gman))
	_, err := service.Deploy(onTailnet(t, sam), []byte("<title>Todo</title>"))
	require.NoError(t, err)
	return service
}

func TestOnlyTheOwnerOrTheAdminUpdatesAnApp(t *testing.T) {
	doc := []byte("<title>Chores</title>")
	tests := []struct {
		name string
		ctx  func(t *testing.T) context.Context
	}{
		{"its owner", func(t *testing.T) context.Context { return onTailnet(t, sam) }},
		{"the admin on the tailnet", func(t *testing.T) context.Context { return onTailnet(t, gman) }},
		{"the admin on the laptop", onLaptop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Update(tt.ctx(t), "todo", doc)

			require.NoError(t, err)
			assert.Equal(t, "Chores", app.Name)
			// The app stays Sam's, whoever updates it.
			assert.Equal(t, sam, app.Owner, "owner, want still Sam")
		})
	}
}

// samsTodoChangers are who may change Sam's app (joinedWithSamsTodo's),
// by name: Sam and the admin, on the tailnet and on the laptop.
var samsTodoChangers = map[string]func(t *testing.T) context.Context{
	"its owner":                func(t *testing.T) context.Context { return onTailnet(t, sam) },
	"the admin on the tailnet": func(t *testing.T) context.Context { return onTailnet(t, gman) },
	"the admin on the laptop":  onLaptop,
}

func TestOnlyTheOwnerOrTheAdminRemovesAnApp(t *testing.T) {
	for name, ctx := range samsTodoChangers {
		t.Run(name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Remove(ctx(t), "todo")

			require.NoError(t, err)
			assert.Equal(t, "todo", app.Slug, "Remove(), want todo removed")
		})
	}
}

func TestSomeoneElseCantChangeAnApp(t *testing.T) {
	service := joinedWithSamsTodo(t)
	kim := onTailnet(t, core.Person{Login: "kim@example.com", Name: "Kim"})
	// The login decides, not the name.
	notSam := onTailnet(t, core.Person{Login: "other@example.com", Name: "Sam"})

	for _, ctx := range []context.Context{kim, notSam} {
		_, err := service.Update(ctx, "todo", []byte("<title>Chores</title>"))
		assert.ErrorIs(t, err, core.ErrNotYours, "Update() by someone else")
		_, err = service.Remove(ctx, "todo")
		assert.ErrorIs(t, err, core.ErrNotYours, "Remove() by someone else")
	}
	assert.EqualError(t, core.ErrNotYours, "that app isn't yours; only its owner or the admin can change it")
	app, err := service.App(onLaptop(t), "todo")
	require.NoError(t, err)
	assert.Equal(t, "Todo", app.Name, "App(todo), want it unchanged")
	assert.Equal(t, sam, app.Owner, "App(todo), want it Sam's")
}

func TestAnAppWithoutAnOwnerIsTheAdminsToChange(t *testing.T) {
	// Deployed on the laptop before the store joined: no owner yet.
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	_, err := service.Update(onTailnet(t, sam), "todo", []byte("<title>Chores</title>"))
	assert.ErrorIs(t, err, core.ErrNotYours, "Update() by Sam")
	app, err := service.Update(onLaptop(t), "todo", []byte("<title>Chores</title>"))
	require.NoError(t, err, "Update() on the laptop")
	assert.Equal(t, "Chores", app.Name, "Update() on the laptop")
}

func TestChangesNeedACallerTheStoreCanTell(t *testing.T) {
	service := joinedWithSamsTodo(t)
	for name, ctx := range map[string]context.Context{
		"no caller":                        t.Context(),
		"a tailnet caller without a login": onTailnet(t, core.Person{Name: "Tagged"}),
	} {
		_, err := service.Update(ctx, "todo", []byte("<title>Chores</title>"))
		assert.ErrorIs(t, err, core.ErrUnidentified, "Update() by %s", name)
		_, err = service.Remove(ctx, "todo")
		assert.ErrorIs(t, err, core.ErrUnidentified, "Remove() by %s", name)
	}
	app, err := service.App(onLaptop(t), "todo")
	require.NoError(t, err)
	assert.Equal(t, "Todo", app.Name, "App(todo), want it unchanged")
}

func TestAnUnknownSlugIsNotFoundForAnyone(t *testing.T) {
	service := joinedWithSamsTodo(t)
	kim := onTailnet(t, core.Person{Login: "kim@example.com", Name: "Kim"})

	_, err := service.Update(kim, "nope", []byte("<title>Chores</title>"))
	assert.ErrorIs(t, err, core.ErrNoAppToUpdate, "Update(nope) by Kim")
	_, err = service.Remove(kim, "nope")
	assert.ErrorIs(t, err, core.ErrNotFound, "Remove(nope) by Kim")
}

func TestRemoveReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Remove(onLaptop(t), "todo")

	assert.Error(t, err, "Remove() on a closed store, want the store's error")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

func TestMayChange(t *testing.T) {
	tests := []struct {
		name  string
		me    core.Me
		owner core.Person
		want  bool
	}{
		{"the owner", core.Me{Person: sam}, sam, true},
		{"someone else", core.Me{Person: sam}, gman, false},
		{"the admin", core.Me{Person: gman, Admin: true}, sam, true},
		{"the admin, an app without an owner", core.Me{Admin: true}, core.Person{}, true},
		{"no login, an app without an owner", core.Me{Person: core.Person{Name: "Tagged"}}, core.Person{}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.me.MayChange(tt.owner), "%s: MayChange()", tt.name)
	}
}

func TestMayOpen(t *testing.T) {
	samsJustMe := core.App{Owner: sam, Sharing: core.JustMe}
	samsFamily := core.App{Owner: sam, Sharing: core.Family}
	tests := []struct {
		name string
		me   core.Me
		app  core.App
		want bool
	}{
		{"its owner, Just me", core.Me{Person: sam}, samsJustMe, true},
		{"someone else, Just me", core.Me{Person: kim}, samsJustMe, false},
		{"someone else, Family", core.Me{Person: kim}, samsFamily, true},
		{"the admin, Just me", core.Me{Person: gman, Admin: true}, samsJustMe, true},
		// The login decides, not the name.
		{"someone else with the owner's name", core.Me{Person: core.Person{Login: "other@example.com", Name: "Sam"}}, samsJustMe, false},
		{"no login, an app without an owner", core.Me{Person: core.Person{Name: "Tagged"}}, core.App{Sharing: core.JustMe}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.me.MayOpen(tt.app), "%s: MayOpen()", tt.name)
	}
}

// kim is someone else on the tailnet: neither an owner nor the admin.
var kim = core.Person{Login: "kim@example.com", Name: "Kim"}

func TestANewAppIsJustMe(t *testing.T) {
	service := joinedWithSamsTodo(t)

	app, err := service.App(onTailnet(t, sam), "todo")

	require.NoError(t, err)
	assert.Equal(t, core.JustMe, app.Sharing, "App(todo)")
}

// slugs is the slugs of apps.
func slugs(apps []core.App) []string {
	var s []string
	for _, app := range apps {
		s = append(s, app.Slug)
	}
	return s
}

func TestAppsListsOnlyTheAppsTheCallerMayOpen(t *testing.T) {
	service := joinedWithSamsTodo(t)
	_, err := service.Deploy(onTailnet(t, gman), []byte("<title>Chores</title>"))
	require.NoError(t, err)
	listed := func(ctx context.Context) []string {
		t.Helper()
		apps, err := service.Apps(ctx)
		require.NoError(t, err)
		return slugs(apps)
	}

	// Both are Just me: each owner sees their own, the admin sees both
	// (on the tailnet and on the laptop), and Kim sees neither.
	for name, tt := range map[string]struct {
		ctx  context.Context
		want []string
	}{
		"Sam":                      {onTailnet(t, sam), []string{"todo"}},
		"Kim":                      {onTailnet(t, kim), nil},
		"the admin on the tailnet": {onTailnet(t, gman), []string{"todo", "chores"}},
		"the admin on the laptop":  {onLaptop(t), []string{"todo", "chores"}},
	} {
		assert.Equal(t, tt.want, listed(tt.ctx), "Apps() for %s", name)
	}

	// Shared with the family, Chores is listed for everyone.
	_, err = service.Share(onTailnet(t, gman), "chores", core.Family)
	require.NoError(t, err)
	assert.Equal(t, []string{"chores"}, listed(onTailnet(t, kim)), "Apps() for Kim after sharing")
	assert.Equal(t, []string{"todo", "chores"}, listed(onTailnet(t, sam)), "Apps() for Sam after sharing")
}

func TestAppsNeedACallerTheStoreCanTell(t *testing.T) {
	service := joinedWithSamsTodo(t)

	_, err := service.Apps(t.Context())

	assert.ErrorIs(t, err, core.ErrUnidentified, "Apps() with no caller")
}

// failingList is a store whose List fails.
type failingList struct{ core.Store }

var errList = errors.New("can't list")

func (failingList) List(context.Context) ([]core.App, error) { return nil, errList }

func TestAppsReportsAStoreFailure(t *testing.T) {
	_, store := newService(t)
	service := core.NewService(failingList{store}, &fake.Clock{T: now}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain))

	_, err := service.Apps(onLaptop(t))

	assert.ErrorIs(t, err, errList, "Apps(), want the store's error")
}

// opening opens every part of the app with the slug, on the port, as the
// caller in ctx: its stored app, by slug and by port, its page, manifest
// and icon, and returns the errors.
func opening(service *core.Service, ctx context.Context, slug string, port int) []error {
	_, app := service.App(ctx, slug)
	_, on := service.AppOn(ctx, port)
	_, page := service.Page(ctx, port)
	_, manifest := service.Manifest(ctx, port)
	_, icon := service.Icon(ctx, port, 192)
	return []error{app, on, page, manifest, icon}
}

func TestOnlyWhoMayOpenAnAppOpensIt(t *testing.T) {
	service := joinedWithSamsTodo(t)
	check := func(who string, ctx context.Context, want error) {
		t.Helper()
		for _, err := range opening(service, ctx, "todo", 8400) {
			assert.ErrorIs(t, err, want, "opening todo as %s", who)
		}
	}

	check("Sam, its owner", onTailnet(t, sam), nil)
	check("the admin on the tailnet", onTailnet(t, gman), nil)
	check("the admin on the laptop", onLaptop(t), nil)
	check("Kim", onTailnet(t, kim), core.ErrNotShared)
	check("no one the store can tell", t.Context(), core.ErrUnidentified)

	// Shared with the family, Kim opens it; taken back, Kim can't.
	_, err := service.Share(onTailnet(t, sam), "todo", core.Family)
	require.NoError(t, err)
	check("Kim, once shared", onTailnet(t, kim), nil)
	_, err = service.Share(onTailnet(t, sam), "todo", core.JustMe)
	require.NoError(t, err)
	check("Kim, once taken back", onTailnet(t, kim), core.ErrNotShared)
	// An app that isn't there is not found, whoever asks.
	for _, err := range opening(service, onTailnet(t, kim), "nope", 8999) {
		assert.ErrorIs(t, err, core.ErrNotFound, "opening nope as Kim")
	}
	assert.EqualError(t, core.ErrNotShared, "that app is not shared with you")
}

func TestOnlyTheOwnerOrTheAdminSharesAnApp(t *testing.T) {
	for name, ctx := range samsTodoChangers {
		t.Run(name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Share(ctx(t), "todo", core.Family)

			// It stays Sam's, whoever shares it.
			require.NoError(t, err)
			assert.Equal(t, "todo", app.Slug, "Share()")
			assert.Equal(t, core.Family, app.Sharing, "Share()")
			assert.Equal(t, sam, app.Owner, "Share(), want it still Sam's")
		})
	}
}

func TestShareRefusals(t *testing.T) {
	service := joinedWithSamsTodo(t)
	tests := []struct {
		name    string
		ctx     context.Context
		slug    string
		sharing core.Sharing
		want    error
	}{
		{"someone else", onTailnet(t, kim), "todo", core.Family, core.ErrNotYours},
		{"no one the store can tell", t.Context(), "todo", core.Family, core.ErrUnidentified},
		{"an unknown slug", onTailnet(t, sam), "nope", core.Family, core.ErrNotFound},
		{"an unknown sharing", onTailnet(t, sam), "todo", core.Sharing("everyone"), core.ErrNoSuchSharing},
	}
	for _, tt := range tests {
		_, err := service.Share(tt.ctx, tt.slug, tt.sharing)
		assert.ErrorIs(t, err, tt.want, "Share() by %s", tt.name)
	}
	// Nothing changed: Kim still can't open it.
	_, err := service.App(onTailnet(t, kim), "todo")
	assert.ErrorIs(t, err, core.ErrNotShared, "App(todo) as Kim: still Just me")
}

// Each app gets a port of its own, which the node opens; removing it closes
// the port, which no later app gets, even one with its slug.
func TestEachAppIsServedOnAPortOfItsOwn(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service, _ := storetest.NewService(t, now, tailnet)

	todo, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))
	require.NoError(t, err)
	require.Equal(t, 8400, todo.Port, "Deploy(Todo)'s port")
	notes, err := service.Deploy(onLaptop(t), []byte("<title>Notes</title>"))
	require.NoError(t, err)
	require.Equal(t, 8401, notes.Port, "Deploy(Notes)'s port")
	assert.True(t, tailnet.Serves(8400), "the node should serve port 8400")
	assert.True(t, tailnet.Serves(8401), "the node should serve port 8401")
	got, err := service.AppOn(onLaptop(t), 8401)
	require.NoError(t, err)
	assert.Equal(t, "notes", got.Slug, "AppOn(8401)")

	_, err = service.Remove(onLaptop(t), "todo")
	require.NoError(t, err)
	assert.False(t, tailnet.Serves(8400), "after removing todo, port 8400 should be closed")
	assert.True(t, tailnet.Serves(8401), "after removing todo, port 8401 should still be open")
	again, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))
	require.NoError(t, err)
	assert.Equal(t, "todo", again.Slug, "Deploy(Todo) again")
	assert.Equal(t, 8402, again.Port, "Deploy(Todo) again")
	// The old port finds nothing, though the slug is back.
	_, err = service.AppOn(onLaptop(t), 8400)
	assert.ErrorIs(t, err, core.ErrNotFound, "AppOn(8400)")
	assert.False(t, tailnet.Serves(8400), "port 8400 should stay closed for good")
}

// fullStore is a store that has given every port.
type fullStore struct{ core.Store }

func (fullStore) Add(context.Context, core.App, core.PortRange) (core.App, error) {
	return core.App{}, core.ErrNoPortsLeft
}

func TestDeployIsRefusedOnceEveryPortIsGiven(t *testing.T) {
	_, store := newService(t)
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service := core.NewService(fullStore{store}, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	_, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))

	assert.ErrorIs(t, err, core.ErrNoPortsLeft)
	assert.EqualError(t, core.ErrNoPortsLeft, "the store has given out every app address it has (ports 8400 to 8999) and never gives one out twice, "+
		"so it can't add a new app, even after removing one; replace an app you no longer need instead, by updating it with the new app")
	assert.False(t, tailnet.Serves(8400), "the node should open no port")
}
