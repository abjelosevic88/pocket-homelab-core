-- Per-person choices that follow someone into every Pocket app. ask_hidden:
-- the Ask AI button and the ⌖ target beside it are left out of every app's
-- header (Settings → Profile). Shown by default.
CREATE TABLE IF NOT EXISTS user_prefs (
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	ask_hidden INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL
);
