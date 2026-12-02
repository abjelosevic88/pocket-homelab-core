package store

import (
	"context"
	"time"
)

// LinkGrant is an admin's confirmation that one app may use a confirmed scope
// (move:export, move:import) for one person: for a run window, or standing.
type LinkGrant struct {
	ID        int64  `json:"id"`
	AppID     int64  `json:"app_id"`
	AppSlug   string `json:"app"`
	AppName   string `json:"app_name"`
	UserID    int64  `json:"user_id"`
	UserEmail string `json:"user_email"`
	UserName  string `json:"user_name"`
	Scope     string `json:"scope"`
	ExpiresAt string `json:"expires_at,omitempty"` // "" = standing
	GrantedBy string `json:"granted_by,omitempty"`
	CreatedAt string `json:"created_at"`
}

// CreateLinkGrant opens a grant; ttl 0 = standing.
func (s *Store) CreateLinkGrant(ctx context.Context, appID, userID int64, scope string, ttl time.Duration, by int64) (int64, error) {
	var exp any
	if ttl > 0 {
		exp = Stamp(time.Now().Add(ttl))
	}
	var grantedBy any
	if by > 0 {
		grantedBy = by
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO link_grants (app_id, user_id, scope, expires_at, granted_by) VALUES (?, ?, ?, ?, ?)`,
		appID, userID, scope, exp, grantedBy)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// HasLinkGrant reports whether a grant is open right now.
func (s *Store) HasLinkGrant(ctx context.Context, appID, userID int64, scope string) bool {
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(expires_at, '') FROM link_grants WHERE app_id = ? AND user_id = ? AND scope = ?`, appID, userID, scope)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var exp string
		if rows.Scan(&exp) == nil && grantOpen(exp) {
			return true
		}
	}
	return false
}

// grantOpen: standing (""), or a window that has not ended.
func grantOpen(exp string) bool {
	if exp == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339Nano, exp)
	return err == nil && t.After(time.Now())
}

// ListLinkGrants lists the grants still open (expired ones are removed).
func (s *Store) ListLinkGrants(ctx context.Context) ([]LinkGrant, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.app_id, a.slug, a.name, g.user_id, u.email, u.name, g.scope, COALESCE(g.expires_at, ''),
		COALESCE(b.email, ''), g.created_at
		FROM link_grants g JOIN apps a ON a.id = g.app_id JOIN users u ON u.id = g.user_id LEFT JOIN users b ON b.id = g.granted_by
		ORDER BY a.slug, u.email, g.scope, g.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, stale := []LinkGrant{}, []int64{}
	for rows.Next() {
		var g LinkGrant
		if err := rows.Scan(&g.ID, &g.AppID, &g.AppSlug, &g.AppName, &g.UserID, &g.UserEmail, &g.UserName, &g.Scope, &g.ExpiresAt, &g.GrantedBy, &g.CreatedAt); err != nil {
			return nil, err
		}
		if !grantOpen(g.ExpiresAt) {
			stale = append(stale, g.ID)
			continue
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for _, id := range stale { // after the read: one connection may be all there is
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM link_grants WHERE id = ?`, id)
	}
	return out, nil
}

// DeleteLinkGrant ends a grant.
func (s *Store) DeleteLinkGrant(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM link_grants WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
