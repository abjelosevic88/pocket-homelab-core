package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
)

// OIDCClient is a relying party.
type OIDCClient struct {
	ID           int64    `json:"id"`
	ClientID     string   `json:"client_id"`
	HasSecret    bool     `json:"has_secret"`
	SecretHash   string   `json:"-"`
	Name         string   `json:"name"`
	RedirectURIs []string `json:"redirect_uris"`
	AppID        int64    `json:"app_id,omitempty"`
	ServiceID    int64    `json:"service_id,omitempty"` // set when a connector made it; the service's audience applies
	CreatedAt    string   `json:"created_at"`
}

// Public reports whether this is a PKCE-only client without a secret.
func (c *OIDCClient) Public() bool { return c.SecretHash == "" }

// AllowsRedirect checks a redirect_uri exactly.
func (c *OIDCClient) AllowsRedirect(uri string) bool {
	for _, u := range c.RedirectURIs {
		if u == uri {
			return true
		}
	}
	return false
}

const oidcClientCols = `id, client_id, secret_hash, name, redirect_uris, app_id, created_at, service_id`

func scanOIDCClient(sc interface{ Scan(...any) error }) (*OIDCClient, error) {
	var c OIDCClient
	var uris string
	var appID, svcID sql.NullInt64
	if err := sc.Scan(&c.ID, &c.ClientID, &c.SecretHash, &c.Name, &uris, &appID, &c.CreatedAt, &svcID); err != nil {
		return nil, notFound(err)
	}
	c.HasSecret = c.SecretHash != ""
	if appID.Valid {
		c.AppID = appID.Int64
	}
	if svcID.Valid {
		c.ServiceID = svcID.Int64
	}
	for _, u := range strings.Split(uris, "\n") {
		if u = strings.TrimSpace(u); u != "" {
			c.RedirectURIs = append(c.RedirectURIs, u)
		}
	}
	if c.RedirectURIs == nil {
		c.RedirectURIs = []string{}
	}
	return &c, nil
}

// ListOIDCClients lists relying parties.
func (s *Store) ListOIDCClients(ctx context.Context) ([]OIDCClient, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+oidcClientCols+` FROM oidc_clients ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OIDCClient{}
	for rows.Next() {
		c, err := scanOIDCClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// GetOIDCClient loads by client_id.
func (s *Store) GetOIDCClient(ctx context.Context, clientID string) (*OIDCClient, error) {
	return scanOIDCClient(s.DB.QueryRowContext(ctx, `SELECT `+oidcClientCols+` FROM oidc_clients WHERE client_id = ?`, clientID))
}

// GetOIDCClientByID loads by row id.
func (s *Store) GetOIDCClientByID(ctx context.Context, id int64) (*OIDCClient, error) {
	return scanOIDCClient(s.DB.QueryRowContext(ctx, `SELECT `+oidcClientCols+` FROM oidc_clients WHERE id = ?`, id))
}

// SaveOIDCClient inserts or updates; when secret is non-empty it is (re)set.
// The plain secret is returned for display once.
func (s *Store) SaveOIDCClient(ctx context.Context, c *OIDCClient, newSecret bool) (string, error) {
	uris := strings.Join(c.RedirectURIs, "\n")
	var appID any
	if c.AppID > 0 {
		appID = c.AppID
	}
	var svcID any
	if c.ServiceID > 0 {
		svcID = c.ServiceID
	}
	plain := ""
	if newSecret {
		plain = crypto.Token("pcs_", 32)
		c.SecretHash = crypto.Hash(plain)
	}
	if c.ID == 0 {
		if c.ClientID == "" {
			c.ClientID = crypto.Token("", 12)
		}
		res, err := s.DB.ExecContext(ctx, `INSERT INTO oidc_clients (client_id, secret_hash, name, redirect_uris, app_id, service_id) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(client_id) DO UPDATE SET name = excluded.name, redirect_uris = excluded.redirect_uris, app_id = COALESCE(excluded.app_id, oidc_clients.app_id), service_id = COALESCE(excluded.service_id, oidc_clients.service_id), secret_hash = CASE WHEN excluded.secret_hash = '' THEN oidc_clients.secret_hash ELSE excluded.secret_hash END`,
			c.ClientID, c.SecretHash, c.Name, uris, appID, svcID)
		if err != nil {
			return "", conflict(err)
		}
		if id, _ := res.LastInsertId(); id > 0 {
			c.ID = id
		}
	} else {
		_, err := s.DB.ExecContext(ctx, `UPDATE oidc_clients SET name = ?, redirect_uris = ?, app_id = ?, service_id = ?, secret_hash = CASE WHEN ? = '' THEN secret_hash ELSE ? END WHERE id = ?`,
			c.Name, uris, appID, svcID, c.SecretHash, c.SecretHash, c.ID)
		if err != nil {
			return "", conflict(err)
		}
	}
	if n, err := s.GetOIDCClient(ctx, c.ClientID); err == nil {
		*c = *n
	}
	return plain, nil
}

// DeleteOIDCClient removes a relying party.
func (s *Store) DeleteOIDCClient(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM oidc_clients WHERE id = ?`, id)
	return err
}

// OIDCCode is a pending authorization code.
type OIDCCode struct {
	Code          string
	ClientID      string
	UserID        int64
	RedirectURI   string
	Scope         string
	Nonce         string
	CodeChallenge string
	ExpiresAt     string
	// AuthRevision is the person's auth_revision when the code was issued; the
	// token endpoint refuses a code from before a revision bump.
	AuthRevision int64
}

// CreateOIDCCode stores a code valid for ttl.
func (s *Store) CreateOIDCCode(ctx context.Context, c *OIDCCode, ttl time.Duration) error {
	c.Code = crypto.Token("", 32)
	c.ExpiresAt = Stamp(time.Now().Add(ttl))
	_, err := s.DB.ExecContext(ctx, `INSERT INTO oidc_codes (code, client_id, user_id, redirect_uri, scope, nonce, code_challenge, expires_at, auth_revision) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Code, c.ClientID, c.UserID, c.RedirectURI, c.Scope, c.Nonce, c.CodeChallenge, c.ExpiresAt, c.AuthRevision)
	return err
}

// ConsumeOIDCCode fetches and deletes a code in one statement, so a code is
// good for exactly one token exchange even when two arrive at once.
func (s *Store) ConsumeOIDCCode(ctx context.Context, code string) (*OIDCCode, error) {
	var c OIDCCode
	if err := s.DB.QueryRowContext(ctx, `DELETE FROM oidc_codes WHERE code = ? RETURNING code, client_id, user_id, redirect_uri, scope, nonce, code_challenge, expires_at, auth_revision`, code).Scan(&c.Code, &c.ClientID, &c.UserID, &c.RedirectURI, &c.Scope, &c.Nonce, &c.CodeChallenge, &c.ExpiresAt, &c.AuthRevision); err != nil {
		return nil, notFound(err)
	}
	if t, err := time.Parse(time.RFC3339Nano, c.ExpiresAt); err != nil || t.Before(time.Now()) {
		return nil, ErrNotFound
	}
	return &c, nil
}

// OIDCToken is an issued access or refresh token.
type OIDCToken struct {
	Kind      string
	ClientID  string
	UserID    int64
	Scope     string
	ExpiresAt string
	// AuthRevision is the person's auth_revision when the token was issued: a
	// bump (sign out everywhere, new password, role change) ends the token.
	AuthRevision int64
}

// CreateOIDCToken stores a token hash and returns the plain token.
func (s *Store) CreateOIDCToken(ctx context.Context, t *OIDCToken, ttl time.Duration) (string, error) {
	prefix := "pco_"
	if t.Kind == "refresh" {
		prefix = "pcr_"
	}
	plain := crypto.Token(prefix, 32)
	t.ExpiresAt = Stamp(time.Now().Add(ttl))
	_, err := s.DB.ExecContext(ctx, `INSERT INTO oidc_tokens (token_hash, kind, client_id, user_id, scope, expires_at, auth_revision) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		crypto.Hash(plain), t.Kind, t.ClientID, t.UserID, t.Scope, t.ExpiresAt, t.AuthRevision)
	if err == nil && t.Kind == "access" && strings.HasPrefix(t.ClientID, "pocket-") {
		bumpUsage(ctx, s.DB, strings.TrimPrefix(t.ClientID, "pocket-"), "sessions", t.UserID)
	}
	return plain, err
}

// GetOIDCToken resolves a token, nil when expired, unknown or issued before
// the person's current auth_revision.
func (s *Store) GetOIDCToken(ctx context.Context, plain string) (*OIDCToken, error) {
	var t OIDCToken
	if err := s.DB.QueryRowContext(ctx, `SELECT t.kind, t.client_id, t.user_id, t.scope, t.expires_at, t.auth_revision FROM oidc_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ? AND u.auth_revision = t.auth_revision`, crypto.Hash(plain)).Scan(&t.Kind, &t.ClientID, &t.UserID, &t.Scope, &t.ExpiresAt, &t.AuthRevision); err != nil {
		return nil, notFound(err)
	}
	if ts, err := time.Parse(time.RFC3339Nano, t.ExpiresAt); err != nil || ts.Before(time.Now()) {
		return nil, ErrNotFound
	}
	return &t, nil
}

// ConsumeOIDCRefresh takes a client's refresh token out in one statement
// (rotation): a token replayed at the same moment finds nothing.
func (s *Store) ConsumeOIDCRefresh(ctx context.Context, plain, clientID string) (*OIDCToken, error) {
	var t OIDCToken
	if err := s.DB.QueryRowContext(ctx, `DELETE FROM oidc_tokens WHERE token_hash = ? AND kind = 'refresh' AND client_id = ? RETURNING kind, client_id, user_id, scope, expires_at, auth_revision`,
		crypto.Hash(plain), clientID).Scan(&t.Kind, &t.ClientID, &t.UserID, &t.Scope, &t.ExpiresAt, &t.AuthRevision); err != nil {
		return nil, notFound(err)
	}
	if ts, err := time.Parse(time.RFC3339Nano, t.ExpiresAt); err != nil || ts.Before(time.Now()) {
		return nil, ErrNotFound
	}
	return &t, nil
}

// SignOutEverywhere ends every sign-in a person has: it bumps auth_revision
// (apps' own sessions, AI connections and any sign-in token issued before end
// with it) and deletes Core's browser sessions and the person's sign-in
// tokens and pending codes. Paired devices and personal tokens are separate
// credentials and stay. Returns the new revision.
func (s *Store) SignOutEverywhere(ctx context.Context, userID int64) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var rev int64
	if err := tx.QueryRowContext(ctx, `UPDATE users SET auth_revision = auth_revision + 1, updated_at = ? WHERE id = ? RETURNING auth_revision`, Now(), userID).Scan(&rev); err != nil {
		return 0, notFound(err)
	}
	for _, q := range []string{
		`DELETE FROM sessions WHERE user_id = ?`,
		`DELETE FROM oidc_tokens WHERE user_id = ?`,
		`DELETE FROM oidc_codes WHERE user_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return 0, err
		}
	}
	return rev, tx.Commit()
}

// DeleteOIDCToken revokes a token (refresh rotation).
func (s *Store) DeleteOIDCToken(ctx context.Context, plain string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM oidc_tokens WHERE token_hash = ?`, crypto.Hash(plain))
	return err
}
