package sqlite

import (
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
	return core.App{ID: id, Slug: slug, Name: "Todo", HTML: []byte("<title>Todo</title>"), CreatedAt: when, Sharing: core.JustMe}
}

func TestAddThenGet(t *testing.T) {
	store := memory(t)

	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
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
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}

	_, err := store.Add(t.Context(), todo("id-2", "todo"), core.AppPorts)

	if !errors.Is(err, core.ErrSlugTaken) {
		t.Errorf("Add() with a taken slug: error = %v, want ErrSlugTaken", err)
	}
	if apps, _ := store.List(t.Context()); len(apps) != 1 {
		t.Errorf("List() = %+v, want only the first app", apps)
	}
}

func TestAddReportsOtherErrors(t *testing.T) {
	store := memory(t)
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}

	// The same ID with another slug isn't a slug clash.
	_, err := store.Add(t.Context(), todo("id-1", "other"), core.AppPorts)

	if err == nil || errors.Is(err, core.ErrSlugTaken) {
		t.Errorf("Add() with a used ID: error = %v, want a database error", err)
	}
}

func TestListIsOldestFirstWithoutHTML(t *testing.T) {
	store := memory(t)
	later := todo("id-1", "later")
	later.CreatedAt = when.Add(time.Hour)
	for _, app := range []core.App{later, todo("id-2", "first"), todo("id-3", "second")} {
		if _, err := store.Add(t.Context(), app, core.AppPorts); err != nil {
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

	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err == nil {
		t.Error("Add() on a closed store: no error")
	}
	if _, err := store.List(t.Context()); err == nil {
		t.Error("List() on a closed store: no error")
	}
	if _, err := store.Replace(t.Context(), todo("id-1", "todo"), when, admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Replace() on a closed store: error = %v, want a database error", err)
	}
	if _, err := store.Remove(t.Context(), "todo", admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove() on a closed store: error = %v, want a database error", err)
	}
	if _, err := store.Share(t.Context(), "todo", core.Family, admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Share() on a closed store: error = %v, want a database error", err)
	}
}

func TestOpenKeepsAppsInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store := opened(t, path)
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}

	if _, err := reopened(t, store, path).Get(t.Context(), "todo"); err != nil {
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
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}
	first, second := when.Add(time.Hour), when.Add(2*time.Hour)

	got, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, first, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Chores", HTML: []byte("<title>Chores</title>")}, second, admin); err != nil {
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

	_, err := store.Replace(t.Context(), todo("", "nope"), when, admin)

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

			_, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin)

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

	updated, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin)
	if err != nil || updated.ID != "id-1" || updated.Name != "Tasks" {
		t.Fatalf("Replace() = %+v, %v; want the old app updated", updated, err)
	}
	if got, want := versions(t, store, "id-1"), []string{"Todo <title>Todo</title> 2026-12-13T09:00:00Z"}; !slices.Equal(got, want) {
		t.Errorf("versions after Replace() = %q, want %q", got, want)
	}
	if _, err := store.Remove(t.Context(), "todo", admin); err != nil {
		t.Fatal(err)
	}
	if got := versions(t, store, "id-1"); len(got) != 0 {
		t.Errorf("versions after Remove() = %q, want none", got)
	}
}

func TestRemoveDeletesTheAppAndItsVersions(t *testing.T) {
	store := memory(t)
	for _, app := range []core.App{todo("id-1", "todo"), todo("id-2", "other")} {
		if _, err := store.Add(t.Context(), app, core.AppPorts); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Replace(t.Context(), core.App{Slug: app.Slug, Name: "New", HTML: []byte("<title>New</title>")}, when, admin); err != nil {
			t.Fatal(err)
		}
	}

	got, err := store.Remove(t.Context(), "todo", admin)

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
	_, err := memory(t).Remove(t.Context(), "nope", admin)

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(nope) error = %v, want ErrNotFound", err)
	}
}

func TestRemoveReportsOtherErrors(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_deletes BEFORE DELETE ON apps BEGIN SELECT RAISE(ABORT, 'no deletes'); END`)

	_, err := store.Remove(t.Context(), "todo", admin)

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove() error = %v, want a database error", err)
	}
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
		if _, err := store.Add(t.Context(), app, core.AppPorts); err != nil {
			t.Fatal(err)
		}
	}
	tasks := core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}

	// Someone else changes nothing, and nor does a caller without a login
	// on an app without an owner: an empty login matches no one.
	for _, tt := range []struct {
		slug string
		by   core.Me
	}{{"todo", asGman}, {"nobodys", core.Me{Person: core.Person{Name: "Tagged"}}}} {
		if _, err := store.Replace(t.Context(), core.App{Slug: tt.slug, Name: "Tasks", HTML: tasks.HTML}, when, tt.by); !errors.Is(err, core.ErrNotYours) {
			t.Errorf("Replace(%s) by %+v: error = %v, want ErrNotYours", tt.slug, tt.by, err)
		}
		if _, err := store.Remove(t.Context(), tt.slug, tt.by); !errors.Is(err, core.ErrNotYours) {
			t.Errorf("Remove(%s) by %+v: error = %v, want ErrNotYours", tt.slug, tt.by, err)
		}
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 2 || apps[0].Name != "Todo" || apps[1].Name != "Todo" {
		t.Errorf("List() = %+v, %v; want both apps unchanged", apps, err)
	}
	if got := versions(t, store, "id-1"); len(got) != 0 {
		t.Errorf("versions = %q, want none kept", got)
	}
	// An unknown slug is ErrNotFound for anyone: there's no owner to check.
	if _, err := store.Remove(t.Context(), "nope", asGman); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(nope) by Gman: error = %v, want ErrNotFound", err)
	}

	// The owner changes their own app, which stays theirs.
	if got, err := store.Replace(t.Context(), tasks, when, asSam); err != nil || got.Name != "Tasks" || got.Owner != sam {
		t.Errorf("Replace() by Sam = %+v, %v; want it updated, still Sam's", got, err)
	}
	if got, err := store.Remove(t.Context(), "todo", asSam); err != nil || got.Owner != sam {
		t.Errorf("Remove() by Sam = %+v, %v; want it removed", got, err)
	}
	// The admin changes an app without an owner.
	if got, err := store.Remove(t.Context(), "nobodys", admin); err != nil || got.Slug != "nobodys" {
		t.Errorf("Remove(nobodys) by the admin = %+v, %v; want it removed", got, err)
	}
}

func TestReplaceAndRemoveReportAnOwnerTheyCantRead(t *testing.T) {
	store := withTodoAnd(t, `ALTER TABLE apps DROP COLUMN owner_name`)

	if _, err := store.Replace(t.Context(), todo("", "todo"), when, admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Replace() error = %v, want a database error", err)
	}
	if _, err := store.Remove(t.Context(), "todo", admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove() error = %v, want a database error", err)
	}
	if _, err := store.Share(t.Context(), "todo", core.Family, admin); err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Share() error = %v, want a database error", err)
	}
	var n int
	if err := store.db.QueryRowContext(t.Context(), `SELECT count(*) FROM apps`).Scan(&n); err != nil || n != 1 {
		t.Errorf("apps = %d, %v; want the app still there", n, err)
	}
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
	if _, err := store.Add(t.Context(), samsFamilyTodo, core.AppPorts); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(t.Context(), "todo")
	if err != nil || got.Owner != sam || got.Sharing != core.Family {
		t.Errorf("Get() = %+v, %v; want it owned by Sam, shared with the family", got, err)
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 1 || apps[0].Owner != sam || apps[0].Sharing != core.Family {
		t.Errorf("List() = %+v, %v; want it owned by Sam, shared with the family", apps, err)
	}
	// An update keeps the owner and the sharing, whatever the new version
	// says.
	updated, err := store.Replace(t.Context(), owned("", "todo", gman), when, admin)
	if err != nil || updated.Owner != sam || updated.Sharing != core.Family {
		t.Errorf("Replace() = %+v, %v; want it still owned by Sam, shared with the family", updated, err)
	}
	if removed, err := store.Remove(t.Context(), "todo", admin); err != nil || removed.Owner != sam || removed.Sharing != core.Family {
		t.Errorf("Remove() = %+v, %v; want it owned by Sam, shared with the family", removed, err)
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
		if _, err := store.Add(t.Context(), app, core.AppPorts); err != nil {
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
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
	return store
}

// The sharing column takes only Just me and Family: an app without either
// isn't saved.
func TestAddRefusesAnUnknownSharing(t *testing.T) {
	store := memory(t)
	for _, sharing := range []core.Sharing{"", "everyone"} {
		app := todo("id-1", "todo")
		app.Sharing = sharing

		if _, err := store.Add(t.Context(), app, core.AppPorts); err == nil || errors.Is(err, core.ErrSlugTaken) {
			t.Errorf("Add() shared with %q: error = %v, want the database's", sharing, err)
		}
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 0 {
		t.Errorf("List() = %+v, %v; want nothing saved", apps, err)
	}
}

func TestOnlyTheOwnerOrTheAdminSharesAnApp(t *testing.T) {
	store := memory(t)
	if _, err := store.Add(t.Context(), owned("id-1", "todo", sam), core.AppPorts); err != nil {
		t.Fatal(err)
	}
	sharing := func() core.Sharing {
		t.Helper()
		app, err := store.Get(t.Context(), "todo")
		if err != nil {
			t.Fatal(err)
		}
		return app.Sharing
	}

	// Someone else changes nothing.
	if _, err := store.Share(t.Context(), "todo", core.Family, asGman); !errors.Is(err, core.ErrNotYours) {
		t.Errorf("Share() by Gman: error = %v, want ErrNotYours", err)
	}
	if got := sharing(); got != core.JustMe {
		t.Errorf("sharing after Gman's try = %q, want Just me", got)
	}
	// An unknown slug is ErrNotFound for anyone.
	if _, err := store.Share(t.Context(), "nope", core.Family, admin); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Share(nope) by the admin: error = %v, want ErrNotFound", err)
	}

	// The owner shares it with the family, and the admin takes it back.
	got, err := store.Share(t.Context(), "todo", core.Family, asSam)
	if err != nil || got.Slug != "todo" || got.Sharing != core.Family || got.Owner != sam || got.HTML != nil {
		t.Errorf("Share() by Sam = %+v, %v; want todo shared with the family, still Sam's, without its HTML", got, err)
	}
	if got := sharing(); got != core.Family {
		t.Errorf("sharing after Sam shared it = %q, want Family", got)
	}
	if got, err := store.Share(t.Context(), "todo", core.JustMe, admin); err != nil || got.Sharing != core.JustMe {
		t.Errorf("Share() by the admin = %+v, %v; want todo Just me", got, err)
	}
	if got := sharing(); got != core.JustMe {
		t.Errorf("sharing after the admin took it back = %q, want Just me", got)
	}
}

func TestShareReportsAFailedUpdate(t *testing.T) {
	store := withTodoAnd(t, `CREATE TRIGGER no_updates BEFORE UPDATE ON apps BEGIN SELECT RAISE(ABORT, 'no updates'); END`)

	_, err := store.Share(t.Context(), "todo", core.Family, admin)

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Share() error = %v, want a database error", err)
	}
}

// ports is a range of two ports, for the tests that use them all up.
var ports = core.PortRange{First: 8400, Last: 8401}

func TestAddGivesEachAppTheNextPort(t *testing.T) {
	store := memory(t)

	first, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts)
	if err != nil || first.Port != 8400 || first.Slug != "todo" || first.ID != "id-1" {
		t.Fatalf("Add() = %+v, %v; want todo on port 8400", first, err)
	}
	second, err := store.Add(t.Context(), todo("id-2", "notes"), core.AppPorts)
	if err != nil || second.Port != 8401 {
		t.Fatalf("Add() = %+v, %v; want port 8401", second, err)
	}

	// Every way of reading an app gives its port.
	if got, err := store.GetByPort(t.Context(), 8401); err != nil || got.Slug != "notes" || string(got.HTML) != "<title>Todo</title>" || got.Port != 8401 {
		t.Errorf("GetByPort(8401) = %+v, %v; want notes, with its HTML", got, err)
	}
	if got, err := store.Get(t.Context(), "todo"); err != nil || got.Port != 8400 {
		t.Errorf("Get(todo) = %+v, %v; want port 8400", got, err)
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 2 || apps[0].Port != 8400 || apps[1].Port != 8401 {
		t.Errorf("List() = %+v, %v; want ports 8400 and 8401", apps, err)
	}
	// An update and a share keep it.
	if got, err := store.Replace(t.Context(), core.App{Slug: "todo", Name: "Tasks", HTML: []byte("<title>Tasks</title>")}, when, admin); err != nil || got.Port != 8400 {
		t.Errorf("Replace() = %+v, %v; want port 8400 kept", got, err)
	}
	if got, err := store.Share(t.Context(), "todo", core.Family, admin); err != nil || got.Port != 8400 {
		t.Errorf("Share() = %+v, %v; want port 8400 kept", got, err)
	}
	if got, err := store.Remove(t.Context(), "todo", admin); err != nil || got.Port != 8400 {
		t.Errorf("Remove() = %+v, %v; want port 8400", got, err)
	}
}

func TestGetByPortOfNoAppIsNotFound(t *testing.T) {
	store := withTodoAnd(t, ``)

	_, err := store.GetByPort(t.Context(), 8401)

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("GetByPort(8401) error = %v, want ErrNotFound", err)
	}
}

// A removed app's port is never given again, even to an app with its slug,
// and even after the store is opened again.
func TestARemovedAppsPortIsNeverGivenAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "humhive.db")
	store := opened(t, path)
	if _, err := store.Add(t.Context(), todo("id-1", "todo"), core.AppPorts); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Remove(t.Context(), "todo", admin); err != nil {
		t.Fatal(err)
	}

	again, err := reopened(t, store, path).Add(t.Context(), todo("id-2", "todo"), core.AppPorts)

	if err != nil || again.Port != 8401 {
		t.Errorf("Add() of the same slug again = %+v, %v; want port 8401", again, err)
	}
}

// A slug that's taken gives away no port.
func TestATakenSlugGivesNoPort(t *testing.T) {
	store := withTodoAnd(t, ``)
	if _, err := store.Add(t.Context(), todo("id-2", "todo"), core.AppPorts); !errors.Is(err, core.ErrSlugTaken) {
		t.Fatalf("Add() error = %v, want ErrSlugTaken", err)
	}

	got, err := store.Add(t.Context(), todo("id-2", "todo-2"), core.AppPorts)

	if err != nil || got.Port != 8401 {
		t.Errorf("Add() = %+v, %v; want port 8401", got, err)
	}
}

func TestAddRefusesOnceEveryPortIsGiven(t *testing.T) {
	store := memory(t)
	for i, slug := range []string{"todo", "notes"} {
		if _, err := store.Add(t.Context(), todo(fmt.Sprint("id-", i), slug), ports); err != nil {
			t.Fatal(err)
		}
	}
	// Removing an app gives no port back.
	if _, err := store.Remove(t.Context(), "todo", admin); err != nil {
		t.Fatal(err)
	}

	_, err := store.Add(t.Context(), todo("id-3", "chores"), ports)

	if !errors.Is(err, core.ErrNoPortsLeft) {
		t.Errorf("Add() error = %v, want ErrNoPortsLeft", err)
	}
	if apps, err := store.List(t.Context()); err != nil || len(apps) != 1 || apps[0].Slug != "notes" {
		t.Errorf("List() = %+v, %v; want only notes", apps, err)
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

			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("Add() error = %v, want %q...", err, tt.want)
			}
			if apps, err := store.List(t.Context()); err != nil || len(apps) != 1 {
				t.Errorf("List() = %+v, %v; want only the first app", apps, err)
			}
		})
	}
}
