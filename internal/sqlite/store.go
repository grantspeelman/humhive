// Package sqlite is the store's real adapter for core.Store: SQLite through
// modernc.org/sqlite (pure Go), with the apps' HTML kept as blobs. Memory
// gives tests the same store without a file.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	"github.com/grantspeelman/humhive/internal/core"

	// The "sqlite" database/sql driver.
	_ "modernc.org/sqlite"
)

// The apps table holds each app's current version. versions holds the
// versions updates replaced, for a later restore (D30); removing an app
// removes them too (D32), which the trigger does, so no removal can leave
// them behind.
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
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Add saves a new app, or returns core.ErrSlugTaken when the slug is used.
func (s *Store) Add(ctx context.Context, app core.App) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO apps (id, slug, name, html, created_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (slug) DO NOTHING`,
		app.ID, app.Slug, app.Name, app.HTML, app.CreatedAt.UnixNano())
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
		`SELECT id, slug, name, created_at FROM apps ORDER BY created_at, rowid`)
	if err != nil {
		return nil, fmt.Errorf("list apps: %w", err)
	}
	defer rows.Close()
	apps := []core.App{}
	for rows.Next() {
		var app core.App
		var created int64
		if err := rows.Scan(&app.ID, &app.Slug, &app.Name, &created); err != nil {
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
	var app core.App
	var created int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, slug, name, html, created_at FROM apps WHERE slug = ?`, slug).
		Scan(&app.ID, &app.Slug, &app.Name, &app.HTML, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return core.App{}, core.ErrNotFound
	}
	if err != nil {
		return core.App{}, fmt.Errorf("get app %q: %w", slug, err)
	}
	app.CreatedAt = time.Unix(0, created).UTC()
	return app, nil
}

// Replace gives the app with app.Slug app's name and HTML, keeping the
// version it replaces in versions, or returns core.ErrNotFound. Both happen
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
		`UPDATE apps SET name = ?, html = ? WHERE slug = ? RETURNING id, created_at`,
		app.Name, app.HTML, app.Slug).Scan(&app.ID, &created)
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
	var app core.App
	var created int64
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM apps WHERE slug = ? RETURNING id, slug, name, created_at`, slug).
		Scan(&app.ID, &app.Slug, &app.Name, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return core.App{}, core.ErrNotFound
	}
	if err != nil {
		return core.App{}, fmt.Errorf("remove app %q: %w", slug, err)
	}
	app.CreatedAt = time.Unix(0, created).UTC()
	return app, nil
}
