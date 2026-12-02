package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Server-wide numbers for admins (docs/homelab.md): app versions over time
// (deployments) and per-day use of each app. Only counts leave Core.

// AppVersion is one version an app was seen running from a moment on.
type AppVersion struct {
	App      string `json:"app"`
	Version  string `json:"version"`
	Previous string `json:"previous"`
	SeenAt   string `json:"seen_at"`
	Source   string `json:"source"`
}

// NoteAppVersion records a version when it differs from the app's last known
// one. It reports whether it was new.
func (s *Store) NoteAppVersion(ctx context.Context, slug, version, source string) bool {
	slug, version = strings.TrimSpace(slug), strings.TrimSpace(version)
	if slug == "" || version == "" {
		return false
	}
	var last string
	err := s.DB.QueryRowContext(ctx, `SELECT version FROM app_versions WHERE app_slug = ? ORDER BY seen_at DESC, id DESC LIMIT 1`, slug).Scan(&last)
	if err != nil && err != sql.ErrNoRows {
		return false
	}
	if last == version {
		return false
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO app_versions (app_slug, version, previous, seen_at, source) VALUES (?, ?, ?, ?, ?)`, slug, version, last, Now(), source)
	return err == nil
}

// AppVersionsSince lists the versions seen since a moment, oldest first, with
// the version before each one filled in (back-filled rows have none stored).
// Baselines (a version present at migration, start unknown) are not listed
// but count as the previous version of what follows.
func (s *Store) AppVersionsSince(ctx context.Context, since string) ([]AppVersion, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT app_slug, version, seen_at, source FROM app_versions ORDER BY app_slug, seen_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppVersion{}
	prev := map[string]string{}
	for rows.Next() {
		var v AppVersion
		if err := rows.Scan(&v.App, &v.Version, &v.SeenAt, &v.Source); err != nil {
			return nil, err
		}
		p := prev[v.App]
		prev[v.App] = v.Version
		if v.Version == p || v.Source == "baseline" || v.SeenAt < since {
			continue
		}
		v.Previous = p
		out = append(out, v)
	}
	return out, rows.Err()
}

const usageKeepDays = 400

func usageDay(t time.Time) string { return t.UTC().Format("2006-01-02") }

// bumpUsage adds one to an app's metric for today and, with a person, notes
// that person as one of the day's people. Errors are ignored: counting use
// must never fail the thing being counted.
func bumpUsage(ctx context.Context, ex interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, app, metric string, userID int64) {
	app = strings.TrimSpace(app)
	if app == "" {
		return
	}
	day := usageDay(time.Now())
	_, _ = ex.ExecContext(ctx, `INSERT INTO usage_days (day, app, metric, n) VALUES (?, ?, ?, 1) ON CONFLICT(day, app, metric) DO UPDATE SET n = n + 1`, day, app, metric)
	if userID > 0 {
		_, _ = ex.ExecContext(ctx, `INSERT OR IGNORE INTO usage_people (day, app, user_id) VALUES (?, ?, ?)`, day, app, userID)
	}
}

// UsageRow is one app's metric on one day.
type UsageRow struct {
	Day    string `json:"day"`
	App    string `json:"app"`
	Metric string `json:"metric"`
	N      int64  `json:"n"`
}

// UsageSince lists every app's daily use since a day (YYYY-MM-DD), with
// "people" = the number of different people that day.
func (s *Store) UsageSince(ctx context.Context, since string) ([]UsageRow, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT day, app, metric, n FROM usage_days WHERE day >= ? AND n > 0
		UNION ALL
		SELECT day, app, 'people', COUNT(*) FROM usage_people WHERE day >= ? GROUP BY day, app
		ORDER BY 1, 2, 3`, since, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageRow{}
	for rows.Next() {
		var u UsageRow
		if err := rows.Scan(&u.Day, &u.App, &u.Metric, &u.N); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// PruneUsage drops use older than usageKeepDays.
func (s *Store) PruneUsage(ctx context.Context) {
	cut := usageDay(time.Now().AddDate(0, 0, -usageKeepDays))
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM usage_days WHERE day < ?`, cut)
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM usage_people WHERE day < ?`, cut)
}
