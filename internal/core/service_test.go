package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

var now = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// deploy adds an app from doc, deployed on the store's laptop.
func deploy(t *testing.T, service *core.Service, doc string) {
	t.Helper()
	if _, err := service.Deploy(onLaptop(t), []byte(doc)); err != nil {
		t.Fatal(err)
	}
}

// onLaptop is the test's context with a caller on the store's laptop (the
// loopback listener), who deploys as the admin.
func onLaptop(t *testing.T) context.Context {
	return core.WithCaller(t.Context(), core.Caller{Loopback: true})
}

// newService returns a Service over an empty in-memory store, and the store.
func newService(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain)), store
}

func TestDeployNamesTheAppAfterItsTitle(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")

	app, err := service.Deploy(onLaptop(t), doc)
	if err != nil {
		t.Fatal(err)
	}

	// The HTML is stored as uploaded.
	want := core.App{ID: "id-1", Slug: "todo-list", Name: "Todo list", HTML: doc, CreatedAt: now}
	if app.ID != want.ID || app.Slug != want.Slug || app.Name != want.Name ||
		string(app.HTML) != string(want.HTML) || !app.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("Deploy() = %+v, want %+v", app, want)
	}
	got, err := service.App(t.Context(), "todo-list")
	if err != nil || string(got.HTML) != string(doc) {
		t.Errorf("App(todo-list) = %q, %v; want the HTML as uploaded", got.HTML, err)
	}
}

func TestPageLinksTheManifestAndIcon(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")
	if _, err := service.Deploy(onLaptop(t), doc); err != nil {
		t.Fatal(err)
	}

	page, err := service.Page(t.Context(), "todo-list")
	if err != nil {
		t.Fatal(err)
	}

	// The page links to the app's manifest and icon, for the Home Screen.
	want := `<html><head><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo list</title></head><h1>Todo</h1>`
	if string(page) != want {
		t.Errorf("Page(todo-list) = %q, want %q", page, want)
	}
	// The stored HTML stays as uploaded, so nothing is injected twice.
	app, err := service.App(t.Context(), "todo-list")
	if err != nil || string(app.HTML) != string(doc) {
		t.Errorf("App(todo-list).HTML = %q, %v; want the HTML as uploaded", app.HTML, err)
	}
	if again, err := service.Page(t.Context(), "todo-list"); err != nil || string(again) != want {
		t.Errorf("Page(todo-list) again = %q, %v; want %q", again, err, want)
	}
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
		if err != nil {
			t.Fatal(err)
		}
		slugs = append(slugs, app.Slug)
	}

	want := []string{"todo", "todo-2", "todo-3", "todo-2-2"}
	for i := range want {
		if slugs[i] != want[i] {
			t.Fatalf("slugs = %q, want %q", slugs, want)
		}
	}
}

func TestDeployWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)

	for _, doc := range []string{"<h1>No title</h1>", "<title> </title>"} {
		_, err := service.Deploy(onLaptop(t), []byte(doc))

		if !errors.Is(err, core.ErrNoTitle) {
			t.Errorf("Deploy(%q) error = %v, want ErrNoTitle", doc, err)
		}
	}
	if msg := core.ErrNoTitle.Error(); !strings.Contains(msg, "add one") || !strings.Contains(msg, "<title>") {
		t.Errorf("ErrNoTitle = %q, want it to ask for a <title>", msg)
	}
	apps, err := service.Apps(t.Context())
	if err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %v, %v; want none added", apps, err)
	}
}

func TestDeployReportsAStoreFailure(t *testing.T) {
	// From the tailnet, the owner is the caller, so the first to fail is
	// the add; on the laptop, it's reading the admin.
	for name, ctx := range map[string]context.Context{"tailnet": onTailnet(t, sam), "laptop": onLaptop(t)} {
		service, store := newService(t)
		store.Close()

		_, err := service.Deploy(ctx, []byte("<title>Todo</title>"))

		if err == nil || errors.Is(err, core.ErrSlugTaken) {
			t.Errorf("Deploy() %s on a closed store: error = %v, want the store's error", name, err)
		}
	}
}

func TestAppsListsOldestFirst(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>B</title>", "<title>A</title>"} {
		deploy(t, service, doc)
	}

	apps, err := service.Apps(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(apps) != 2 || apps[0].Name != "B" || apps[1].Name != "A" {
		t.Errorf("Apps() = %+v, want B then A", apps)
	}
}

func TestAppIsNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	_, err := service.App(t.Context(), "nope")

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("App(nope) error = %v, want ErrNotFound", err)
	}
}

func TestManifest(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Monthly Budget Tracker</title>")

	b, err := service.Manifest(t.Context(), "monthly-budget-tracker")
	if err != nil {
		t.Fatal(err)
	}

	var m struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("Manifest() = %s: %v", b, err)
	}
	if m.ID != "/apps/monthly-budget-tracker/" || m.StartURL != m.ID ||
		m.Name != "Monthly Budget Tracker" || m.ShortName != "Monthly Budg" {
		t.Errorf("Manifest() = %s", b)
	}
}

func TestPageManifestAndIconAreNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	if _, err := service.Page(t.Context(), "nope"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Page(nope) error = %v, want ErrNotFound", err)
	}
	if _, err := service.Manifest(t.Context(), "nope"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Manifest(nope) error = %v, want ErrNotFound", err)
	}
	if _, err := service.Icon(t.Context(), "nope", 192); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Icon(nope, 192) error = %v, want ErrNotFound", err)
	}
}

func TestIcon(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	for _, size := range []int{192, 512} {
		b, err := service.Icon(t.Context(), "todo", size)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != size || cfg.Height != size {
			t.Errorf("Icon(todo, %d) = %dx%d PNG, %v; want %dx%d", size, cfg.Width, cfg.Height, err, size, size)
		}
	}
	for _, size := range []int{0, 180, 1024} {
		if _, err := service.Icon(t.Context(), "todo", size); !errors.Is(err, core.ErrNoIconSize) {
			t.Errorf("Icon(todo, %d) error = %v, want ErrNoIconSize", size, err)
		}
	}
}

func TestLinksAreOnTheTailnet(t *testing.T) {
	service, _ := newService(t)

	if got := service.Domain(); got != fake.TailnetDomain {
		t.Errorf("Domain() = %q, want %q", got, fake.TailnetDomain)
	}
	if got, want := service.Link("todo-list"), "https://humhive.tail-test.ts.net/apps/todo-list/"; got != want {
		t.Errorf("Link(todo-list) = %q, want %q", got, want)
	}
}

func TestNoLinkBeforeJoiningTheTailnet(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tailnet := fake.NewTailnet("")
	service := core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	if domain, link, login := service.Domain(), service.Link("todo"), service.LoginLink(); domain != "" || link != "" || login != "" {
		t.Errorf("before joining: Domain() = %q, Link(todo) = %q, LoginLink() = %q; want none", domain, link, login)
	}
	// The store waits for the owner's Tailscale login.
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	if got := service.LoginLink(); got != "https://login.tailscale.com/a/abc123" {
		t.Errorf("waiting for the login: LoginLink() = %q, want the link", got)
	}
	tailnet.Join("humhive.example.ts.net")
	if got, want := service.Link("todo"), "https://humhive.example.ts.net/apps/todo/"; got != want {
		t.Errorf("after joining: Link(todo) = %q, want %q", got, want)
	}
	if got := service.LoginLink(); got != "" {
		t.Errorf("after joining: LoginLink() = %q, want none", got)
	}
}

func TestUpdateKeepsTheSlugAndLink(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")
	doc := []byte("<title>Shopping list</title><p>new")

	app, err := service.Update(t.Context(), "todo", doc)
	if err != nil {
		t.Fatal(err)
	}

	// The name follows the new <title>; the slug, ID and creation time stay.
	if app.ID != "id-1" || app.Slug != "todo" || app.Name != "Shopping list" || string(app.HTML) != string(doc) ||
		!app.CreatedAt.Equal(now) {
		t.Errorf("Update() = %+v, want id-1 todo, named Shopping list, created %v", app, now)
	}
	if page, err := service.Page(t.Context(), "todo"); err != nil || !strings.Contains(string(page), "<p>new") {
		t.Errorf("Page(todo) = %q, %v; want the new HTML", page, err)
	}
	if apps, err := service.Apps(t.Context()); err != nil || len(apps) != 1 || apps[0].Name != "Shopping list" {
		t.Errorf("Apps() = %+v, %v; want only the updated app", apps, err)
	}
}

func TestUpdateOfAnUnknownSlugSaysHowToAddTheApp(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Update(t.Context(), "nope", []byte("<title>Todo</title>"))

	if !errors.Is(err, core.ErrNoAppToUpdate) || !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Update(nope) error = %v, want ErrNoAppToUpdate, an ErrNotFound", err)
	}
	if want := "no app with that slug; omit slug to create one"; err == nil || err.Error() != want {
		t.Errorf("Update(nope) error = %v, want %q", err, want)
	}
	if apps, _ := service.Apps(t.Context()); len(apps) != 0 {
		t.Errorf("Apps() = %+v, want none added", apps)
	}
}

func TestUpdateWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	_, err := service.Update(t.Context(), "todo", []byte("<h1>No title</h1>"))

	if !errors.Is(err, core.ErrNoTitle) {
		t.Errorf("Update() without a <title>: error = %v, want ErrNoTitle", err)
	}
	if app, err := service.App(t.Context(), "todo"); err != nil || app.Name != "Todo" {
		t.Errorf("App(todo) = %+v, %v; want it unchanged", app, err)
	}
}

func TestUpdateReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Update(t.Context(), "todo", []byte("<title>Todo</title>"))

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Update() on a closed store: error = %v, want the store's error", err)
	}
}

func TestRemoveTakesTheAppAway(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>Todo</title>", "<title>Notes</title>"} {
		deploy(t, service, doc)
	}

	app, err := service.Remove(t.Context(), "todo")

	if err != nil || app.Slug != "todo" || app.Name != "Todo" {
		t.Errorf("Remove(todo) = %+v, %v; want the removed app", app, err)
	}
	if apps, err := service.Apps(t.Context()); err != nil || len(apps) != 1 || apps[0].Slug != "notes" {
		t.Errorf("Apps() = %+v, %v; want only notes", apps, err)
	}
	if _, err := service.Page(t.Context(), "todo"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Page(todo) after Remove() error = %v, want ErrNotFound", err)
	}
	if _, err := service.Remove(t.Context(), "todo"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(todo) again: error = %v, want ErrNotFound", err)
	}
}
