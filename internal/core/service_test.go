package core_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	got, err := service.App(t.Context(), "todo-list")
	require.NoError(t, err)
	assert.Equal(t, string(doc), string(got.HTML), "App(todo-list), want the HTML as uploaded")
}

func TestPageLinksTheManifestAndIcon(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")
	_, err := service.Deploy(onLaptop(t), doc)
	require.NoError(t, err)

	page, err := service.Page(t.Context(), "todo-list")
	require.NoError(t, err)

	// The page links to the app's manifest and icon, for the Home Screen.
	want := `<html><head><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo list</title></head><h1>Todo</h1>`
	assert.Equal(t, want, string(page))
	// The stored HTML stays as uploaded, so nothing is injected twice.
	app, err := service.App(t.Context(), "todo-list")
	require.NoError(t, err)
	assert.Equal(t, string(doc), string(app.HTML), "App(todo-list).HTML, want the HTML as uploaded")
	again, err := service.Page(t.Context(), "todo-list")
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
	apps, err := service.Apps(t.Context())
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

	apps, err := service.Apps(t.Context())
	require.NoError(t, err)

	require.Len(t, apps, 2)
	assert.Equal(t, "B", apps[0].Name)
	assert.Equal(t, "A", apps[1].Name)
}

func TestAppIsNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	_, err := service.App(t.Context(), "nope")

	assert.ErrorIs(t, err, core.ErrNotFound)
}

func TestManifest(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Monthly Budget Tracker</title>")

	b, err := service.Manifest(t.Context(), "monthly-budget-tracker")
	require.NoError(t, err)

	var m struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
	}
	require.NoError(t, json.Unmarshal(b, &m), "Manifest() = %s", b)
	assert.Equal(t, "/apps/monthly-budget-tracker/", m.ID)
	assert.Equal(t, m.ID, m.StartURL)
	assert.Equal(t, "Monthly Budget Tracker", m.Name)
	assert.Equal(t, "Monthly Budg", m.ShortName)
}

func TestPageManifestAndIconAreNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Page(t.Context(), "nope")
	assert.ErrorIs(t, err, core.ErrNotFound, "Page(nope)")
	_, err = service.Manifest(t.Context(), "nope")
	assert.ErrorIs(t, err, core.ErrNotFound, "Manifest(nope)")
	_, err = service.Icon(t.Context(), "nope", 192)
	assert.ErrorIs(t, err, core.ErrNotFound, "Icon(nope, 192)")
}

func TestIcon(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	for _, size := range []int{192, 512} {
		b, err := service.Icon(t.Context(), "todo", size)
		require.NoError(t, err)
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		require.NoError(t, err, "Icon(todo, %d) isn't a PNG", size)
		assert.Equal(t, size, cfg.Width, "Icon(todo, %d) width", size)
		assert.Equal(t, size, cfg.Height, "Icon(todo, %d) height", size)
	}
	for _, size := range []int{0, 180, 1024} {
		_, err := service.Icon(t.Context(), "todo", size)
		assert.ErrorIs(t, err, core.ErrNoIconSize, "Icon(todo, %d)", size)
	}
}

func TestLinksAreOnTheTailnet(t *testing.T) {
	service, _ := newService(t)

	assert.Equal(t, fake.TailnetDomain, service.Domain())
	assert.Equal(t, "https://humhive.tail-test.ts.net/apps/todo-list/", service.Link("todo-list"))
}

func TestNoLinkBeforeJoiningTheTailnet(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	require.NoError(t, err)
	defer store.Close()
	tailnet := fake.NewTailnet("")
	service := core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	assert.Empty(t, service.Domain(), "before joining: Domain()")
	assert.Empty(t, service.Link("todo"), "before joining: Link(todo)")
	assert.Empty(t, service.LoginLink(), "before joining: LoginLink()")
	// The store waits for the owner's Tailscale login.
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	assert.Equal(t, "https://login.tailscale.com/a/abc123", service.LoginLink(), "waiting for the login")
	tailnet.Join("humhive.example.ts.net")
	assert.Equal(t, "https://humhive.example.ts.net/apps/todo/", service.Link("todo"), "after joining")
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
	page, err := service.Page(t.Context(), "todo")
	require.NoError(t, err)
	assert.Contains(t, string(page), "<p>new", "Page(todo), want the new HTML")
	apps, err := service.Apps(t.Context())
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
	apps, _ := service.Apps(t.Context())
	assert.Empty(t, apps, "Apps(), want none added")
}

func TestUpdateWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	_, err := service.Update(onLaptop(t), "todo", []byte("<h1>No title</h1>"))

	assert.ErrorIs(t, err, core.ErrNoTitle, "Update() without a <title>")
	app, err := service.App(t.Context(), "todo")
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
	apps, err := service.Apps(t.Context())
	require.NoError(t, err)
	require.Len(t, apps, 1, "Apps(), want only notes")
	assert.Equal(t, "notes", apps[0].Slug)
	_, err = service.Page(t.Context(), "todo")
	assert.ErrorIs(t, err, core.ErrNotFound, "Page(todo) after Remove()")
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

func TestOnlyTheOwnerOrTheAdminRemovesAnApp(t *testing.T) {
	for name, ctx := range map[string]func(t *testing.T) context.Context{
		"its owner":                func(t *testing.T) context.Context { return onTailnet(t, sam) },
		"the admin on the tailnet": func(t *testing.T) context.Context { return onTailnet(t, gman) },
		"the admin on the laptop":  onLaptop,
	} {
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
	app, err := service.App(t.Context(), "todo")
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
	app, err := service.App(t.Context(), "todo")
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
