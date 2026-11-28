package store

import (
	"context"
	"database/sql"
	"strings"
)

// RefRow is one stored "this item points to that one" for a person.
type RefRow struct {
	FromURI   string
	ToURI     string
	FromApp   string
	FromTitle string
	FromURL   string
	UpdatedAt string
}

// SetRefs replaces what one item points to, for one person (empty to = none).
func (s *Store) SetRefs(ctx context.Context, userID int64, fromURI, fromApp, title, url string, to []string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM refs WHERE user_id = ? AND from_uri = ?`, userID, fromURI); err != nil {
		return err
	}
	now := Now()
	for _, t := range to {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO refs (user_id, from_uri, to_uri, from_app, from_title, from_url, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			userID, fromURI, t, fromApp, title, url, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DropRefs forgets an item: what it pointed to and what pointed to it.
func (s *Store) DropRefs(ctx context.Context, userID int64, uri string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM refs WHERE user_id = ? AND (from_uri = ? OR to_uri = ?)`, userID, uri, uri)
	return err
}

// Backlinks lists what points to an item for a person, newest first.
func (s *Store) Backlinks(ctx context.Context, userID int64, uri string, limit int) ([]RefRow, error) {
	return s.queryRefs(ctx, `SELECT from_uri, to_uri, from_app, from_title, from_url, updated_at FROM refs WHERE user_id = ? AND to_uri = ? ORDER BY updated_at DESC LIMIT ?`, userID, uri, limit)
}

// RefsFrom lists what an item points to, for a person.
func (s *Store) RefsFrom(ctx context.Context, userID int64, uri string, limit int) ([]RefRow, error) {
	return s.queryRefs(ctx, `SELECT from_uri, to_uri, from_app, from_title, from_url, updated_at FROM refs WHERE user_id = ? AND from_uri = ? ORDER BY to_uri LIMIT ?`, userID, uri, limit)
}

// RefTitle is the title an item last gave itself when it pointed somewhere
// (so a "links to" list can name items that link onward), "" when unknown.
func (s *Store) RefTitle(ctx context.Context, userID int64, uri string) string {
	var t string
	_ = s.DB.QueryRowContext(ctx, `SELECT from_title FROM refs WHERE user_id = ? AND from_uri = ? LIMIT 1`, userID, uri).Scan(&t)
	return t
}

func (s *Store) queryRefs(ctx context.Context, q string, args ...any) ([]RefRow, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RefRow
	for rows.Next() {
		var r RefRow
		if err := rows.Scan(&r.FromURI, &r.ToURI, &r.FromApp, &r.FromTitle, &r.FromURL, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Space is a stored group of people (the household is not stored).
type Space struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Kind      string        `json:"kind"`
	CreatedBy int64         `json:"created_by"`
	CreatedAt string        `json:"created_at"`
	UpdatedAt string        `json:"updated_at"`
	Members   []SpaceMember `json:"members"`
}

// SpaceMember is one person in a space.
type SpaceMember struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

// SpacesFor lists the spaces a person is in, oldest first, with their active members.
func (s *Store) SpacesFor(ctx context.Context, userID int64) ([]Space, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id, s.name, s.kind, COALESCE(s.created_by, 0), s.created_at, s.updated_at FROM spaces s
		JOIN space_members m ON m.space_id = s.id WHERE m.user_id = ? ORDER BY s.id`, userID)
	if err != nil {
		return nil, err
	}
	var out []Space
	for rows.Next() {
		var sp Space
		if err := rows.Scan(&sp.ID, &sp.Name, &sp.Kind, &sp.CreatedBy, &sp.CreatedAt, &sp.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sp)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Members, err = s.spaceMembers(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetSpace reads one space with its members.
func (s *Store) GetSpace(ctx context.Context, id int64) (*Space, error) {
	var sp Space
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, kind, COALESCE(created_by, 0), created_at, updated_at FROM spaces WHERE id = ?`, id).
		Scan(&sp.ID, &sp.Name, &sp.Kind, &sp.CreatedBy, &sp.CreatedAt, &sp.UpdatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	if sp.Members, err = s.spaceMembers(ctx, id); err != nil {
		return nil, err
	}
	return &sp, nil
}

func (s *Store) spaceMembers(ctx context.Context, id int64) ([]SpaceMember, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.email, u.name FROM space_members m JOIN users u ON u.id = m.user_id
		WHERE m.space_id = ? AND u.disabled = 0 ORDER BY m.added_at, u.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SpaceMember{}
	for rows.Next() {
		var m SpaceMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveSpace creates (ID 0) or updates a space and sets its members exactly.
func (s *Store) SaveSpace(ctx context.Context, sp *Space, members []int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	if sp.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO spaces (name, kind, created_by, created_at, updated_at) VALUES (?, ?, NULLIF(?, 0), ?, ?)`, sp.Name, sp.Kind, sp.CreatedBy, now, now)
		if err != nil {
			return err
		}
		sp.ID, _ = res.LastInsertId()
	} else if _, err := tx.ExecContext(ctx, `UPDATE spaces SET name = ?, kind = ?, updated_at = ? WHERE id = ?`, sp.Name, sp.Kind, now, sp.ID); err != nil {
		return err
	}
	keep := make([]string, 0, len(members))
	args := []any{sp.ID}
	for _, id := range members {
		keep = append(keep, "?")
		args = append(args, id)
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO space_members (space_id, user_id, added_at) VALUES (?, ?, ?)`, sp.ID, id, now); err != nil {
			return err
		}
	}
	del := `DELETE FROM space_members WHERE space_id = ?`
	if len(keep) > 0 {
		del += ` AND user_id NOT IN (` + strings.Join(keep, ",") + `)`
	}
	if _, err := tx.ExecContext(ctx, del, args...); err != nil {
		return err
	}
	return tx.Commit()
}

// LeaveSpace takes a person out of a space; the space goes when nobody is left.
func (s *Store) LeaveSpace(ctx context.Context, spaceID, userID int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM space_members WHERE space_id = ? AND user_id = ?`, spaceID, userID); err != nil {
		return err
	}
	var left int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM space_members WHERE space_id = ?`, spaceID).Scan(&left); err != nil {
		return err
	}
	if left == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM spaces WHERE id = ?`, spaceID); err != nil {
			return err
		}
	} else if _, err := tx.ExecContext(ctx, `UPDATE spaces SET updated_at = ? WHERE id = ?`, Now(), spaceID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteSpace removes a space for everyone in it.
func (s *Store) DeleteSpace(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM spaces WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
