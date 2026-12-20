package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedded embed.FS

// migrations are the numbered SQL migrations, built into the binary. fs.Sub
// fails only on an invalid directory name, which "migrations" isn't.
var migrations, _ = fs.Sub(embedded, "migrations")

// migrate runs the migrations the database hasn't had yet, with goose: the
// SQL ones in fsys and the Go ones below. goose records each it runs in its
// goose_db_version table and runs each in a transaction, so a failed one
// changes nothing. A database from a newer humhive, with migrations this
// one doesn't know, is left as it is.
func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, fsys,
		goose.WithDisableGlobalRegistry(true),
		goose.WithGoMigrations(goose.NewGoMigration(2, &goose.GoFunc{RunTx: addOwners}, nil)))
	if err != nil {
		return fmt.Errorf("read the database's migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("update the database: %w", err)
	}
	return nil
}

// addOwners is migration 2: every app has an owner (the login that
// deployed it, and the name they had then; empty until the admin is known),
// and the store records its admin, the login that first joined it to the
// tailnet, in its one row (the family plan's S1).
//
// It's in Go, not SQL, because a database may have all this already
// without goose knowing: builds before goose migrated by hand, counting in
// user_version, and their version 1 was this change. SQLite has no ADD
// COLUMN IF NOT EXISTS, so each column is added only if apps lacks it.
func addOwners(ctx context.Context, tx *sql.Tx) error {
	statements := `CREATE TABLE IF NOT EXISTS admin (
		id    INTEGER PRIMARY KEY CHECK (id = 1),
		login TEXT NOT NULL,
		name  TEXT NOT NULL
	);`
	// The column names go into SQL unquoted, so this list is a fixed constant
	// and must never hold input.
	for _, column := range []string{"owner_login", "owner_name"} {
		var has bool
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) > 0 FROM pragma_table_info('apps') WHERE name = ?`, column).Scan(&has); err != nil {
			return fmt.Errorf("look for apps.%s: %w", column, err)
		}
		if !has {
			statements += "ALTER TABLE apps ADD COLUMN " + column + " TEXT NOT NULL DEFAULT '';"
		}
	}
	_, err := tx.ExecContext(ctx, statements)
	return err
}
