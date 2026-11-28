-- Cross-app links (docs/refs.md): "this item points to that one", per person.
-- An app replaces the set of one item's outgoing links on every save; the
-- index on to_uri answers "Linked from".
CREATE TABLE refs (
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  from_uri   TEXT NOT NULL,
  to_uri     TEXT NOT NULL,
  from_app   TEXT NOT NULL,
  from_title TEXT NOT NULL DEFAULT '',
  from_url   TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (user_id, from_uri, to_uri)
);
CREATE INDEX refs_to ON refs(user_id, to_uri);

-- Spaces (docs/spaces.md): groups of people items can be shared with. The
-- household (every active account) is not stored; it is always there.
CREATE TABLE spaces (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  kind       TEXT NOT NULL DEFAULT 'custom', -- partner | custom
  created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE TABLE space_members (
  space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  added_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (space_id, user_id)
);
CREATE INDEX space_members_user ON space_members(user_id);
