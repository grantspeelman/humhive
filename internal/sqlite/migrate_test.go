package sqlite

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/grantspeelman/humhive/internal/core"
)

// beforeOwners is a database made before apps had owners
// (testdata/before-owners.sql), before goose, with a todo app.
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

// dbVersion is the last migration goose recorded in the database.
func dbVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRowContext(t.Context(), "SELECT max(version_id) FROM goose_db_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// hasColumn says whether the apps table has the column.
func hasColumn(t *testing.T, db *sql.DB, column string) bool {
	t.Helper()
	var has bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT count(*) > 0 FROM pragma_table_info('apps') WHERE name = ?`, column).Scan(&has); err != nil {
		t.Fatal(err)
	}
	return has
}

// opened is the store on the database file at path, closed when the test
// ends.
func opened(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// reopened closes the store and opens its file again, so the migrations
// run on a database that has had them.
func reopened(t *testing.T, store *Store, path string) *Store {
	t.Helper()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	return opened(t, path)
}

func TestOpenMigratesANewDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")

	store := opened(t, path)

	if v := dbVersion(t, store.db); v != 4 {
		t.Errorf("version = %d, want 4", v)
	}
	if !hasColumn(t, store.db, "owner_login") || !hasColumn(t, store.db, "owner_name") {
		t.Error("apps has no owner columns")
	}
	if !hasColumn(t, store.db, "sharing") {
		t.Error("apps has no sharing column")
	}
	if !hasColumn(t, store.db, "port") {
		t.Error("apps has no port column")
	}
	if v := dbVersion(t, reopened(t, store, path).db); v != 4 {
		t.Errorf("version after reopening = %d, want 4", v)
	}
}

// A database made before apps had owners gets the owner columns and the
// admin table; its apps go to the admin once the store joins.
func TestOpenUpgradesADatabaseFromBeforeOwners(t *testing.T) {
	path := oldDatabase(t, beforeOwners)

	store := opened(t, path)
	if v := dbVersion(t, store.db); v != 4 {
		t.Errorf("version = %d, want 4", v)
	}
	// It's Just me, as every app is until its owner shares it.
	if app, err := store.Get(t.Context(), "todo"); err != nil || app.Owner != (core.Person{}) || app.Sharing != core.JustMe {
		t.Errorf("Get(todo) = %+v, %v; want it without an owner yet, Just me", app, err)
	}
	if _, err := store.RecordAdmin(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

	// Opening it again runs no migration twice, and keeps the owner.
	again := reopened(t, store, path)
	if app, err := again.Get(t.Context(), "todo"); err != nil || app.Owner != gman {
		t.Errorf("Get(todo) after reopening = %+v, %v; want it Gman's", app, err)
	}
}

// A database the hand-written migration (before goose) brought to
// user_version 1 already has the owner columns and the admin table; goose
// takes it over and keeps its owners and admin.
func TestOpenTakesOverADatabaseTheOldMigrationUpdated(t *testing.T) {
	path := oldDatabase(t, beforeOwners+`;
ALTER TABLE apps ADD COLUMN owner_login TEXT NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';
CREATE TABLE admin (
	id    INTEGER PRIMARY KEY CHECK (id = 1),
	login TEXT NOT NULL,
	name  TEXT NOT NULL
);
INSERT INTO admin (id, login, name) VALUES (1, 'gman@example.com', 'Gman');
INSERT INTO apps (id, slug, name, html, created_at, owner_login, owner_name)
	VALUES ('id-2', 'notes', 'Notes', '<title>Notes</title>', 1, 'sam@example.com', 'Sam');
PRAGMA user_version = 1`)

	store := opened(t, path)

	if v := dbVersion(t, store.db); v != 4 {
		t.Errorf("version = %d, want 4", v)
	}
	if admin, err := store.Admin(t.Context()); err != nil || admin != gman {
		t.Errorf("Admin() = %+v, %v; want Gman kept", admin, err)
	}
	if app, err := store.Get(t.Context(), "notes"); err != nil || app.Owner != sam || app.Sharing != core.JustMe {
		t.Errorf("Get(notes) = %+v, %v; want it still Sam's, Just me", app, err)
	}
	if _, err := store.RecordAdmin(t.Context(), core.Person{}); err != nil {
		t.Fatal(err)
	}
	if app, err := reopened(t, store, path).Get(t.Context(), "todo"); err != nil || app.Owner != gman {
		t.Errorf("Get(todo) = %+v, %v; want it the admin's", app, err)
	}
}

// A database from a newer humhive, with migrations this one doesn't know,
// is left as it is.
func TestOpenLeavesANewerDatabaseAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store := opened(t, path)
	if _, err := store.db.ExecContext(t.Context(),
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, 1)`); err != nil {
		t.Fatal(err)
	}

	if v := dbVersion(t, reopened(t, store, path).db); v != 99 {
		t.Errorf("version = %d, want 99 left alone", v)
	}
}

// A migration that fails changes nothing, and the store doesn't open.
func TestOpenFailsWhenAMigrationFails(t *testing.T) {
	// An index named admin stops migration 2 making the admin table.
	path := oldDatabase(t, beforeOwners+`;
CREATE INDEX admin ON versions (app_id)`)

	store, err := Open(t.Context(), path)

	if err == nil || !strings.HasPrefix(err.Error(), "update the database: ") {
		t.Errorf("Open() = %v, %v; want the migration's error", store, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v := dbVersion(t, db); v != 1 {
		t.Errorf("version after the failed migration = %d, want 1", v)
	}
	if hasColumn(t, db, "owner_login") {
		t.Error("apps has owner_login; want migration 2 rolled back")
	}
}

// Migrations goose can't read (an SQL one with the Go one's number) run
// nothing.
func TestMigrateFailsOnMigrationsItCantRead(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	err = migrate(t.Context(), db, fstest.MapFS{"00002_clash.sql": {Data: []byte("-- +goose Up\nSELECT 1;")}})

	if err == nil || !strings.HasPrefix(err.Error(), "read the database's migrations: ") {
		t.Errorf("migrate() = %v, want the error reading the migrations", err)
	}
}

// addOwners reports a failed look at the apps table's columns.
func TestAddOwnersReportsAFailedLook(t *testing.T) {
	store := memory(t)
	tx, err := store.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	err = addOwners(t.Context(), tx)

	if err == nil || !strings.HasPrefix(err.Error(), "look for apps.owner_login: ") {
		t.Errorf("addOwners() = %v, want the error looking for the column", err)
	}
}

// A database from before apps had ports (version 3) gives its apps ports
// from 8400 in the order they were added, oldest first, and the next app
// the port after.
func TestOpenGivesAppsFromBeforePortsTheirPorts(t *testing.T) {
	path := oldDatabase(t, beforeOwners+`;
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-3', 'newest', 'Newest', '<title>Newest</title>', 2);
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-2', 'middle', 'Middle', '<title>Middle</title>', 1);
INSERT INTO apps (id, slug, name, html, created_at) VALUES ('id-4', 'twin', 'Twin', '<title>Twin</title>', 2)`)
	store := opened(t, path)

	apps, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ports := map[string]int{}
	for _, app := range apps {
		ports[app.Slug] = app.Port
	}
	// Two added at the same time go in the order they were written.
	if want := map[string]int{"todo": 8400, "middle": 8401, "newest": 8402, "twin": 8403}; !maps.Equal(ports, want) {
		t.Errorf("ports = %v, want %v", ports, want)
	}
	added, err := store.Add(t.Context(), todo("id-5", "later"), core.AppPorts)
	if err != nil || added.Port != 8404 {
		t.Errorf("Add() = %+v, %v; want the next port, 8404", added, err)
	}
}

// A database with no apps gives the first app the range's first port.
func TestOpenWithNoAppsStartsPortsAtTheRangesStart(t *testing.T) {
	store := opened(t, oldDatabase(t, beforeOwners+`;
DELETE FROM apps`))

	added, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts)

	if err != nil || added.Port != 8400 {
		t.Errorf("Add() = %+v, %v; want port 8400", added, err)
	}
}

// Two apps can't have the same port.
func TestPortsAreUnique(t *testing.T) {
	store := withTodoAnd(t, `UPDATE app_ports SET last_given = 0`)

	_, err := store.Add(t.Context(), todo("id-2", "other"), core.AppPorts)

	if err == nil {
		t.Error("Add() with a port another app has: no error")
	}
}

// The migration's first port, written into 00004_app_ports.sql, is
// core.AppPorts.First, so the two can't drift apart.
func TestMigratedPortsStartAtTheAppRange(t *testing.T) {
	store := opened(t, oldDatabase(t, beforeOwners))

	app, err := store.Get(t.Context(), "todo")

	if err != nil || app.Port != core.AppPorts.First {
		t.Errorf("Get() = %+v, %v; want port %d, core.AppPorts.First", app, err, core.AppPorts.First)
	}
}
