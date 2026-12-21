-- Each app is shared with Just me (only its owner and the admin may open
-- it) or Family (everyone on the tailnet), as core.Sharing's values say.
-- Every app is Just me until its owner shares it (the family plan's D10),
-- so apps from before this migration become Just me too. Migration 2 is in
-- Go (migrate.go), so this is the third.

-- +goose Up
ALTER TABLE apps ADD COLUMN sharing TEXT NOT NULL DEFAULT 'just_me'
	CHECK (sharing IN ('just_me', 'family'));
