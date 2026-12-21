package sqlite

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	require.NoError(t, err)
	_, err = old.ExecContext(t.Context(), statements)
	require.NoError(t, err)
	require.NoError(t, old.Close())
	return path
}

// dbVersion is the last migration goose recorded in the database.
func dbVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT max(version_id) FROM goose_db_version").Scan(&v))
	return v
}

// hasColumn says whether the apps table has the column.
func hasColumn(t *testing.T, db *sql.DB, column string) bool {
	t.Helper()
	var has bool
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT count(*) > 0 FROM pragma_table_info('apps') WHERE name = ?`, column).Scan(&has))
	return has
}

// opened is the store on the database file at path, closed when the test
// ends.
func opened(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return store
}

// reopened closes the store and opens its file again, so the migrations
// run on a database that has had them.
func reopened(t *testing.T, store *Store, path string) *Store {
	t.Helper()
	require.NoError(t, store.Close())
	return opened(t, path)
}

func TestOpenMigratesANewDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")

	store := opened(t, path)

	assert.Equal(t, 4, dbVersion(t, store.db), "version")
	assert.True(t, hasColumn(t, store.db, "owner_login"), "apps has no owner_login column")
	assert.True(t, hasColumn(t, store.db, "owner_name"), "apps has no owner_name column")
	assert.True(t, hasColumn(t, store.db, "sharing"), "apps has no sharing column")
	assert.True(t, hasColumn(t, store.db, "port"), "apps has no port column")
	assert.Equal(t, 4, dbVersion(t, reopened(t, store, path).db), "version after reopening")
}

// A database made before apps had owners gets the owner columns and the
// admin table; its apps go to the admin once the store joins.
func TestOpenUpgradesADatabaseFromBeforeOwners(t *testing.T) {
	path := oldDatabase(t, beforeOwners)

	store := opened(t, path)
	assert.Equal(t, 4, dbVersion(t, store.db), "version")
	// It's Just me, as every app is until its owner shares it.
	app, err := store.Get(t.Context(), "todo")
	require.NoError(t, err)
	assert.Zero(t, app.Owner, "Get(todo), want it without an owner yet")
	assert.Equal(t, core.JustMe, app.Sharing, "Get(todo) sharing")
	_, err = store.RecordAdmin(t.Context(), gman)
	require.NoError(t, err)

	// Opening it again runs no migration twice, and keeps the owner.
	app, err = reopened(t, store, path).Get(t.Context(), "todo")
	require.NoError(t, err)
	assert.Equal(t, gman, app.Owner, "Get(todo) after reopening")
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

	assert.Equal(t, 4, dbVersion(t, store.db), "version")
	admin, err := store.Admin(t.Context())
	require.NoError(t, err)
	assert.Equal(t, gman, admin, "Admin(), want Gman kept")
	app, err := store.Get(t.Context(), "notes")
	require.NoError(t, err)
	assert.Equal(t, sam, app.Owner, "Get(notes), want it still Sam's")
	assert.Equal(t, core.JustMe, app.Sharing, "Get(notes) sharing")
	_, err = store.RecordAdmin(t.Context(), core.Person{})
	require.NoError(t, err)
	app, err = reopened(t, store, path).Get(t.Context(), "todo")
	require.NoError(t, err)
	assert.Equal(t, gman, app.Owner, "Get(todo), want it the admin's")
}

// A database from a newer humhive, with migrations this one doesn't know,
// is left as it is.
func TestOpenLeavesANewerDatabaseAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store := opened(t, path)
	_, err := store.db.ExecContext(t.Context(),
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, 1)`)
	require.NoError(t, err)

	assert.Equal(t, 99, dbVersion(t, reopened(t, store, path).db), "version, want 99 left alone")
}

// A migration that fails changes nothing, and the store doesn't open.
func TestOpenFailsWhenAMigrationFails(t *testing.T) {
	// An index named admin stops migration 2 making the admin table.
	path := oldDatabase(t, beforeOwners+`;
CREATE INDEX admin ON versions (app_id)`)

	_, err := Open(t.Context(), path)

	if assert.Error(t, err, "Open(), want the migration's error") {
		assert.True(t, strings.HasPrefix(err.Error(), "update the database: "), "got %q", err)
	}
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	defer db.Close()
	assert.Equal(t, 1, dbVersion(t, db), "version after the failed migration")
	assert.False(t, hasColumn(t, db, "owner_login"), "apps has owner_login; want migration 2 rolled back")
}

// Migrations goose can't read (an SQL one with the Go one's number) run
// nothing.
func TestMigrateFailsOnMigrationsItCantRead(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()

	err = migrate(t.Context(), db, fstest.MapFS{"00002_clash.sql": {Data: []byte("-- +goose Up\nSELECT 1;")}})

	require.Error(t, err, "migrate(), want the error reading the migrations")
	assert.True(t, strings.HasPrefix(err.Error(), "read the database's migrations: "), "got %q", err)
}

// addOwners reports a failed look at the apps table's columns.
func TestAddOwnersReportsAFailedLook(t *testing.T) {
	store := memory(t)
	tx, err := store.db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())

	err = addOwners(t.Context(), tx)

	require.Error(t, err, "addOwners(), want the error looking for the column")
	assert.True(t, strings.HasPrefix(err.Error(), "look for apps.owner_login: "), "got %q", err)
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
	require.NoError(t, err)
	ports := map[string]int{}
	for _, app := range apps {
		ports[app.Slug] = app.Port
	}
	// Two added at the same time go in the order they were written.
	assert.Equal(t, map[string]int{"todo": 8400, "middle": 8401, "newest": 8402, "twin": 8403}, ports)
	added, err := store.Add(t.Context(), todo("id-5", "later"), core.AppPorts)
	require.NoError(t, err)
	assert.Equal(t, 8404, added.Port, "Add(), want the next port")
}

// A database with no apps gives the first app the range's first port.
func TestOpenWithNoAppsStartsPortsAtTheRangesStart(t *testing.T) {
	store := opened(t, oldDatabase(t, beforeOwners+`;
DELETE FROM apps`))

	added, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts)

	require.NoError(t, err)
	assert.Equal(t, 8400, added.Port)
}

// Two apps can't have the same port.
func TestPortsAreUnique(t *testing.T) {
	store := withTodoAnd(t, `UPDATE app_ports SET last_given = 0`)

	_, err := store.Add(t.Context(), todo("id-2", "other"), core.AppPorts)

	assert.Error(t, err, "Add() with a port another app has")
}

// The migration's first port, written into 00004_app_ports.sql, is
// core.AppPorts.First, so the two can't drift apart.
func TestMigratedPortsStartAtTheAppRange(t *testing.T) {
	store := opened(t, oldDatabase(t, beforeOwners))

	app, err := store.Get(t.Context(), "todo")

	require.NoError(t, err)
	assert.Equal(t, core.AppPorts.First, app.Port, "want core.AppPorts.First")
}
