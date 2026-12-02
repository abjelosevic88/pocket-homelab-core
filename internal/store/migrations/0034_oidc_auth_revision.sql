-- Sign-in tokens and codes remember the person's auth_revision when they were
-- issued. A revision bump (sign out everywhere, a new password, a role change,
-- disabling the account) ends every one of them at once, as it already ends AI
-- connections and the apps' own sessions.
ALTER TABLE oidc_tokens ADD COLUMN auth_revision INTEGER NOT NULL DEFAULT 0;
UPDATE oidc_tokens SET auth_revision = COALESCE((SELECT u.auth_revision FROM users u WHERE u.id = oidc_tokens.user_id), 0);
ALTER TABLE oidc_codes ADD COLUMN auth_revision INTEGER NOT NULL DEFAULT 0;
UPDATE oidc_codes SET auth_revision = COALESCE((SELECT u.auth_revision FROM users u WHERE u.id = oidc_codes.user_id), 0);
CREATE INDEX IF NOT EXISTS oidc_tokens_user ON oidc_tokens(user_id);
