package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
)

var when = time.Date(2026, 12, 13, 9, 0, 0, 123, time.UTC)

func memory(t *testing.T) *Store {
	t.Helper()
	store, err := Memory(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return store
}

func todo(id, slug string) core.App {
	return core.App{ID: id, Slug: slug, Name: "Todo", HTML: []byte("<title>Todo</title>"), CreatedAt: when}
}

func TestAddThenGet(t *testing.T) {
	store := memory(t)

	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))
	got, err := store.Get(t.Context(), "todo")

	require.NoError(t, err)
	want := todo("id-1", "todo")
	assert.Equal(t, want.ID, got.ID)
	assert.Equal(t, want.Slug, got.Slug)
	assert.Equal(t, want.Name, got.Name)
	assert.Equal(t, string(want.HTML), string(got.HTML))
	assert.WithinDuration(t, want.CreatedAt, got.CreatedAt, 0)
}

func TestAddRefusesATakenSlug(t *testing.T) {
	store := memory(t)
	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))

	err := store.Add(t.Context(), todo("id-2", "todo"))

	assert.ErrorIs(t, err, core.ErrSlugTaken)
	apps, _ := store.List(t.Context())
	assert.Len(t, apps, 1, "want only the first app")
}

func TestAddReportsOtherErrors(t *testing.T) {
	store := memory(t)
	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))

	// The same ID with another slug isn't a slug clash.
	err := store.Add(t.Context(), todo("id-1", "other"))

	assert.Error(t, err)
	assert.NotErrorIs(t, err, core.ErrSlugTaken)
}

func TestListIsOldestFirstWithoutHTML(t *testing.T) {
	store := memory(t)
	later := todo("id-1", "later")
	later.CreatedAt = when.Add(time.Hour)
	for _, app := range []core.App{later, todo("id-2", "first"), todo("id-3", "second")} {
		require.NoError(t, store.Add(t.Context(), app))
	}

	apps, err := store.List(t.Context())

	require.NoError(t, err)
	var slugs []string
	for _, app := range apps {
		slugs = append(slugs, app.Slug)
		assert.Nil(t, app.HTML, "List() gave %s's HTML", app.Slug)
	}
	require.Equal(t, []string{"first", "second", "later"}, slugs)
	assert.WithinDuration(t, later.CreatedAt, apps[2].CreatedAt, 0)
}

func TestListOfNothingIsEmpty(t *testing.T) {
	apps, err := memory(t).List(t.Context())

	require.NoError(t, err)
	assert.NotNil(t, apps)
	assert.Empty(t, apps)
}

func TestGetUnknownSlugIsNotFound(t *testing.T) {
	_, err := memory(t).Get(t.Context(), "nope")

	assert.ErrorIs(t, err, core.ErrNotFound)
}

// A row that doesn't scan: created_at that isn't a number.
func TestBadRowsAreErrors(t *testing.T) {
	store := memory(t)
	_, err := store.db.ExecContext(t.Context(),
		`INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-1', 'bad', 'Bad', x'00', 'not a time')`)
	require.NoError(t, err)

	_, err = store.List(t.Context())
	assert.Error(t, err, "List() with a bad row")
	_, err = store.Get(t.Context(), "bad")
	assert.Error(t, err, "Get() of a bad row")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

func TestClosedStoreErrors(t *testing.T) {
	store := memory(t)
	store.Close()

	assert.Error(t, store.Add(t.Context(), todo("id-1", "todo")), "Add() on a closed store")
	_, err := store.List(t.Context())
	assert.Error(t, err, "List() on a closed store")
	_, err = store.Replace(t.Context(), todo("id-1", "todo"), when)
	assert.Error(t, err, "Replace() on a closed store")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

func TestOpenKeepsAppsInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store, err := Open(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))
	require.NoError(t, store.Close())

	again, err := Open(t.Context(), path)
	require.NoError(t, err)
	defer again.Close()
	_, err = again.Get(t.Context(), "todo")
	assert.NoError(t, err, "Get() after reopening")
}

func TestOpenTakesPathsWithURISpecialCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a?b#c%20d e")
	require.NoError(t, os.Mkdir(dir, 0o700))
	path := filepath.Join(dir, "humhive.db")
	store, err := Open(t.Context(), path)
	require.NoError(t, err)
	defer store.Close()

	assert.FileExists(t, path)
	var mode string
	require.NoError(t, store.db.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode))
	assert.Equal(t, "wal", mode, "journal_mode (the pragmas were lost)")
}

func TestOpenFailsWithoutItsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "humhive.db")

	_, err := Open(t.Context(), path)
	assert.Error(t, err, "Open() in a missing directory")
	_, err = os.Stat(filepath.Dir(path))
	assert.ErrorIs(t, err, os.ErrNotExist, "Open() made the directory")
}

// versions returns the versions kept of the app with the ID, oldest first.
func versions(t *testing.T, store *Store, id string) []string {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(),
		`SELECT name, html, replaced_at FROM versions WHERE app_id = ? ORDER BY replaced_at, rowid`, id)
	require.NoError(t, err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, html string
		var at int64
		require.NoError(t, rows.Scan(&name, &html, &at))
		got = append(got, fmt.Sprintf("%s %s %s", name, html, time.Unix(0, at).UTC().Format(time.RFC3339)))
	}
	require.NoError(t, rows.Err())
	return got
}

func TestReplaceKeepsTheOldVersion(t *testing.T) {
	store := memory(t)
	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))
	first, second := when.Add(time.Hour), when.Add(2*time.Hour)

	got, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, first)
	require.NoError(t, err)
	_, err = store.Replace(t.Context(), core.App{Slug: "todo", Name: "Chores", HTML: []byte("<title>Chores</title>")}, second)
	require.NoError(t, err)

	// The app keeps its ID, slug and creation time.
	assert.Equal(t, "id-1", got.ID)
	assert.Equal(t, "todo", got.Slug)
	assert.Equal(t, "Tasks", got.Name)
	assert.Equal(t, "<title>Tasks</title>", string(got.HTML))
	assert.WithinDuration(t, when, got.CreatedAt, 0)
	now, err := store.Get(t.Context(), "todo")
	assert.NoError(t, err)
	assert.Equal(t, "Chores", now.Name)
	assert.Equal(t, "<title>Chores</title>", string(now.HTML))
	want := []string{
		"Todo <title>Todo</title> 2026-12-13T10:00:00Z",
		"Tasks <title>Tasks</title> 2026-12-13T11:00:00Z",
	}
	assert.Equal(t, want, versions(t, store, "id-1"))
}

func TestReplaceUnknownSlugIsNotFound(t *testing.T) {
	store := memory(t)

	_, err := store.Replace(t.Context(), todo("", "nope"), when)

	assert.ErrorIs(t, err, core.ErrNotFound)
	apps, _ := store.List(t.Context())
	assert.Empty(t, apps, "want nothing added")
}

func TestReplaceChangesNothingWhenItFails(t *testing.T) {
	tests := []struct {
		name, sql string
		// rollback is set for the case that fails after the old version is
		// copied, so only it shows the copy is rolled back.
		rollback bool
	}{
		{"can't keep the old version", `DROP TABLE versions`, false},
		{"can't update", `CREATE TRIGGER no_updates BEFORE UPDATE ON apps BEGIN SELECT RAISE(ABORT, 'no updates'); END`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := memory(t)
			require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))
			_, err := store.db.ExecContext(t.Context(), tt.sql)
			require.NoError(t, err)

			_, err = store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when)

			assert.Error(t, err)
			assert.NotErrorIs(t, err, core.ErrNotFound)
			app, err := store.Get(t.Context(), "todo")
			assert.NoError(t, err)
			assert.Equal(t, "Todo", app.Name, "want the app unchanged")
			if tt.rollback {
				assert.Empty(t, versions(t, store, "id-1"), "want the copy rolled back")
			}
		})
	}
}

// A database made before S7 has only the apps table; opening it adds the
// versions table and its trigger, so updates and removals work on its apps.
// There's no schema version (user_version) or migration step yet: a later
// change to an existing table will need one (D30).
func TestOpenUpgradesADatabaseFromBeforeVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	old, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	_, err = old.ExecContext(t.Context(), `
CREATE TABLE apps (
	id         TEXT PRIMARY KEY,
	slug       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	html       BLOB NOT NULL,
	created_at INTEGER NOT NULL -- Unix nanoseconds
);
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-1', 'todo', 'Todo', '<title>Todo</title>', 0)`)
	require.NoError(t, err)
	require.NoError(t, old.Close())
	store, err := Open(t.Context(), path)
	require.NoError(t, err)
	defer store.Close()

	updated, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when)
	require.NoError(t, err)
	require.Equal(t, "id-1", updated.ID)
	require.Equal(t, "Tasks", updated.Name)
	assert.Equal(t, []string{"Todo <title>Todo</title> 2026-12-13T09:00:00Z"}, versions(t, store, "id-1"),
		"versions after Replace()")
	_, err = store.Remove(t.Context(), "todo")
	require.NoError(t, err)
	assert.Empty(t, versions(t, store, "id-1"), "versions after Remove()")
}

func TestRemoveDeletesTheAppAndItsVersions(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), todo("id-2", "other")} {
		require.NoError(t, store.Add(t.Context(), app))
		_, err := store.Replace(t.Context(), core.App{Slug: app.Slug, Name: "New", HTML: []byte("<title>New</title>")}, when)
		require.NoError(t, err)
	}

	got, err := store.Remove(t.Context(), "todo")

	assert.NoError(t, err)
	assert.Equal(t, "id-1", got.ID)
	assert.Equal(t, "todo", got.Slug)
	assert.Equal(t, "New", got.Name)
	assert.Nil(t, got.HTML)
	assert.WithinDuration(t, when, got.CreatedAt, 0)
	_, err = store.Get(t.Context(), "todo")
	assert.ErrorIs(t, err, core.ErrNotFound, "Get() after Remove()")
	assert.Empty(t, versions(t, store, "id-1"), "versions of the removed app")
	// The other app and its versions stay.
	apps, _ := store.List(t.Context())
	if assert.Len(t, apps, 1) {
		assert.Equal(t, "other", apps[0].Slug)
	}
	assert.Len(t, versions(t, store, "id-2"), 1, "versions of the other app")
}

func TestRemoveUnknownSlugIsNotFound(t *testing.T) {
	_, err := memory(t).Remove(t.Context(), "nope")

	assert.ErrorIs(t, err, core.ErrNotFound)
}

func TestRemoveReportsOtherErrors(t *testing.T) {
	store := memory(t)
	require.NoError(t, store.Add(t.Context(), todo("id-1", "todo")))
	_, err := store.db.ExecContext(t.Context(),
		`CREATE TRIGGER no_deletes BEFORE DELETE ON apps BEGIN SELECT RAISE(ABORT, 'no deletes'); END`)
	require.NoError(t, err)

	_, err = store.Remove(t.Context(), "todo")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, core.ErrNotFound)
}
