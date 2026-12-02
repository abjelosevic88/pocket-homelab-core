-- Use back-fill, second pass: access tokens are deleted once expired, but
-- every sign-in and refresh also issues a refresh token (oidc.go), which Core
-- keeps far longer. Days 0031 found nothing for are filled from those.
INSERT INTO usage_days (day, app, metric, n)
  SELECT substr(t.created_at, 1, 10), substr(t.client_id, 8), 'sessions', COUNT(*)
  FROM oidc_tokens t
  WHERE t.kind = 'refresh' AND t.client_id LIKE 'pocket-%'
    AND NOT EXISTS (SELECT 1 FROM usage_days u WHERE u.day = substr(t.created_at, 1, 10) AND u.app = substr(t.client_id, 8) AND u.metric = 'sessions')
  GROUP BY 1, 2;
INSERT OR IGNORE INTO usage_people (day, app, user_id)
  SELECT DISTINCT substr(created_at, 1, 10), substr(client_id, 8), user_id
  FROM oidc_tokens WHERE kind = 'refresh' AND client_id LIKE 'pocket-%';
