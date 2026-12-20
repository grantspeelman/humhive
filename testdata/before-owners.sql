-- The schema of a humhive database from before apps had owners (before the
-- family plan's S1): apps and their kept versions, at user_version 0. Tests
-- open a database made with it to check the store upgrades it.
CREATE TABLE apps (
	id         TEXT PRIMARY KEY,
	slug       TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	html       BLOB NOT NULL,
	created_at INTEGER NOT NULL -- Unix nanoseconds
);
CREATE TABLE versions (
	app_id      TEXT NOT NULL,
	name        TEXT NOT NULL,
	html        BLOB NOT NULL,
	replaced_at INTEGER NOT NULL -- Unix nanoseconds
);
CREATE INDEX versions_app_id ON versions (app_id);
CREATE TRIGGER apps_remove_versions AFTER DELETE ON apps BEGIN
	DELETE FROM versions WHERE app_id = OLD.id;
END;
