package sqlite

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// add adds the apps to the store, failing the test if it can't.
func add(t *testing.T, store *Store, apps ...core.App) {
	t.Helper()
	for _, app := range apps {
		_, err := store.Add(t.Context(), app, core.AppPorts)
		require.NoError(t, err)
	}
}

func todo(id, slug string) core.App {
	return core.App{ID: id, Slug: slug, Name: "Todo", HTML: []byte("<title>Todo</title>"), CreatedAt: when, Sharing: core.JustMe}
}

func TestAddThenGet(t *testing.T) {
	store := memory(t)

	add(t, store, todo("id-1", "todo"))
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
	add(t, store, todo("id-1", "todo"))

	_, err := store.Add(t.Context(), todo("id-2", "todo"), core.AppPorts)

	assert.ErrorIs(t, err, core.ErrSlugTaken)
	apps, _ := store.List(t.Context())
	assert.Len(t, apps, 1, "want only the first app")
}

func TestAddReportsOtherErrors(t *testing.T) {
	store := memory(t)
	add(t, store, todo("id-1", "todo"))

	// The same ID with another slug isn't a slug clash.
	_, err := store.Add(t.Context(), todo("id-1", "other"), core.AppPorts)

	assert.Error(t, err)
	assert.NotErrorIs(t, err, core.ErrSlugTaken)
}

func TestListIsOldestFirstWithoutHTML(t *testing.T) {
	store := memory(t)
	later := todo("id-1", "later")
	later.CreatedAt = when.Add(time.Hour)
	for _, app := range []core.App{later, todo("id-2", "first"), todo("id-3", "second")} {
		add(t, store, app)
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

	_, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts)
	assert.Error(t, err, "Add() on a closed store")
	_, err = store.List(t.Context())
	assert.Error(t, err, "List() on a closed store")
	_, err = store.Replace(t.Context(), todo("id-1", "todo"), when, admin)
	assert.Error(t, err, "Replace() on a closed store")
	assert.NotErrorIs(t, err, core.ErrNotFound)
	_, err = store.Remove(t.Context(), "todo", admin)
	assert.Error(t, err, "Remove() on a closed store")
	assert.NotErrorIs(t, err, core.ErrNotFound)
	_, err = store.Share(t.Context(), "todo", core.Family, admin)
	assert.Error(t, err, "Share() on a closed store")
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

// The apps, and the ports given, stay in the file: a removed app's port
// is never given again, even to an app with its slug, after a restart too.
func TestOpenKeepsAppsInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store := opened(t, path)
	add(t, store, todo("id-1", "todo"), todo("id-2", "gone"))
	_, err := store.Remove(t.Context(), "gone", admin)
	require.NoError(t, err)

	again := reopened(t, store, path)

	_, err = again.Get(t.Context(), "todo")
	assert.NoError(t, err, "Get() after reopening")
	added, err := again.Add(t.Context(), todo("id-3", "gone"), core.AppPorts)
	require.NoError(t, err)
	assert.Equal(t, 8402, added.Port, "Add() of the removed app's slug after reopening")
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
	add(t, store, todo("id-1", "todo"))
	first, second := when.Add(time.Hour), when.Add(2*time.Hour)

	got, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, first, admin)
	require.NoError(t, err)
	_, err = store.Replace(t.Context(), core.App{Slug: "todo", Name: "Chores", HTML: []byte("<title>Chores</title>")}, second, admin)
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

	_, err := store.Replace(t.Context(), todo("", "nope"), when, admin)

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
			store := withTodoAnd(t, tt.sql)

			_, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin)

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
	require.NoError(t, err)
	defer store.Close()

	updated, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin)
	require.NoError(t, err)
	require.Equal(t, "id-1", updated.ID)
	require.Equal(t, "Tasks", updated.Name)
	assert.Equal(t, []string{"Todo <title>Todo</title> 2026-12-13T09:00:00Z"}, versions(t, store, "id-1"),
		"versions after Replace()")
	_, err = store.Remove(t.Context(), "todo", admin)
	require.NoError(t, err)
	assert.Empty(t, versions(t, store, "id-1"), "versions after Remove()")
}

func TestRemoveDeletesTheAppAndItsVersions(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), todo("id-2", "other")} {
		add(t, store, app)
		_, err := store.Replace(t.Context(), core.App{Slug: app.Slug, Name: "New", HTML: []byte("<title>New</title>")}, when, admin)
		require.NoError(t, err)
	}

	got, err := store.Remove(t.Context(), "todo", admin)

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
	_, err := memory(t).Remove(t.Context(), "nope", admin)

	assert.ErrorIs(t, err, core.ErrNotFound)
}

func TestRemoveReportsOtherErrors(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_deletes BEFORE DELETE ON apps BEGIN SELECT RAISE(ABORT, 'no deletes'); END`)

	_, err := store.Remove(t.Context(), "todo", admin)

	assert.Error(t, err)
	assert.NotErrorIs(t, err, core.ErrNotFound)
}

var (
	gman = core.Person{Login: "gman@example.com", Name: "Gman"}
	sam  = core.Person{Login: "sam@example.com", Name: "Sam"}
	// admin may change any app; asSam and asGman only their own.
	admin  = core.Me{Person: gman, Admin: true}
	asSam  = core.Me{Person: sam}
	asGman = core.Me{Person: gman}
)

func TestOnlyTheOwnerOrTheAdminChangesAnApp(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{owned("id-1", "todo", sam), todo("id-2", "nobodys")} {
		add(t, store, app)
	}
	tasks := core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}

	// Someone else changes nothing, and nor does a caller without a login
	// on an app without an owner: an empty login matches no one.
	for _, tt := range []struct {
		slug string
		by   core.Me
	}{{"todo", asGman}, {"nobodys", core.Me{Person: core.Person{Name: "Tagged"}}}} {
		_, err := store.Replace(t.Context(), core.App{Slug: tt.slug, Name: "Tasks", HTML: tasks.HTML}, when, tt.by)
		assert.ErrorIs(t, err, core.ErrNotYours, "Replace(%s) by %+v", tt.slug, tt.by)
		_, err = store.Remove(t.Context(), tt.slug, tt.by)
		assert.ErrorIs(t, err, core.ErrNotYours, "Remove(%s) by %+v", tt.slug, tt.by)
	}
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	if assert.Len(t, apps, 2, "List(), want both apps unchanged") {
		assert.Equal(t, "Todo", apps[0].Name)
		assert.Equal(t, "Todo", apps[1].Name)
	}
	assert.Empty(t, versions(t, store, "id-1"), "versions, want none kept")
	// An unknown slug is ErrNotFound for anyone: there's no owner to check.
	_, err = store.Remove(t.Context(), "nope", asGman)
	assert.ErrorIs(t, err, core.ErrNotFound, "Remove(nope) by Gman")

	// The owner changes their own app, which stays theirs.
	got, err := store.Replace(t.Context(), tasks, when, asSam)
	require.NoError(t, err, "Replace() by Sam")
	assert.Equal(t, "Tasks", got.Name, "Replace() by Sam")
	assert.Equal(t, sam, got.Owner, "Replace() by Sam, want it still Sam's")
	got, err = store.Remove(t.Context(), "todo", asSam)
	require.NoError(t, err, "Remove() by Sam")
	assert.Equal(t, sam, got.Owner, "Remove() by Sam")
	// The admin changes an app without an owner.
	got, err = store.Remove(t.Context(), "nobodys", admin)
	require.NoError(t, err, "Remove(nobodys) by the admin")
	assert.Equal(t, "nobodys", got.Slug, "Remove(nobodys) by the admin")
}

func TestReplaceAndRemoveReportAnOwnerTheyCantRead(t *testing.T) {
	store := withTodoAnd(t, `ALTER TABLE apps DROP COLUMN owner_name`)

	_, err := store.Replace(t.Context(), todo("", "todo"), when, admin)
	assert.Error(t, err, "Replace()")
	assert.NotErrorIs(t, err, core.ErrNotFound, "Replace()")
	_, err = store.Remove(t.Context(), "todo", admin)
	assert.Error(t, err, "Remove()")
	assert.NotErrorIs(t, err, core.ErrNotFound, "Remove()")
	_, err = store.Share(t.Context(), "todo", core.Family, admin)
	assert.Error(t, err, "Share()")
	assert.NotErrorIs(t, err, core.ErrNotFound, "Share()")

	var n int
	require.NoError(t, store.db.QueryRowContext(t.Context(), `SELECT count(*) FROM apps`).Scan(&n))
	assert.Equal(t, 1, n, "apps, want the app still there")
}

// owned is todo owned by p.
func owned(id, slug string, p core.Person) core.App {
	app := todo(id, slug)
	app.Owner = p
	return app
}

func TestAppsKeepTheirOwnerAndSharing(t *testing.T) {
	store := memory(t)
	samsFamilyTodo := owned("id-1", "todo", sam)
	samsFamilyTodo.Sharing = core.Family
	add(t, store, samsFamilyTodo)

	got, err := store.Get(t.Context(), "todo")
	require.NoError(t, err)
	assert.Equal(t, sam, got.Owner, "Get()")
	assert.Equal(t, core.Family, got.Sharing, "Get()")
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	if assert.Len(t, apps, 1) {
		assert.Equal(t, sam, apps[0].Owner, "List()")
		assert.Equal(t, core.Family, apps[0].Sharing, "List()")
	}
	// An update keeps the owner and the sharing, whatever the new version
	// says.
	updated, err := store.Replace(t.Context(), owned("", "todo", gman), when, admin)
	require.NoError(t, err)
	assert.Equal(t, sam, updated.Owner, "Replace()")
	assert.Equal(t, core.Family, updated.Sharing, "Replace()")
	removed, err := store.Remove(t.Context(), "todo", admin)
	require.NoError(t, err)
	assert.Equal(t, sam, removed.Owner, "Remove()")
	assert.Equal(t, core.Family, removed.Sharing, "Remove()")
}

func TestNoAdminUntilOneIsRecorded(t *testing.T) {
	store := memory(t)

	got, err := store.Admin(t.Context())
	require.NoError(t, err)
	assert.Zero(t, got, "Admin()")
	// No one to record: a tagged node joined.
	got, err = store.RecordAdmin(t.Context(), core.Person{})
	require.NoError(t, err)
	assert.Zero(t, got, "RecordAdmin(no one)")
	got, err = store.Admin(t.Context())
	require.NoError(t, err)
	assert.Zero(t, got, "Admin() after RecordAdmin(no one)")
}

func TestTheFirstAdminStays(t *testing.T) {
	store := memory(t)

	got, err := store.RecordAdmin(t.Context(), gman)
	require.NoError(t, err)
	assert.Equal(t, gman, got, "RecordAdmin(Gman)")
	for _, p := range []core.Person{sam, {}} {
		got, err := store.RecordAdmin(t.Context(), p)
		require.NoError(t, err)
		assert.Equal(t, gman, got, "RecordAdmin(%+v), want Gman still", p)
	}
	got, err = store.Admin(t.Context())
	require.NoError(t, err)
	assert.Equal(t, gman, got, "Admin()")
}

func TestRecordAdminGivesAppsWithoutAnOwnerToTheAdmin(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), owned("id-2", "notes", sam)} {
		add(t, store, app)
	}
	// No admin yet: the app without an owner stays so.
	_, err := store.RecordAdmin(t.Context(), core.Person{})
	require.NoError(t, err)
	app, _ := store.Get(t.Context(), "todo")
	assert.Zero(t, app.Owner, "todo's owner before there's an admin")

	_, err = store.RecordAdmin(t.Context(), gman)
	require.NoError(t, err)

	owners := map[string]core.Person{}
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	for _, app := range apps {
		owners[app.Slug] = app.Owner
	}
	assert.Equal(t, map[string]core.Person{"todo": gman, "notes": sam}, owners,
		"owners, want todo to go to Gman and notes to stay Sam's")
}

func TestAdminReportsErrors(t *testing.T) {
	store := memory(t)
	_, err := store.db.ExecContext(t.Context(), `DROP TABLE admin`)
	require.NoError(t, err)

	_, err = store.Admin(t.Context())
	assert.Error(t, err, "Admin() without its table")
	_, err = store.RecordAdmin(t.Context(), gman)
	assert.Error(t, err, "RecordAdmin() without the admin table")
}

func TestRecordAdminReportsAFailedHandOver(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_updates BEFORE UPDATE ON apps BEGIN SELECT RAISE(ABORT, 'no updates'); END`)

	_, err := store.RecordAdmin(t.Context(), gman)

	assert.Error(t, err, "RecordAdmin() that can't give apps to the admin")
}

// withTodoAnd is a store in memory with a todo app, then the SQL run on it
// (to make a later write fail, say).
func withTodoAnd(t *testing.T, statements string) *Store {
	t.Helper()
	store := memory(t)
	add(t, store, todo("id-1", "todo"))
	_, err := store.db.ExecContext(t.Context(), statements)
	require.NoError(t, err)
	return store
}

// The sharing column takes only Just me and Family: an app without either
// isn't saved.
func TestAddRefusesAnUnknownSharing(t *testing.T) {
	store := memory(t)
	for _, sharing := range []core.Sharing{"", "everyone"} {
		app := todo("id-1", "todo")
		app.Sharing = sharing

		_, err := store.Add(t.Context(), app, core.AppPorts)

		assert.Error(t, err, "Add() shared with %q, want the database's error", sharing)
		assert.NotErrorIs(t, err, core.ErrSlugTaken, "Add() shared with %q", sharing)
	}
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, apps, "List(), want nothing saved")
}

func TestOnlyTheOwnerOrTheAdminSharesAnApp(t *testing.T) {
	store := memory(t)
	add(t, store, owned("id-1", "todo", sam))
	sharing := func() core.Sharing {
		t.Helper()
		app, err := store.Get(t.Context(), "todo")
		require.NoError(t, err)
		return app.Sharing
	}

	// Someone else changes nothing.
	_, err := store.Share(t.Context(), "todo", core.Family, asGman)
	assert.ErrorIs(t, err, core.ErrNotYours, "Share() by Gman")
	assert.Equal(t, core.JustMe, sharing(), "sharing after Gman's try")
	// An unknown slug is ErrNotFound for anyone.
	_, err = store.Share(t.Context(), "nope", core.Family, admin)
	assert.ErrorIs(t, err, core.ErrNotFound, "Share(nope) by the admin")

	// The owner shares it with the family, and the admin takes it back.
	got, err := store.Share(t.Context(), "todo", core.Family, asSam)
	require.NoError(t, err)
	assert.Equal(t, "todo", got.Slug, "Share() by Sam")
	assert.Equal(t, core.Family, got.Sharing, "Share() by Sam")
	assert.Equal(t, sam, got.Owner, "Share() by Sam, want it still Sam's")
	assert.Nil(t, got.HTML, "Share() by Sam, want it without its HTML")
	assert.Equal(t, core.Family, sharing(), "sharing after Sam shared it")
	got, err = store.Share(t.Context(), "todo", core.JustMe, admin)
	require.NoError(t, err)
	assert.Equal(t, core.JustMe, got.Sharing, "Share() by the admin")
	assert.Equal(t, core.JustMe, sharing(), "sharing after the admin took it back")
}

func TestShareReportsAFailedUpdate(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_updates BEFORE UPDATE ON apps BEGIN SELECT RAISE(ABORT, 'no updates'); END`)

	_, err := store.Share(t.Context(), "todo", core.Family, admin)

	assert.Error(t, err, "Share(), want a database error")
	assert.NotErrorIs(t, err, core.ErrNotFound, "Share()")
}

// ports is a range of two ports, for the tests that use them all up.
var ports = core.PortRange{First: 8400, Last: 8401}

func TestAddGivesEachAppTheNextPort(t *testing.T) {
	store := memory(t)

	first, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts)
	require.NoError(t, err)
	require.Equal(t, 8400, first.Port, "Add(todo)'s port")
	assert.Equal(t, "todo", first.Slug)
	assert.Equal(t, "id-1", first.ID)
	second, err := store.Add(t.Context(), todo("id-2", "notes"), core.AppPorts)
	require.NoError(t, err)
	require.Equal(t, 8401, second.Port, "Add(notes)'s port")

	// Every way of reading an app gives its port.
	got, err := store.GetByPort(t.Context(), 8401)
	require.NoError(t, err)
	assert.Equal(t, "notes", got.Slug, "GetByPort(8401)")
	assert.Equal(t, "<title>Todo</title>", string(got.HTML), "GetByPort(8401), want its HTML")
	assert.Equal(t, 8401, got.Port, "GetByPort(8401)")
	got, err = store.Get(t.Context(), "todo")
	require.NoError(t, err)
	assert.Equal(t, 8400, got.Port, "Get(todo)")
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	if assert.Len(t, apps, 2, "List()") {
		assert.Equal(t, 8400, apps[0].Port, "List()[0]")
		assert.Equal(t, 8401, apps[1].Port, "List()[1]")
	}
	// An update and a share keep it.
	got, err = store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin)
	require.NoError(t, err)
	assert.Equal(t, 8400, got.Port, "Replace(), want the port kept")
	got, err = store.Share(t.Context(), "todo", core.Family, admin)
	require.NoError(t, err)
	assert.Equal(t, 8400, got.Port, "Share(), want the port kept")
	got, err = store.Remove(t.Context(), "todo", admin)
	require.NoError(t, err)
	assert.Equal(t, 8400, got.Port, "Remove()")
}

func TestGetByPortOfNoAppIsNotFound(t *testing.T) {
	store := withTodoAnd(t, ``)

	_, err := store.GetByPort(t.Context(), 8401)

	assert.ErrorIs(t, err, core.ErrNotFound)
}

// A slug that's taken gives away no port.
func TestATakenSlugGivesNoPort(t *testing.T) {
	store := withTodoAnd(t, ``)
	_, err := store.Add(t.Context(), todo("id-2", "todo"), core.AppPorts)
	require.ErrorIs(t, err, core.ErrSlugTaken)

	got, err := store.Add(t.Context(), todo("id-2", "todo-2"), core.AppPorts)

	require.NoError(t, err)
	assert.Equal(t, 8401, got.Port)
}

func TestAddRefusesOnceEveryPortIsGiven(t *testing.T) {
	store := memory(t)
	for i, slug := range []string{"todo", "notes"} {
		_, err := store.Add(t.Context(), todo(fmt.Sprint("id-", i), slug), ports)
		require.NoError(t, err)
	}
	// Removing an app gives no port back.
	_, err := store.Remove(t.Context(), "todo", admin)
	require.NoError(t, err)

	_, err = store.Add(t.Context(), todo("id-3", "chores"), ports)

	assert.ErrorIs(t, err, core.ErrNoPortsLeft)
	apps, err := store.List(t.Context())
	require.NoError(t, err)
	if assert.Len(t, apps, 1, "List(), want only notes") {
		assert.Equal(t, "notes", apps[0].Slug)
	}
}

func TestAddChangesNothingWhenItCantKeepThePort(t *testing.T) {
	tests := []struct{ name, sql, want string }{
		{"can't read the last port", `DROP TABLE app_ports`, `add app "other": read the last port given: `},
		{"can't record the port", `CREATE TRIGGER no_ports BEFORE UPDATE ON app_ports BEGIN SELECT RAISE(ABORT, 'no'); END`,
			`add app "other": record its port: `},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := withTodoAnd(t, tt.sql)

			_, err := store.Add(t.Context(), todo("id-2", "other"), core.AppPorts)

			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), tt.want), "Add() error = %v, want %q...", err, tt.want)
			apps, err := store.List(t.Context())
			require.NoError(t, err)
			assert.Len(t, apps, 1, "List(), want only the first app")
		})
	}
}
