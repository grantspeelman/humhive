package core_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

var now = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// newService returns a Service over an empty in-memory store, and the store.
func newService(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}), store
}

func TestDeployNamesTheAppAfterItsTitle(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<title>Todo list</title><h1>Todo</h1>")

	app, err := service.Deploy(t.Context(), doc)
	if err != nil {
		t.Fatal(err)
	}

	want := core.App{ID: "id-1", Slug: "todo-list", Name: "Todo list", HTML: doc, CreatedAt: now}
	if app.ID != want.ID || app.Slug != want.Slug || app.Name != want.Name ||
		string(app.HTML) != string(want.HTML) || !app.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("Deploy() = %+v, want %+v", app, want)
	}
	got, err := service.App(t.Context(), "todo-list")
	if err != nil || string(got.HTML) != string(doc) {
		t.Errorf("App(todo-list) = %q, %v; want the deployed HTML", got.HTML, err)
	}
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
		_, err := service.Deploy(t.Context(), []byte(doc))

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
	service, store := newService(t)
	store.Close()

	_, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))

	if err == nil || errors.Is(err, core.ErrSlugTaken) {
		t.Errorf("Deploy() on a closed store: error = %v, want the store's error", err)
	}
}

func TestAppsListsOldestFirst(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>B</title>", "<title>A</title>"} {
		if _, err := service.Deploy(t.Context(), []byte(doc)); err != nil {
			t.Fatal(err)
		}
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
