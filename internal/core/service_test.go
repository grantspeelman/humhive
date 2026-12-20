package core_test

import (
	"bytes"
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

// newService returns a Service over an empty in-memory store, and the store.
func newService(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	return storetest.NewService(t, now, fake.NewTailnet(fake.TailnetDomain))
}

func TestDeployNamesTheAppAfterItsTitle(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")

	app, err := service.Deploy(t.Context(), doc)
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
	_, err := service.Deploy(t.Context(), doc)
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
	ctx := t.Context()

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
		_, err := service.Deploy(t.Context(), []byte(doc))

		assert.ErrorIs(t, err, core.ErrNoTitle, "Deploy(%q)", doc)
	}
	assert.ErrorContains(t, core.ErrNoTitle, "add one")
	assert.ErrorContains(t, core.ErrNoTitle, "<title>")
	apps, err := service.Apps(t.Context())
	require.NoError(t, err)
	assert.Empty(t, apps, "Apps(), want none added")
}

func TestDeployReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))

	require.Error(t, err, "Deploy() on a closed store, want the store's error")
	assert.NotErrorIs(t, err, core.ErrSlugTaken)
}

func TestAppsListsOldestFirst(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>B</title>", "<title>A</title>"} {
		_, err := service.Deploy(t.Context(), []byte(doc))
		require.NoError(t, err)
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
	_, err := service.Deploy(t.Context(), []byte("<title>Monthly Budget Tracker</title>"))
	require.NoError(t, err)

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
	_, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))
	require.NoError(t, err)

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
	_, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))
	require.NoError(t, err)
	doc := []byte("<title>Shopping list</title><p>new")

	app, err := service.Update(t.Context(), "todo", doc)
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

	_, err := service.Update(t.Context(), "nope", []byte("<title>Todo</title>"))

	assert.ErrorIs(t, err, core.ErrNoAppToUpdate)
	assert.ErrorIs(t, err, core.ErrNotFound)
	assert.EqualError(t, err, "no app with that slug; omit slug to create one")
	apps, _ := service.Apps(t.Context())
	assert.Empty(t, apps, "Apps(), want none added")
}

func TestUpdateWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)
	_, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))
	require.NoError(t, err)

	_, err = service.Update(t.Context(), "todo", []byte("<h1>No title</h1>"))

	assert.ErrorIs(t, err, core.ErrNoTitle, "Update() without a <title>")
	app, err := service.App(t.Context(), "todo")
	require.NoError(t, err)
	assert.Equal(t, "Todo", app.Name, "App(todo), want it unchanged")
}

func TestUpdateReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Update(t.Context(), "todo", []byte("<title>Todo</title>"))

	require.Error(t, err, "Update() on a closed store, want the store's error")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

func TestRemoveTakesTheAppAway(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>Todo</title>", "<title>Notes</title>"} {
		_, err := service.Deploy(t.Context(), []byte(doc))
		require.NoError(t, err)
	}

	app, err := service.Remove(t.Context(), "todo")

	require.NoError(t, err)
	assert.Equal(t, "todo", app.Slug)
	assert.Equal(t, "Todo", app.Name)
	apps, err := service.Apps(t.Context())
	require.NoError(t, err)
	require.Len(t, apps, 1, "Apps(), want only notes")
	assert.Equal(t, "notes", apps[0].Slug)
	_, err = service.Page(t.Context(), "todo")
	assert.ErrorIs(t, err, core.ErrNotFound, "Page(todo) after Remove()")
	_, err = service.Remove(t.Context(), "todo")
	assert.ErrorIs(t, err, core.ErrNotFound, "Remove(todo) again")
}
