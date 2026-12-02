-- Enrollment keys (docs/spec.md §2): a key that lets exactly one app
-- slug join the box, once. The installer mints one per install and an admin can
-- mint one by hand; one minted for a slug that is already enrolled is the admin's
-- approval to replace that app (a lost token). The shared registration key can
-- only create apps that do not exist yet.
CREATE TABLE enrollment_keys (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  slug        TEXT NOT NULL,
  key_hash    TEXT NOT NULL UNIQUE,
  key_prefix  TEXT NOT NULL,
  replace_ok  INTEGER NOT NULL DEFAULT 0,      -- may take over an app already enrolled under slug
  purpose     TEXT NOT NULL DEFAULT 'manual',  -- install | manual | reenroll
  created_by  INTEGER,                         -- users.id, NULL from the console
  created_at  TEXT NOT NULL,
  expires_at  TEXT NOT NULL,
  used_at     TEXT,                            -- first registration with it
  app_id      INTEGER                          -- the app that registration enrolled
);
CREATE INDEX enrollment_keys_slug ON enrollment_keys(slug, created_at);

-- When the app's current pca_ token was handed out by a key registration, and when that
-- token first authenticated. A key may re-enroll an app only while its token is fresh and
-- unused (the app never got the first answer); after that it takes an admin's new key.
ALTER TABLE apps ADD COLUMN token_issued_at TEXT;
ALTER TABLE apps ADD COLUMN token_used_at TEXT;
UPDATE apps SET token_used_at = COALESCE(last_seen_at, updated_at, created_at);
