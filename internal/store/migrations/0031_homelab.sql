-- Server-wide numbers for admins (docs/homelab.md): which version of each app
-- ran from when (deployments), and per day how much each app was used. Only
-- counts leave Core; usage_people exists to count different people per day.
CREATE TABLE app_versions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  app_slug   TEXT NOT NULL,
  version    TEXT NOT NULL,
  previous   TEXT NOT NULL DEFAULT '',
  seen_at    TEXT NOT NULL,
  source     TEXT NOT NULL DEFAULT 'register'   -- register | start (Core itself) | event (back-filled) | baseline (version at migration, start unknown)
);
CREATE INDEX app_versions_app ON app_versions(app_slug, seen_at);
CREATE INDEX app_versions_seen ON app_versions(seen_at);

CREATE TABLE usage_days (
  day    TEXT NOT NULL,                          -- YYYY-MM-DD, UTC
  app    TEXT NOT NULL,                          -- app slug
  metric TEXT NOT NULL,                          -- sessions | link_calls | events_published
  n      INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, app, metric)
) WITHOUT ROWID;

CREATE TABLE usage_people (
  day     TEXT NOT NULL,
  app     TEXT NOT NULL,
  user_id INTEGER NOT NULL,
  PRIMARY KEY (day, app, user_id)
) WITHOUT ROWID;

-- Back-fill from what Core still holds.
INSERT INTO usage_days (day, app, metric, n)
  SELECT substr(created_at, 1, 10), substr(client_id, 8), 'sessions', COUNT(*)
  FROM oidc_tokens WHERE kind = 'access' AND client_id LIKE 'pocket-%'
  GROUP BY 1, 2;
INSERT OR IGNORE INTO usage_people (day, app, user_id)
  SELECT DISTINCT substr(created_at, 1, 10), substr(client_id, 8), user_id
  FROM oidc_tokens WHERE kind = 'access' AND client_id LIKE 'pocket-%';
INSERT INTO usage_days (day, app, metric, n)
  SELECT substr(created_at, 1, 10), target_slug, 'link_calls', COUNT(*)
  FROM link_tokens GROUP BY 1, 2;
INSERT INTO usage_days (day, app, metric, n)
  SELECT substr(created_at, 1, 10), source, 'events_published', COUNT(*)
  FROM events WHERE source <> '' AND source NOT LIKE '%@%' AND source NOT LIKE '%:%' AND source <> 'core'
  GROUP BY 1, 2;

INSERT INTO app_versions (app_slug, version, seen_at, source)
  SELECT json_extract(payload, '$.slug'), json_extract(payload, '$.version'), created_at, 'event'
  FROM events
  WHERE topic IN ('core.app.registered', 'core.app.updated') AND json_extract(payload, '$.slug') IS NOT NULL AND COALESCE(json_extract(payload, '$.version'), '') <> '';
-- every app's version now, so the next change has something to compare with
-- (a baseline is not a deployment: when it started is unknown)
INSERT INTO app_versions (app_slug, version, seen_at, source)
  SELECT a.slug, a.version, COALESCE(a.last_seen_at, a.updated_at), 'baseline' FROM apps a
  WHERE a.version <> '' AND NOT EXISTS (SELECT 1 FROM app_versions v WHERE v.app_slug = a.slug AND v.version = a.version);
