// Package sqlite is the store's real adapter for core.Store: SQLite through
// modernc.org/sqlite (pure Go), with the apps' HTML kept as blobs, each
// app's owner, who it's shared with (core.Sharing) and its port, the
// highest port ever given (so none is given twice), and the store's
// admin. Opening a database brings its schema up to date with goose (see
// migrate.go). Memory gives tests the same store without a file.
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
	// connection, and SQLite takes one writer at a time anyway. Replace,
	// Remove and Share rely on it too: their owner check and change are race-free
	// only because no other transaction can run between them. Don't raise
	// this cap without making those transactions take the write lock first
	// (BEGIN IMMEDIATE).
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Add saves a new app with the next port in ports after the highest ever
// given (app_ports, migrations/00004_app_ports.sql), or returns
// core.ErrSlugTaken when the slug is used, or core.ErrNoPortsLeft past the
// range's end. The port is read, the app saved and the high-water mark
// raised in one transaction, so a refused or failed add gives no port away,
// and two adds never get the same one (the one connection, see open; the
// unique index on apps.port stops it too). The sharing column takes only
// core.JustMe and core.Family, so an app without a sharing isn't saved.
func (s *Store) Add(ctx context.Context, app core.App, ports core.PortRange) (core.App, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.App{}, fmt.Errorf("add app %q: %w", app.Slug, err)
	}
	// Rolling back after a commit does nothing.
	defer tx.Rollback()
	var last int
	if err := tx.QueryRowContext(ctx, `SELECT last_given FROM app_ports`).Scan(&last); err != nil {
		return core.App{}, fmt.Errorf("add app %q: read the last port given: %w", app.Slug, err)
	}
	app.Port = max(last+1, ports.First)
	if app.Port > ports.Last {
		return core.App{}, core.ErrNoPortsLeft
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO apps (id, slug, name, html, created_at, owner_login, owner_name, sharing, port) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (slug) DO NOTHING`,
		app.ID, app.Slug, app.Name, app.HTML, app.CreatedAt.UnixNano(), app.Owner.Login, app.Owner.Name, app.Sharing, app.Port)
	if err != nil {
		return core.App{}, fmt.Errorf("add app %q: %w", app.Slug, err)
	}
	// SQLite always reports the rows affected, so this can't fail.
	if n, _ := res.RowsAffected(); n == 0 {
		return core.App{}, core.ErrSlugTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE app_ports SET last_given = ?`, app.Port); err != nil {
		return core.App{}, fmt.Errorf("add app %q: record its port: %w", app.Slug, err)
	}
	// As in Replace, a failed commit comes with the app; callers drop it.
	return app, tx.Commit()
}

// List returns every app, oldest first, without their HTML.
func (s *Store) List(ctx context.Context) ([]core.App, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, slug, name, created_at, owner_login, owner_name, sharing, port FROM apps ORDER BY created_at, rowid`)
	if err != nil {
		return nil, fmt.Errorf("list apps: %w", err)
	}
	defer rows.Close()
	apps := []core.App{}
	for rows.Next() {
		var app core.App
		var created int64
		if err := rows.Scan(&app.ID, &app.Slug, &app.Name, &created, &app.Owner.Login, &app.Owner.Name, &app.Sharing, &app.Port); err != nil {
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
		`SELECT id, slug, name, created_at, owner_login, owner_name, sharing, port, html FROM apps WHERE slug = ?`, slug),
		true, "get app "+strconv.Quote(slug))
}

// GetByPort returns the app with the port, HTML included, or
// core.ErrNotFound.
func (s *Store) GetByPort(ctx context.Context, port int) (core.App, error) {
	return oneApp(s.db.QueryRowContext(ctx,
		`SELECT id, slug, name, created_at, owner_login, owner_name, sharing, port, html FROM apps WHERE port = ?`, port),
		true, "get the app on port "+strconv.Itoa(port))
}

// oneApp reads the app row holds: its id, slug, name, created_at,
// owner_login, owner_name, sharing and port, then its html when withHTML is set. It
// returns core.ErrNotFound when there's no row, and otherwise says it
// couldn't do what doing names.
func oneApp(row *sql.Row, withHTML bool, doing string) (core.App, error) {
	var app core.App
	var created int64
	into := []any{&app.ID, &app.Slug, &app.Name, &created, &app.Owner.Login, &app.Owner.Name, &app.Sharing, &app.Port}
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
// version it replaces in versions, its owner and its sharing, if by may
// change it. It returns core.ErrNotFound or core.ErrNotYours otherwise. The
// owner check, the copy and the update happen in one transaction, so a
// failure changes nothing and no other request can remove the app and add
// another with its slug between the check and the change.
func (s *Store) Replace(ctx context.Context, app core.App, at time.Time, by core.Me) (core.App, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.App{}, fmt.Errorf("update app %q: %w", app.Slug, err)
	}
	// Rolling back after a commit does nothing.
	defer tx.Rollback()
	if err := mayChange(ctx, tx, app.Slug, by, "update app"); err != nil {
		return core.App{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO versions (app_id, name, html, replaced_at)
		 SELECT id, name, html, ? FROM apps WHERE slug = ?`,
		at.UnixNano(), app.Slug); err != nil {
		return core.App{}, fmt.Errorf("keep app %q's old version: %w", app.Slug, err)
	}
	var created int64
	err = tx.QueryRowContext(ctx,
		`UPDATE apps SET name = ?, html = ? WHERE slug = ? RETURNING id, created_at, owner_login, owner_name, sharing, port`,
		app.Name, app.HTML, app.Slug).Scan(&app.ID, &created, &app.Owner.Login, &app.Owner.Name, &app.Sharing, &app.Port)
	if err != nil {
		return core.App{}, fmt.Errorf("update app %q: %w", app.Slug, err)
	}
	app.CreatedAt = time.Unix(0, created).UTC()
	// A failed commit (rare: the one connection is already open and holds
	// the write) comes with the app; callers drop it.
	return app, tx.Commit()
}

// Remove deletes the app with the slug, if by may change it, and its kept
// versions (the trigger in migrations/00001_apps.sql), and returns it
// without its HTML. It returns core.ErrNotFound or core.ErrNotYours
// otherwise. The owner check and the delete happen in one transaction, as
// in Replace.
func (s *Store) Remove(ctx context.Context, slug string, by core.Me) (core.App, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.App{}, fmt.Errorf("remove app %q: %w", slug, err)
	}
	defer tx.Rollback()
	if err := mayChange(ctx, tx, slug, by, "remove app"); err != nil {
		return core.App{}, err
	}
	app, err := oneApp(tx.QueryRowContext(ctx,
		`DELETE FROM apps WHERE slug = ? RETURNING id, slug, name, created_at, owner_login, owner_name, sharing, port`, slug),
		false, "remove app "+strconv.Quote(slug))
	if err != nil {
		return core.App{}, err
	}
	// As in Replace, a failed commit comes with the app; callers drop it.
	return app, tx.Commit()
}

// Share shares the app with the slug as sharing, if by may change it, and
// returns it without its HTML. It returns core.ErrNotFound or
// core.ErrNotYours otherwise. The owner check and the change happen in one
// transaction, as in Replace.
func (s *Store) Share(ctx context.Context, slug string, sharing core.Sharing, by core.Me) (core.App, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return core.App{}, fmt.Errorf("share app %q: %w", slug, err)
	}
	defer tx.Rollback()
	if err := mayChange(ctx, tx, slug, by, "share app"); err != nil {
		return core.App{}, err
	}
	app, err := oneApp(tx.QueryRowContext(ctx,
		`UPDATE apps SET sharing = ? WHERE slug = ? RETURNING id, slug, name, created_at, owner_login, owner_name, sharing, port`,
		sharing, slug),
		false, "share app "+strconv.Quote(slug))
	if err != nil {
		return core.App{}, err
	}
	// As in Replace, a failed commit comes with the app; callers drop it.
	return app, tx.Commit()
}

// mayChange reads, in tx, the owner of the app with the slug, and returns
// core.ErrNotFound when there's no such app and core.ErrNotYours when by
// may not change it (core.Me.MayChange decides). doing names the change,
// for other errors. The check holds until tx ends only because the pool
// has one connection (see open).
func mayChange(ctx context.Context, tx *sql.Tx, slug string, by core.Me, doing string) error {
	var owner core.Person
	err := tx.QueryRowContext(ctx, `SELECT owner_login, owner_name FROM apps WHERE slug = ?`, slug).
		Scan(&owner.Login, &owner.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return core.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("%s %q: read its owner: %w", doing, slug, err)
	}
	if !by.MayChange(owner) {
		return core.ErrNotYours
	}
	return nil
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
