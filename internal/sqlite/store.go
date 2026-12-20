// Package sqlite is the store's real adapter for core.Store: SQLite through
// modernc.org/sqlite (pure Go), with the apps' HTML kept as blobs, each
// app's owner, and the store's admin. Opening a database brings its schema
// up to date (migrations, counted in user_version). Memory gives tests the
// same store without a file.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"github.com/grantspeelman/humhive/internal/core"

	// The "sqlite" database/sql driver.
	_ "modernc.org/sqlite"
)

// The apps table holds each app's current version. versions holds the
// versions updates replaced, for a later restore (D30); removing an app
// removes them too (D32), which the trigger does, so no removal can leave
// them behind. schema is the database as it was before the first
// migration; migrations change it from there.
const schema = `
CREATE TABLE IF NOT EXISTS apps (
	id         TEXT PRIMARY KEY,
	slug       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	html       BLOB NOT NULL,
	created_at INTEGER NOT NULL -- Unix nanoseconds
);
CREATE TABLE IF NOT EXISTS versions (
	app_id      TEXT NOT NULL,
	name        TEXT NOT NULL,
	html        BLOB NOT NULL,
	replaced_at INTEGER NOT NULL -- Unix nanoseconds
);
CREATE INDEX IF NOT EXISTS versions_app_id ON versions (app_id);
CREATE TRIGGER IF NOT EXISTS apps_remove_versions AFTER DELETE ON apps BEGIN
	DELETE FROM versions WHERE app_id = OLD.id;
END`

// migrations change the schema, in order: the database's user_version is
// how many have run, so each runs once, on new databases and on ones made
// before it. They only ever add to the list.
var migrations = []string{
	// 1: every app has an owner (the login that deployed it, and the name
	// they had then; '' until the admin is known), and the store records its
	// admin, the login that first joined it to the tailnet, in its one row
	// (the family plan's S1).
	`ALTER TABLE apps ADD COLUMN owner_login TEXT NOT NULL DEFAULT '';
	ALTER TABLE apps ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';
	CREATE TABLE admin (
		id    INTEGER PRIMARY KEY CHECK (id = 1),
		login TEXT NOT NULL,
		name  TEXT NOT NULL
	)`,
}

// Store is a core.Store kept in SQLite.
type Store struct {
	db *sql.DB
}

var _ core.Store = (*Store)(nil)

// Open opens (creating if needed) the database file at path. Its directory
// must exist.
func Open(ctx context.Context, path string) (*Store, error) {
	// A file: URI, so the path is escaped: a ?, # or % in it stays part of
	// the path, and SQLite decodes it. WAL lets readers carry on while an
	// app is written; busy_timeout waits for a lock instead of failing at
	// once.
	dsn := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(path),
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
	}
	return open(ctx, dsn.String())
}

// Memory opens a new, empty database in memory, for tests. It's gone once
// closed.
func Memory(ctx context.Context) (*Store, error) {
	return open(ctx, ":memory:")
}

func open(ctx context.Context, dsn string) (*Store, error) {
	// sql.Open only checks the driver name (it connects later), and the
	// driver is imported above, so it can't fail.
	db, _ := sql.Open("sqlite", dsn)
	// One connection: an in-memory database lives only as long as its
	// connection, and SQLite takes one writer at a time anyway.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("set up the database: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// migrate runs the migrations the database hasn't had yet, each in a
// transaction with the user_version it brings the database to, so a failed
// one changes nothing. A database from a newer humhive (a higher
// user_version) is left as it is.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	// The schema has just been set up on this connection, so reading the
	// version can't fail; were it to, version 0 reruns the first migration,
	// which then fails on the columns it would add.
	db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	for ; version < len(migrations); version++ {
		_, err := db.ExecContext(ctx, fmt.Sprintf("BEGIN; %s; PRAGMA user_version = %d; COMMIT",
			migrations[version], version+1))
		if err != nil {
			// The failed statement leaves the transaction open; the caller
			// closes the database, which rolls it back.
			return fmt.Errorf("update the database to version %d: %w", version+1, err)
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Add saves a new app, or returns core.ErrSlugTaken when the slug is used.
func (s *Store) Add(ctx context.Context, app core.App) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO apps (id, slug, name, html, created_at, owner_login, owner_name) VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (slug) DO NOTHING`,
		app.ID, app.Slug, app.Name, app.HTML, app.CreatedAt.UnixNano(), app.Owner.Login, app.Owner.Name)
	if err != nil {
		return fmt.Errorf("add app %q: %w", app.Slug, err)
	}
	// SQLite always reports the rows affected, so this can't fail.
	if n, _ := res.RowsAffected(); n == 0 {
		return core.ErrSlugTaken
	}
	return nil
}

// List returns every app, oldest first, without their HTML.
func (s *Store) List(ctx context.Context) ([]core.App, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, slug, name, created_at, owner_login, owner_name FROM apps ORDER BY created_at, rowid`)
	if err != nil {
		return nil, fmt.Errorf("list apps: %w", err)
	}
	defer rows.Close()
	apps := []core.App{}
	for rows.Next() {
		var app core.App
		var created int64
		if err := rows.Scan(&app.ID, &app.Slug, &app.Name, &created, &app.Owner.Login, &app.Owner.Name); err != nil {
			return nil, fmt.Errorf("list apps: %w", err)
		}
		app.CreatedAt = time.Unix(0, created).UTC()
		apps = append(apps, app)
	}
	// An error part way through (rare: the rows are read on one connection
	// that's already open) comes with the apps read so far; callers drop them.
	return apps, rows.Err()
}

// Get returns the app with the slug, HTML included, or core.ErrNotFound.
func (s *Store) Get(ctx context.Context, slug string) (core.App, error) {
	return oneApp(s.db.QueryRowContext(ctx,
		`SELECT id, slug, name, created_at, owner_login, owner_name, html FROM apps WHERE slug = ?`, slug),
		true, "get app "+strconv.Quote(slug))
}

// oneApp reads the app row holds: its id, slug, name, created_at,
// owner_login and owner_name, then its html when withHTML is set. It
// returns core.ErrNotFound when there's no row, and otherwise says it
// couldn't do what doing names.
func oneApp(row *sql.Row, withHTML bool, doing string) (core.App, error) {
	var app core.App
	var created int64
	into := []any{&app.ID, &app.Slug, &app.Name, &created, &app.Owner.Login, &app.Owner.Name}
	if withHTML {
		into = append(into, &app.HTML)
	}
	err := row.Scan(into...)
	if errors.Is(err, sql.ErrNoRows) {
		return core.App{}, core.ErrNotFound
	}
	if err != nil {
		return core.App{}, fmt.Errorf("%s: %w", doing, err)
	}
	app.CreatedAt = time.Unix(0, created).UTC()
	return app, nil
}

// Replace gives the app with app.Slug app's name and HTML, keeping the
// version it replaces in versions and its owner, or returns
// core.ErrNotFound. Both happen
// in one transaction, so a failure changes nothing.
func (s *Store) Replace(ctx context.Context, app core.App, at time.Time) (core.App, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.App{}, fmt.Errorf("update app %q: %w", app.Slug, err)
	}
	// Rolling back after a commit does nothing.
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO versions (app_id, name, html, replaced_at)
		 SELECT id, name, html, ? FROM apps WHERE slug = ?`,
		at.UnixNano(), app.Slug)
	if err != nil {
		return core.App{}, fmt.Errorf("keep app %q's old version: %w", app.Slug, err)
	}
	// SQLite always reports the rows affected, so this can't fail.
	if n, _ := res.RowsAffected(); n == 0 {
		return core.App{}, core.ErrNotFound
	}
	var created int64
	err = tx.QueryRowContext(ctx,
		`UPDATE apps SET name = ?, html = ? WHERE slug = ? RETURNING id, created_at, owner_login, owner_name`,
		app.Name, app.HTML, app.Slug).Scan(&app.ID, &created, &app.Owner.Login, &app.Owner.Name)
	if err != nil {
		return core.App{}, fmt.Errorf("update app %q: %w", app.Slug, err)
	}
	app.CreatedAt = time.Unix(0, created).UTC()
	// A failed commit (rare: the one connection is already open and holds
	// the write) comes with the app; callers drop it.
	return app, tx.Commit()
}

// Remove deletes the app with the slug, and its kept versions (the trigger
// in schema), and returns it without its HTML, or core.ErrNotFound.
func (s *Store) Remove(ctx context.Context, slug string) (core.App, error) {
	return oneApp(s.db.QueryRowContext(ctx,
		`DELETE FROM apps WHERE slug = ? RETURNING id, slug, name, created_at, owner_login, owner_name`, slug),
		false, "remove app "+strconv.Quote(slug))
}

// Admin returns the admin recorded by RecordAdmin, or an empty Person
// before there is one.
func (s *Store) Admin(ctx context.Context) (core.Person, error) {
	var admin core.Person
	err := s.db.QueryRowContext(ctx, `SELECT login, name FROM admin`).Scan(&admin.Login, &admin.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Person{}, nil
	}
	if err != nil {
		return core.Person{}, fmt.Errorf("read the admin: %w", err)
	}
	return admin, nil
}

// RecordAdmin records p as the admin unless one is recorded already (an
// empty p records no one), gives every app without an owner to the admin,
// and returns the admin. The two writes needn't share a transaction: each
// is whole, and the next RecordAdmin (at the next start) gives away any app
// left without an owner between them.
func (s *Store) RecordAdmin(ctx context.Context, p core.Person) (core.Person, error) {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO admin (id, login, name) SELECT 1, ?, ? WHERE ? <> '' ON CONFLICT (id) DO NOTHING`,
		p.Login, p.Name, p.Login); err != nil {
		return core.Person{}, fmt.Errorf("record the admin: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE apps SET owner_login = admin.login, owner_name = admin.name FROM admin WHERE apps.owner_login = ''`); err != nil {
		return core.Person{}, fmt.Errorf("give apps without an owner to the admin: %w", err)
	}
	return s.Admin(ctx)
}
