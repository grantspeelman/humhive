-- The apps table holds each app's current version. versions holds the
-- versions updates replaced, for a later restore (D30); removing an app
-- removes them too (D32), which the trigger does, so no removal can leave
-- them behind. IF NOT EXISTS lets a database from before goose, which has
-- all this already, pass unchanged.

-- +goose Up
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
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS apps_remove_versions AFTER DELETE ON apps BEGIN
	DELETE FROM versions WHERE app_id = OLD.id;
END;
-- +goose StatementEnd
