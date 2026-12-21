-- Each app is served on a port of its own (ADRs 0025 and 0028), given when
-- it's added and never given again, even once the app is removed: a reused
-- port would hand the old app's saved data to a new one. app_ports keeps,
-- in its one row, the highest port ever given (0 before any), the
-- high-water mark Store.Add gives the next port from. The range itself is
-- core.AppPorts; the apps from before this migration get ports from its
-- start, 8400, in the order they were added, oldest first.

-- +goose Up
ALTER TABLE apps ADD COLUMN port INTEGER NOT NULL DEFAULT 0;
UPDATE apps SET port = numbered.port
	FROM (SELECT id, 8399 + row_number() OVER (ORDER BY created_at, rowid) AS port FROM apps) AS numbered
	WHERE apps.id = numbered.id;
CREATE UNIQUE INDEX apps_port ON apps (port);
CREATE TABLE app_ports (
	id         INTEGER PRIMARY KEY CHECK (id = 1),
	last_given INTEGER NOT NULL
);
INSERT INTO app_ports (id, last_given) SELECT 1, coalesce(max(port), 0) FROM apps;
