-- Confirmed scopes (docs/links.md): move:export and move:import reach every
-- app at once, so Core issues them only while an admin's grant is open for
-- that acting app and person. expires_at NULL = standing (Pocket Insights'
-- nightly read); otherwise one run window.
CREATE TABLE IF NOT EXISTS link_grants (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	app_id     INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,  -- the app that acts
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, -- the person it acts for
	scope      TEXT NOT NULL,
	expires_at TEXT,
	granted_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS link_grants_lookup ON link_grants (app_id, user_id, scope);
