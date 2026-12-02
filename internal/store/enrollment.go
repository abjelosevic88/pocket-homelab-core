package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
)

// EnrollmentKey lets one app slug register once (docs/spec.md §2).
type EnrollmentKey struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	Prefix    string `json:"prefix"`
	ReplaceOK bool   `json:"replace"`
	Purpose   string `json:"purpose"`
	CreatedBy int64  `json:"created_by,omitempty"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	UsedAt    string `json:"used_at,omitempty"`
	AppID     int64  `json:"app_id,omitempty"`
}

// Expired reports whether the key's time is up.
func (k *EnrollmentKey) Expired(now time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, k.ExpiresAt)
	return err != nil || !now.Before(t)
}

const enrollCols = `id, slug, key_prefix, replace_ok, purpose, created_by, created_at, expires_at, used_at, app_id`

func scanEnrollmentKey(sc interface{ Scan(...any) error }) (*EnrollmentKey, error) {
	var k EnrollmentKey
	var by, app sql.NullInt64
	var used sql.NullString
	if err := sc.Scan(&k.ID, &k.Slug, &k.Prefix, &k.ReplaceOK, &k.Purpose, &by, &k.CreatedAt, &k.ExpiresAt, &used, &app); err != nil {
		return nil, notFound(err)
	}
	k.CreatedBy, k.AppID, k.UsedAt = by.Int64, app.Int64, nullStr(used)
	return &k, nil
}

// CreateEnrollmentKey mints a pcenr_ key for slug and returns it in plain (shown once).
func (s *Store) CreateEnrollmentKey(ctx context.Context, slug, purpose string, replaceOK bool, createdBy int64, ttl time.Duration) (string, *EnrollmentKey, error) {
	plain := crypto.Token("pcenr_", 24)
	now := time.Now().UTC()
	var by any
	if createdBy > 0 {
		by = createdBy
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO enrollment_keys (slug, key_hash, key_prefix, replace_ok, purpose, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, slug, crypto.Hash(plain), crypto.Prefix(plain, 12), replaceOK, purpose, by,
		now.Format(time.RFC3339Nano), now.Add(ttl).Format(time.RFC3339Nano))
	if err != nil {
		return "", nil, err
	}
	id, _ := res.LastInsertId()
	k, err := s.getEnrollmentKey(ctx, `id = ?`, id)
	return plain, k, err
}

func (s *Store) getEnrollmentKey(ctx context.Context, where string, arg any) (*EnrollmentKey, error) {
	return scanEnrollmentKey(s.DB.QueryRowContext(ctx, `SELECT `+enrollCols+` FROM enrollment_keys WHERE `+where, arg))
}

// GetEnrollmentKey resolves a plain pcenr_ key.
func (s *Store) GetEnrollmentKey(ctx context.Context, plain string) (*EnrollmentKey, error) {
	return s.getEnrollmentKey(ctx, `key_hash = ?`, crypto.Hash(plain))
}

// ClaimEnrollmentKey marks an unused key used. False when another registration got there first.
func (s *Store) ClaimEnrollmentKey(ctx context.Context, id int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE enrollment_keys SET used_at = ? WHERE id = ? AND used_at IS NULL`, Now(), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SetEnrollmentKeyApp records which app a key enrolled.
func (s *Store) SetEnrollmentKeyApp(ctx context.Context, id, appID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE enrollment_keys SET app_id = ? WHERE id = ?`, appID, id)
	return err
}

// ListEnrollmentKeys returns the keys still waiting to be used, newest first.
func (s *Store) ListEnrollmentKeys(ctx context.Context) ([]EnrollmentKey, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+enrollCols+` FROM enrollment_keys WHERE used_at IS NULL AND expires_at > ? ORDER BY created_at DESC`, Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EnrollmentKey{}
	for rows.Next() {
		k, err := scanEnrollmentKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}

// DeleteEnrollmentKey withdraws a key.
func (s *Store) DeleteEnrollmentKey(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM enrollment_keys WHERE id = ?`, id)
	return err
}

// PruneEnrollmentKeys drops keys that expired more than a week ago.
func (s *Store) PruneEnrollmentKeys(ctx context.Context) {
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM enrollment_keys WHERE expires_at < ?`, time.Now().UTC().Add(-7*24*time.Hour).Format(time.RFC3339Nano))
}

// AppTokenUnclaimed reports whether the app's current token came from a key registration
// within window and has never authenticated: the app may never have received it.
func (s *Store) AppTokenUnclaimed(ctx context.Context, appID int64, window time.Duration) bool {
	var issued, used sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT token_issued_at, token_used_at FROM apps WHERE id = ?`, appID).Scan(&issued, &used); err != nil {
		return false
	}
	if used.Valid || !issued.Valid {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, issued.String)
	return err == nil && time.Since(t) < window
}
