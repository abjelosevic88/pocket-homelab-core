package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
)

// User is an account on the box.
type User struct {
	ID           int64  `json:"id"`
	Subject      string `json:"subject"`
	AuthRevision int64  `json:"auth_revision"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Disabled     bool   `json:"disabled"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// IsAdmin reports whether the user may manage the box.
func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }

const userCols = `subject, auth_revision, id, email, name, password_hash, role, disabled, created_at, updated_at`

func scanUser(sc interface{ Scan(...any) error }) (*User, error) {
	var u User
	var dis int
	if err := sc.Scan(&u.Subject, &u.AuthRevision, &u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &dis, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	u.Disabled = dis == 1
	return &u, nil
}

// CountUsers returns the number of accounts.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&n)
	return n, err
}

// ListUsers returns every account.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// GetUser loads by id.
func (s *Store) GetUser(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// GetUserByEmail loads by email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = ?`, email))
}

// CreateUser inserts an account.
func (s *Store) CreateUser(ctx context.Context, u *User) error {
	if u.Role == "" {
		u.Role = "member"
	}
	u.Subject = crypto.Token("person_", 24)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO users (email, name, password_hash, role, subject) VALUES (?, ?, ?, ?, ?)`, u.Email, u.Name, u.PasswordHash, u.Role, u.Subject)
	if err != nil {
		return conflict(err)
	}
	u.ID, _ = res.LastInsertId()
	nu, err := s.GetUser(ctx, u.ID)
	if err == nil {
		*u = *nu
	}
	return nil
}

// UpdateUser saves name, password, role and disabled.
func (s *Store) UpdateUser(ctx context.Context, u *User) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET auth_revision = auth_revision + CASE WHEN disabled <> ? OR password_hash <> ? OR role <> ? THEN 1 ELSE 0 END, email = ?, name = ?, password_hash = ?, role = ?, disabled = ?, updated_at = ? WHERE id = ?`,
		boolInt(u.Disabled), u.PasswordHash, u.Role, u.Email, u.Name, u.PasswordHash, u.Role, boolInt(u.Disabled), Now(), u.ID)
	return conflict(err)
}

// DeleteUser removes an account and everything it owns.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	return err
}

// ---- sessions ----

// CreateSession opens a browser session.
func (s *Store) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	return s.CreateSessionLimited(ctx, userID, ttl, false)
}

// CreateSessionLimited opens a session that, when limited, never carries the
// user's admin rights.
func (s *Store) CreateSessionLimited(ctx context.Context, userID int64, ttl time.Duration, limited bool) (string, error) {
	return s.CreateDeviceSession(ctx, userID, 0, ttl, limited)
}

// CreateDeviceSession opens a session on behalf of a paired device (deviceID
// > 0): it lives only as long as the device and follows its rights.
func (s *Store) CreateDeviceSession(ctx context.Context, userID, deviceID int64, ttl time.Duration, limited bool) (string, error) {
	id := crypto.Token("", 32)
	var dev any
	if deviceID > 0 {
		dev = deviceID
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions (id, user_id, expires_at, limited, device_id) VALUES (?, ?, ?, ?, ?)`, id, userID, Stamp(time.Now().Add(ttl)), limited, dev)
	return id, err
}

// DeleteDeviceSessions ends every web session a device opened.
func (s *Store) DeleteDeviceSessions(ctx context.Context, deviceID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE device_id = ?`, deviceID)
	return err
}

// GetSessionUser resolves a session cookie to its user.
func (s *Store) GetSessionUser(ctx context.Context, id string) (*User, error) {
	u, _, err := s.GetSession(ctx, id)
	return u, err
}

// GetSession resolves a session cookie to its user and whether it is limited.
func (s *Store) GetSession(ctx context.Context, id string) (*User, bool, error) {
	var userID int64
	var exp string
	var limited bool
	var dev sql.NullInt64
	var devManage sql.NullBool
	if err := s.DB.QueryRowContext(ctx, `SELECT s.user_id, s.expires_at, s.limited, s.device_id, d.can_manage
		FROM sessions s LEFT JOIN devices d ON d.id = s.device_id WHERE s.id = ?`, id).Scan(&userID, &exp, &limited, &dev, &devManage); err != nil {
		return nil, false, notFound(err)
	}
	if dev.Valid {
		// A device's session: gone with the device, and never more than it may do.
		if !devManage.Valid {
			_ = s.DeleteSession(ctx, id)
			return nil, false, ErrNotFound
		}
		limited = limited || !devManage.Bool
	}
	if t, err := time.Parse(time.RFC3339Nano, exp); err != nil || t.Before(time.Now()) {
		_ = s.DeleteSession(ctx, id)
		return nil, false, ErrNotFound
	}
	u, err := s.GetUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if u.Disabled {
		return nil, false, ErrNotFound
	}
	return u, limited, nil
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// PurgeExpired drops expired sessions, codes, tokens and pairings.
func (s *Store) PurgeExpired(ctx context.Context) error {
	now := Now()
	for _, q := range []string{
		`DELETE FROM sessions WHERE expires_at < ?`,
		`DELETE FROM mcp_oauth_secrets WHERE expires_at < ?`,
		`DELETE FROM mcp_oauth_grants WHERE expires_at < ?`,
		`DELETE FROM mcp_terminal_pairings WHERE expires_at < ?`,
		`DELETE FROM oidc_codes WHERE expires_at < ?`,
		`DELETE FROM oidc_tokens WHERE expires_at < ?`,
		`DELETE FROM link_tokens WHERE expires_at < ?`,
		`DELETE FROM pairings WHERE claimed_at IS NULL AND expires_at < ?`,
		`DELETE FROM remote_codes WHERE expires_at < ?`,
		`DELETE FROM remote_tokens WHERE expires_at < ?`,
	} {
		if _, err := s.DB.ExecContext(ctx, q, now); err != nil {
			return err
		}
	}
	if err := s.purgeMCPTokenClients(ctx); err != nil {
		return err
	}
	// Keep request-ID tombstones so an old retry can never repeat a write;
	// discard personal response bodies after seven days.
	_, err := s.DB.ExecContext(ctx, `UPDATE mcp_app_operations SET result='' WHERE result<>'' AND created_at<?`, Stamp(time.Now().Add(-7*24*time.Hour)))
	return err
}

// ---- personal API tokens ----

// APIToken is a personal access token (secret shown once).
type APIToken struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at,omitempty"` // empty = never
	// CanManage lets the token use its owner's admin rights.
	CanManage bool `json:"can_manage"`
}

// CreateAPIToken mints a pcu_ token that never expires and carries the
// owner's full rights (the console and tests); people get CreateAPITokenWith.
func (s *Store) CreateAPIToken(ctx context.Context, userID int64, name string) (*APIToken, string, error) {
	return s.CreateAPITokenWith(ctx, userID, name, true, 0)
}

// CreateAPITokenWith mints a pcu_ token; ttl 0 = never expires.
func (s *Store) CreateAPITokenWith(ctx context.Context, userID int64, name string, canManage bool, ttl time.Duration) (*APIToken, string, error) {
	plain := crypto.Token("pcu_", 32)
	var exp any
	t := &APIToken{UserID: userID, Name: name, Prefix: crypto.Prefix(plain, 10), CreatedAt: Now(), CanManage: canManage}
	if ttl > 0 {
		t.ExpiresAt = Stamp(time.Now().Add(ttl))
		exp = t.ExpiresAt
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO api_tokens (user_id, name, token_hash, prefix, expires_at, can_manage) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, name, crypto.Hash(plain), t.Prefix, exp, canManage)
	if err != nil {
		return nil, "", err
	}
	t.ID, _ = res.LastInsertId()
	return t, plain, nil
}

// ListAPITokens lists a user's tokens.
func (s *Store) ListAPITokens(ctx context.Context, userID int64) ([]APIToken, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, name, prefix, last_used_at, created_at, expires_at, can_manage FROM api_tokens WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		var t APIToken
		var lu, exp sql.NullString
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &lu, &t.CreatedAt, &exp, &t.CanManage); err != nil {
			return nil, err
		}
		t.LastUsedAt = nullStr(lu)
		t.ExpiresAt = nullStr(exp)
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteAPIToken revokes a token owned by the user.
func (s *Store) DeleteAPIToken(ctx context.Context, userID, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = ? AND user_id = ?`, id, userID)
	return err
}

// GetUserByAPIToken resolves a pcu_ token.
func (s *Store) GetUserByAPIToken(ctx context.Context, token string) (*User, error) {
	u, _, err := s.ResolveAPIToken(ctx, token)
	return u, err
}

// ResolveAPIToken resolves a pcu_ token to its user and whether it may manage
// the box; an expired token is unknown.
func (s *Store) ResolveAPIToken(ctx context.Context, token string) (*User, bool, error) {
	var id, userID int64
	var exp sql.NullString
	var canManage bool
	if err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, expires_at, can_manage FROM api_tokens WHERE token_hash = ?`, crypto.Hash(token)).Scan(&id, &userID, &exp, &canManage); err != nil {
		return nil, false, notFound(err)
	}
	if exp.Valid && exp.String != "" {
		if t, err := time.Parse(time.RFC3339Nano, exp.String); err != nil || t.Before(time.Now()) {
			return nil, false, ErrNotFound
		}
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, Now(), id)
	u, err := s.GetUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if u.Disabled {
		return nil, false, ErrNotFound
	}
	return u, canManage, nil
}

func (s *Store) GetUserBySubject(ctx context.Context, subject string) (*User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE subject = ?`, subject))
}

// AskHidden reports whether the person chose to hide the Ask AI button in apps.
func (s *Store) AskHidden(ctx context.Context, userID int64) (bool, error) {
	var hidden int
	err := s.DB.QueryRowContext(ctx, `SELECT ask_hidden FROM user_prefs WHERE user_id = ?`, userID).Scan(&hidden)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return hidden == 1, err
}

// SetAskHidden shows (false) or hides (true) the Ask AI button in every app for the person.
func (s *Store) SetAskHidden(ctx context.Context, userID int64, hidden bool) error {
	v := 0
	if hidden {
		v = 1
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_prefs (user_id, ask_hidden, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET ask_hidden = excluded.ask_hidden, updated_at = excluded.updated_at`, userID, v, Now())
	return err
}
