package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	if _, err := store.Replace(t.Context(), todo("id-1", "todo"), when); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Replace() on a closed store: error = %v, want a database error", err)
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

// versions returns the versions kept of the app with the ID, oldest first.
func versions(t *testing.T, store *Store, id string) []string {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(),
		`SELECT name, html, replaced_at FROM versions WHERE app_id = ? ORDER BY replaced_at, rowid`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, html string
		var at int64
		if err := rows.Scan(&name, &html, &at); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %s %s", name, html, time.Unix(0, at).UTC().Format(time.RFC3339)))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReplaceKeepsTheOldVersion(t *testing.T) {
	store := memory(t)
	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}
	first, second := when.Add(time.Hour), when.Add(2*time.Hour)

	got, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Chores", HTML: []byte("<title>Chores</title>")}, second); err != nil {
		t.Fatal(err)
	}

	// The app keeps its ID, slug and creation time.
	if got.ID != "id-1" || got.Slug != "todo" || got.Name != "Tasks" || string(got.HTML) != "<title>Tasks</title>" ||
		!got.CreatedAt.Equal(when) {
		t.Errorf("Replace() = %+v, want id-1 todo, named Tasks, created %v", got, when)
	}
	now, err := store.Get(t.Context(), "todo")
	if err != nil || now.Name != "Chores" || string(now.HTML) != "<title>Chores</title>" {
		t.Errorf("Get() = %+v, %v; want the latest version", now, err)
	}
	want := []string{
		"Todo <title>Todo</title> 2026-12-13T10:00:00Z",
		"Tasks <title>Tasks</title> 2026-12-13T11:00:00Z",
	}
	if got := versions(t, store, "id-1"); !slices.Equal(got, want) {
		t.Errorf("versions = %q, want %q", got, want)
	}
}

func TestReplaceUnknownSlugIsNotFound(t *testing.T) {
	store := memory(t)

	_, err := store.Replace(t.Context(), todo("", "nope"), when)

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Replace(nope) error = %v, want ErrNotFound", err)
	}
	if apps, _ := store.List(t.Context()); len(apps) != 0 {
		t.Errorf("List() = %+v, want nothing added", apps)
	}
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
			store := withTodoAnd(t, tt.sql)

			_, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when)

			if err == nil || errors.Is(err, core.ErrNotFound) {
				t.Errorf("Replace() error = %v, want a database error", err)
			}
			if app, err := store.Get(t.Context(), "todo"); err != nil || app.Name != "Todo" {
				t.Errorf("Get() = %+v, %v; want the app unchanged", app, err)
			}
			if tt.rollback {
				if got := versions(t, store, "id-1"); len(got) != 0 {
					t.Errorf("versions = %q, want the copy rolled back", got)
				}
			}
		})
	}
}

// A database made before S7 has only the apps table; opening it adds the
// versions table and its trigger, so updates and removals work on its apps.
func TestOpenUpgradesADatabaseFromBeforeVersions(t *testing.T) {
	store, err := Open(t.Context(), oldDatabase(t, `
CREATE TABLE apps (
	id         TEXT PRIMARY KEY,
	slug       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	html       BLOB NOT NULL,
	created_at INTEGER NOT NULL -- Unix nanoseconds
);
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-1', 'todo', 'Todo', '<title>Todo</title>', 0)`))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	updated, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when)
	if err != nil || updated.ID != "id-1" || updated.Name != "Tasks" {
		t.Fatalf("Replace() = %+v, %v; want the old app updated", updated, err)
	}
	if got, want := versions(t, store, "id-1"), []string{"Todo <title>Todo</title> 2026-12-13T09:00:00Z"}; !slices.Equal(got, want) {
		t.Errorf("versions after Replace() = %q, want %q", got, want)
	}
	if _, err := store.Remove(t.Context(), "todo"); err != nil {
		t.Fatal(err)
	}
	if got := versions(t, store, "id-1"); len(got) != 0 {
		t.Errorf("versions after Remove() = %q, want none", got)
	}
}

func TestRemoveDeletesTheAppAndItsVersions(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), todo("id-2", "other")} {
		if err := store.Add(t.Context(), app); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Replace(t.Context(), core.App{Slug: app.Slug, Name: "New", HTML: []byte("<title>New</title>")}, when); err != nil {
			t.Fatal(err)
		}
	}

	got, err := store.Remove(t.Context(), "todo")

	if err != nil || got.ID != "id-1" || got.Slug != "todo" || got.Name != "New" || got.HTML != nil || !got.CreatedAt.Equal(when) {
		t.Errorf("Remove() = %+v, %v; want todo without its HTML", got, err)
	}
	if _, err := store.Get(t.Context(), "todo"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Get() after Remove() error = %v, want ErrNotFound", err)
	}
	if v := versions(t, store, "id-1"); len(v) != 0 {
		t.Errorf("versions of the removed app = %q, want none", v)
	}
	// The other app and its versions stay.
	if apps, _ := store.List(t.Context()); len(apps) != 1 || apps[0].Slug != "other" {
		t.Errorf("List() = %+v, want only the other app", apps)
	}
	if v := versions(t, store, "id-2"); len(v) != 1 {
		t.Errorf("versions of the other app = %q, want its one", v)
	}
}

func TestRemoveUnknownSlugIsNotFound(t *testing.T) {
	_, err := memory(t).Remove(t.Context(), "nope")

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(nope) error = %v, want ErrNotFound", err)
	}
}

func TestRemoveReportsOtherErrors(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_deletes BEFORE DELETE ON apps BEGIN SELECT RAISE(ABORT, 'no deletes'); END`)

	_, err := store.Remove(t.Context(), "todo")

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove() error = %v, want a database error", err)
	}
}

var (
	gman = core.Person{Login: "gman@example.com", Name: "Gman"}
	sam  = core.Person{Login: "sam@example.com", Name: "Sam"}
)

// owned is todo owned by p.
func owned(id, slug string, p core.Person) core.App {
	app := todo(id, slug)
	app.Owner = p
	return app
}

func TestAppsKeepTheirOwner(t *testing.T) {
	store := memory(t)
	if err := store.Add(t.Context(), owned("id-1", "todo", sam)); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(t.Context(), "todo")
	if err != nil || got.Owner != sam {
		t.Errorf("Get() = %+v, %v; want it owned by Sam", got, err)
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 1 || apps[0].Owner != sam {
		t.Errorf("List() = %+v, %v; want it owned by Sam", apps, err)
	}
	// An update keeps the owner, whoever's name is on the new version.
	updated, err := store.Replace(t.Context(), owned("", "todo", gman), when)
	if err != nil || updated.Owner != sam {
		t.Errorf("Replace() = %+v, %v; want it still owned by Sam", updated, err)
	}
	if removed, err := store.Remove(t.Context(), "todo"); err != nil || removed.Owner != sam {
		t.Errorf("Remove() = %+v, %v; want it owned by Sam", removed, err)
	}
}

func TestNoAdminUntilOneIsRecorded(t *testing.T) {
	store := memory(t)

	if admin, err := store.Admin(t.Context()); err != nil || admin != (core.Person{}) {
		t.Errorf("Admin() = %+v, %v; want no one", admin, err)
	}
	// No one to record: a tagged node joined.
	if admin, err := store.RecordAdmin(t.Context(), core.Person{}); err != nil || admin != (core.Person{}) {
		t.Errorf("RecordAdmin(no one) = %+v, %v; want no one", admin, err)
	}
	if admin, err := store.Admin(t.Context()); err != nil || admin != (core.Person{}) {
		t.Errorf("Admin() after RecordAdmin(no one) = %+v, %v; want no one", admin, err)
	}
}

func TestTheFirstAdminStays(t *testing.T) {
	store := memory(t)

	if admin, err := store.RecordAdmin(t.Context(), gman); err != nil || admin != gman {
		t.Errorf("RecordAdmin(Gman) = %+v, %v; want Gman", admin, err)
	}
	for _, p := range []core.Person{sam, {}} {
		if admin, err := store.RecordAdmin(t.Context(), p); err != nil || admin != gman {
			t.Errorf("RecordAdmin(%+v) = %+v, %v; want Gman still", p, admin, err)
		}
	}
	if admin, err := store.Admin(t.Context()); err != nil || admin != gman {
		t.Errorf("Admin() = %+v, %v; want Gman", admin, err)
	}
}

func TestRecordAdminGivesAppsWithoutAnOwnerToTheAdmin(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), owned("id-2", "notes", sam)} {
		if err := store.Add(t.Context(), app); err != nil {
			t.Fatal(err)
		}
	}
	// No admin yet: the app without an owner stays so.
	if _, err := store.RecordAdmin(t.Context(), core.Person{}); err != nil {
		t.Fatal(err)
	}
	if app, _ := store.Get(t.Context(), "todo"); app.Owner != (core.Person{}) {
		t.Errorf("todo's owner before there's an admin = %+v, want none", app.Owner)
	}

	if _, err := store.RecordAdmin(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

	owners := map[string]core.Person{}
	apps, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range apps {
		owners[app.Slug] = app.Owner
	}
	if owners["todo"] != gman || owners["notes"] != sam {
		t.Errorf("owners = %+v, want todo to go to Gman and notes to stay Sam's", owners)
	}
}

func TestAdminReportsErrors(t *testing.T) {
	store := memory(t)
	if _, err := store.db.ExecContext(t.Context(), `DROP TABLE admin`); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Admin(t.Context()); err == nil {
		t.Error("Admin() without its table: no error")
	}
	if _, err := store.RecordAdmin(t.Context(), gman); err == nil {
		t.Error("RecordAdmin() without the admin table: no error")
	}
}

func TestRecordAdminReportsAFailedHandOver(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_updates BEFORE UPDATE ON apps BEGIN SELECT RAISE(ABORT, 'no updates'); END`)

	_, err := store.RecordAdmin(t.Context(), gman)

	if err == nil {
		t.Error("RecordAdmin() that can't give apps to the admin: no error")
	}
}

// withTodoAnd is a store in memory with a todo app, then the SQL run on it
// (to make a later write fail, say).
func withTodoAnd(t *testing.T, statements string) *Store {
	t.Helper()
	store := memory(t)
	if err := store.Add(t.Context(), todo("id-1", "todo")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
	return store
}

// beforeOwners is a database made before apps had owners
// (testdata/before-owners.sql), at user_version 0, with a todo app.
var beforeOwners = func() string {
	schema, err := os.ReadFile("../../testdata/before-owners.sql")
	if err != nil {
		panic(err)
	}
	return string(schema) + `
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-1', 'todo', 'Todo', '<title>Todo</title>', 0)`
}()

// oldDatabase writes a database file with the SQL, and returns its path.
func oldDatabase(t *testing.T, statements string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "humhive.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A database made before apps had owners gets the owner columns and the
// admin table; its apps go to the admin once the store joins.
func TestOpenUpgradesADatabaseFromBeforeOwners(t *testing.T) {
	path := oldDatabase(t, beforeOwners)

	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if v := userVersion(t, store.db); v != len(migrations) {
		t.Errorf("user_version = %d, want %d", v, len(migrations))
	}
	if app, err := store.Get(t.Context(), "todo"); err != nil || app.Owner != (core.Person{}) {
		t.Errorf("Get(todo) = %+v, %v; want it without an owner yet", app, err)
	}
	if _, err := store.RecordAdmin(t.Context(), gman); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Opening it again runs no migration twice, and keeps the owner.
	again, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if app, err := again.Get(t.Context(), "todo"); err != nil || app.Owner != gman {
		t.Errorf("Get(todo) after reopening = %+v, %v; want it Gman's", app, err)
	}
}

// A database from a newer humhive, with migrations this one doesn't know,
// is left as it is.
func TestOpenLeavesANewerDatabaseAlone(t *testing.T) {
	store, err := Open(t.Context(), oldDatabase(t, beforeOwners+`;
ALTER TABLE apps ADD COLUMN owner_login TEXT NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';
CREATE TABLE admin (id INTEGER PRIMARY KEY, login TEXT NOT NULL, name TEXT NOT NULL);
PRAGMA user_version = 99`))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if v := userVersion(t, store.db); v != 99 {
		t.Errorf("user_version = %d, want 99 left alone", v)
	}
}

// A migration that fails changes nothing, and the store doesn't open.
func TestOpenFailsWhenAMigrationFails(t *testing.T) {
	// The apps table has an owner_login already, so adding it fails.
	path := oldDatabase(t, beforeOwners+`;
ALTER TABLE apps ADD COLUMN owner_name TEXT NOT NULL DEFAULT ''`)

	store, err := Open(t.Context(), path)

	if err == nil || !strings.HasPrefix(err.Error(), "update the database to version 1: ") {
		t.Errorf("Open() = %v, %v; want the migration's error", store, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v := userVersion(t, db); v != 0 {
		t.Errorf("user_version after the failed migration = %d, want 0", v)
	}
	var columns int
	if err := db.QueryRowContext(t.Context(),
		`SELECT count(*) FROM pragma_table_info('apps') WHERE name = 'owner_login'`).Scan(&columns); err != nil || columns != 0 {
		t.Errorf("owner_login columns = %d, %v; want the migration rolled back", columns, err)
	}
}

// A database whose version can't be read isn't migrated.
func TestMigrateFailsWhenTheVersionCantBeRead(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	err = migrate(t.Context(), db)

	if err == nil || !strings.HasPrefix(err.Error(), "read the database's version: ") {
		t.Errorf("migrate() = %v, want the error reading the version", err)
	}
}
