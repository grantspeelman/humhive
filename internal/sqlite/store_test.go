package sqlite

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
)

var when = time.Date(2026, 12, 13, 9, 0, 0, 123, time.UTC)

func memory(t *testing.T) *Store {
	t.Helper()
	store, err := Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func todo(id, slug string) core.App {
	return core.App{ID: id, Slug: slug, Name: "Todo", HTML: []byte("<title>Todo</title>"), CreatedAt: when}
}

func TestAddThenGet(t *testing.T) {
	store := memory(t)

	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(t.Context(), "todo")

	if err != nil {
		t.Fatal(err)
	}
	want := todo("id-1", "todo")
	if got.ID != want.ID || got.Slug != want.Slug || got.Name != want.Name ||
		string(got.HTML) != string(want.HTML) || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}
}

func TestAddRefusesATakenSlug(t *testing.T) {
	store := memory(t)
	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}

	err := store.Add(t.Context(), todo("id-2", "todo"))

	if !errors.Is(err, core.ErrSlugTaken) {
		t.Errorf("Add() with a taken slug: error = %v, want ErrSlugTaken", err)
	}
	if apps, _ := store.List(t.Context()); len(apps) != 1 {
		t.Errorf("List() = %+v, want only the first app", apps)
	}
}

func TestAddReportsOtherErrors(t *testing.T) {
	store := memory(t)
	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}

	// The same ID with another slug isn't a slug clash.
	err := store.Add(t.Context(), todo("id-1", "other"))

	if err == nil || errors.Is(err, core.ErrSlugTaken) {
		t.Errorf("Add() with a used ID: error = %v, want a database error", err)
	}
}

func TestListIsOldestFirstWithoutHTML(t *testing.T) {
	store := memory(t)
	later := todo("id-1", "later")
	later.CreatedAt = when.Add(time.Hour)
	for _, app := range []core.App{later, todo("id-2", "first"), todo("id-3", "second")} {
		if err := store.Add(t.Context(), app); err != nil {
			t.Fatal(err)
		}
	}

	apps, err := store.List(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, app := range apps {
		slugs = append(slugs, app.Slug)
		if app.HTML != nil {
			t.Errorf("List() gave %s's HTML, want none", app.Slug)
		}
	}
	if len(slugs) != 3 || slugs[0] != "first" || slugs[1] != "second" || slugs[2] != "later" {
		t.Errorf("List() slugs = %q, want first, second, later", slugs)
	}
	if !apps[2].CreatedAt.Equal(later.CreatedAt) {
		t.Errorf("List() CreatedAt = %v, want %v", apps[2].CreatedAt, later.CreatedAt)
	}
}

func TestListOfNothingIsEmpty(t *testing.T) {
	apps, err := memory(t).List(t.Context())

	if err != nil || apps == nil || len(apps) != 0 {
		t.Errorf("List() = %#v, %v; want an empty list", apps, err)
	}
}

func TestGetUnknownSlugIsNotFound(t *testing.T) {
	_, err := memory(t).Get(t.Context(), "nope")

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Get(nope) error = %v, want ErrNotFound", err)
	}
}

// A row that doesn't scan: created_at that isn't a number.
func TestBadRowsAreErrors(t *testing.T) {
	store := memory(t)
	if _, err := store.db.ExecContext(t.Context(),
		`INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-1', 'bad', 'Bad', x'00', 'not a time')`); err != nil {
		t.Fatal(err)
	}

	if _, err := store.List(t.Context()); err == nil {
		t.Error("List() with a bad row: no error")
	}
	if _, err := store.Get(t.Context(), "bad"); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Get() of a bad row: error = %v, want a scan error", err)
	}
}

func TestClosedStoreErrors(t *testing.T) {
	store := memory(t)
	store.Close()

	if err := store.Add(t.Context(), todo("id-1", "todo")); err == nil {
		t.Error("Add() on a closed store: no error")
	}
	if _, err := store.List(t.Context()); err == nil {
		t.Error("List() on a closed store: no error")
	}
}

func TestOpenKeepsAppsInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	again, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if _, err := again.Get(t.Context(), "todo"); err != nil {
		t.Errorf("Get() after reopening: %v", err)
	}
}

func TestOpenTakesPathsWithURISpecialCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a?b#c%20d e")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "humhive.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := os.Stat(path); err != nil {
		t.Errorf("the database isn't at %s: %v", path, err)
	}
	var mode string
	if err := store.db.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v; want wal (the pragmas were lost)", mode, err)
	}
}

func TestOpenFailsWithoutItsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "humhive.db")

	if _, err := Open(t.Context(), path); err == nil {
		t.Error("Open() in a missing directory: no error")
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Open() made the directory (stat: %v)", err)
	}
}
