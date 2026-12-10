package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
)

// AppLink lets one app act for a person in another app, for one scope.
type AppLink struct {
	ID         int64  `json:"id"`
	AppID      int64  `json:"app_id"`
	AppSlug    string `json:"app_slug"`
	AppName    string `json:"app_name"`
	TargetSlug string `json:"target_slug"`
	Scope      string `json:"scope"`
	Reason     string `json:"reason"`
	Declared   bool   `json:"declared"`
	Enabled    bool   `json:"enabled"`
	Uses       int64  `json:"uses"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	CreatedAt  string `json:"created_at"`
	OptOuts    int    `json:"opt_outs"`
	// RuleID is the "every app" rule that made the link; 0 = the app named the target itself.
	RuleID int64 `json:"rule_id,omitempty"`

	customName string
}

const linkCols = `l.id, l.app_id, a.slug, a.name, a.custom_name, l.target_slug, l.scope, l.reason, l.declared, l.enabled, l.uses, l.last_used_at, l.created_at,
	(SELECT COUNT(*) FROM app_link_optouts o WHERE o.link_id = l.id), l.rule_id`

func scanLink(sc interface{ Scan(...any) error }) (*AppLink, error) {
	var l AppLink
	var en int
	var used sql.NullString
	if err := sc.Scan(&l.ID, &l.AppID, &l.AppSlug, &l.AppName, &l.customName, &l.TargetSlug, &l.Scope, &l.Reason, &l.Declared, &en, &l.Uses, &used, &l.CreatedAt, &l.OptOuts, &l.RuleID); err != nil {
		return nil, notFound(err)
	}
	l.Enabled, l.LastUsedAt = en == 1, nullStr(used)
	return &l, nil
}

func (s *Store) queryLinks(ctx context.Context, where string, args ...any) ([]AppLink, error) {
	if strings.TrimSpace(where) == "" {
		where = "WHERE l.declared = 1"
	} else {
		where += " AND l.declared = 1"
	}
	// Read before the rows are open: they hold the one connection, and the
	// first read of the family name after a start is a query of its own.
	family := s.familyName(ctx)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+linkCols+` FROM app_links l JOIN apps a ON a.id = l.app_id `+where+` ORDER BY a.name, l.target_slug, l.scope`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppLink{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		l.AppName = DisplayName(l.AppName, l.customName, family)
		out = append(out, *l)
	}
	return out, rows.Err()
}

// ListLinks returns every link on the box.
func (s *Store) ListLinks(ctx context.Context) ([]AppLink, error) { return s.queryLinks(ctx, "") }

// ListAppLinks returns the links an app declared.
func (s *Store) ListAppLinks(ctx context.Context, appID int64) ([]AppLink, error) {
	return s.queryLinks(ctx, "WHERE l.app_id = ?", appID)
}

// ListLinksTo returns the links apps declared to target (who uses it).
func (s *Store) ListLinksTo(ctx context.Context, target string) ([]AppLink, error) {
	return s.queryLinks(ctx, "WHERE l.target_slug = ?", target)
}

// GetLink loads one link.
func (s *Store) GetLink(ctx context.Context, id int64) (*AppLink, error) {
	return s.namedLink(ctx)(scanLink(s.DB.QueryRowContext(ctx, `SELECT `+linkCols+` FROM app_links l JOIN apps a ON a.id = l.app_id WHERE l.id = ?`, id)))
}

// FindLink loads the link for (app, target, scope).
func (s *Store) FindLink(ctx context.Context, appID int64, target, scope string) (*AppLink, error) {
	return s.namedLink(ctx)(scanLink(s.DB.QueryRowContext(ctx, `SELECT `+linkCols+` FROM app_links l JOIN apps a ON a.id = l.app_id WHERE l.app_id = ? AND l.target_slug = ? AND l.scope = ?`, appID, target, scope)))
}

func (s *Store) namedLink(ctx context.Context) func(*AppLink, error) (*AppLink, error) {
	return func(l *AppLink, err error) (*AppLink, error) {
		if err == nil {
			l.AppName = DisplayName(l.AppName, l.customName, s.familyName(ctx))
		}
		return l, err
	}
}

// EveryApp as a LinkWant's Target asks for the scope in every app that offers it.
const EveryApp = "*"

// LinkWant is one (target, scope) an app's manifest asks for. Target EveryApp
// makes a rule instead of a link.
type LinkWant struct {
	Target, Scope, Reason string
}

// LinkRule is an app asking for one scope in every app that offers it.
type LinkRule struct {
	ID        int64  `json:"id"`
	AppID     int64  `json:"app_id"`
	AppSlug   string `json:"app_slug"`
	AppName   string `json:"app_name"`
	Scope     string `json:"scope"`
	Reason    string `json:"reason"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
	// Links are the apps the rule reaches now; LinksOn how many of those are switched on.
	Links   int `json:"links"`
	LinksOn int `json:"links_on"`
}

// manifestOffers reads the scopes an app's stored manifest offers.
func manifestOffers(manifest string) map[string]bool {
	var m struct {
		Offers []struct {
			Scope string `json:"scope"`
		} `json:"offers"`
	}
	_ = json.Unmarshal([]byte(manifest), &m)
	out := map[string]bool{}
	for _, o := range m.Offers {
		out[o.Scope] = true
	}
	return out
}

// SyncAppLinks makes the app's links match its manifest: new ones are
// approved only at enrollment; updates require an admin grant. Existing
// approvals and opt-outs survive removal and re-addition of a declaration.
//
// Rules (Target EveryApp) are kept the same way, and in the same transaction
// the links they stand for are brought up to date in both directions: this
// app's rules reach every app that offers the scope, and every other app's
// rules reach this app for what it offers now. A link a rule makes starts as
// the rule stands; one that exists keeps its own switch.
func (s *Store) SyncAppLinks(ctx context.Context, appID int64, wants []LinkWant, approveNew ...bool) error {
	approve := boolInt(len(approveNew) > 0 && approveNew[0])
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE app_links SET declared=0 WHERE app_id=?`, appID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE app_link_rules SET declared=0 WHERE app_id=?`, appID); err != nil {
		return err
	}
	for _, w := range wants {
		if w.Target == EveryApp {
			if _, err = tx.ExecContext(ctx, `INSERT INTO app_link_rules(app_id,scope,reason,enabled,declared) VALUES(?,?,?,?,1)
   ON CONFLICT(app_id,scope) DO UPDATE SET reason=excluded.reason,declared=1`, appID, w.Scope, w.Reason, approve); err != nil {
				return err
			}
			continue
		}
		// named by the app itself: the link is its own, whatever rule made it before
		if _, err = tx.ExecContext(ctx, `INSERT INTO app_links(app_id,target_slug,scope,reason,enabled,declared) VALUES(?,?,?,?,?,1)
   ON CONFLICT(app_id,target_slug,scope) DO UPDATE SET reason=excluded.reason,declared=1,rule_id=0`, appID, w.Target, w.Scope, w.Reason, approve); err != nil {
			return err
		}
	}

	// who offers what, and this app's slug
	type offering struct {
		id     int64
		slug   string
		offers map[string]bool
	}
	var apps []offering
	var self offering
	rows, err := tx.QueryContext(ctx, `SELECT id, slug, manifest FROM apps`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var o offering
		var m string
		if err = rows.Scan(&o.id, &o.slug, &m); err != nil {
			rows.Close()
			return err
		}
		o.offers = manifestOffers(m)
		if o.id == appID {
			self = o
		}
		apps = append(apps, o)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	type rule struct {
		id, appID int64
		scope     string
		reason    string
		enabled   int
	}
	var rules []rule
	rows, err = tx.QueryContext(ctx, `SELECT id, app_id, scope, reason, enabled FROM app_link_rules WHERE declared=1`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var r rule
		if err = rows.Scan(&r.id, &r.appID, &r.scope, &r.reason, &r.enabled); err != nil {
			rows.Close()
			return err
		}
		rules = append(rules, r)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	// A link the app named itself (declared, rule_id 0) is left as it is.
	const upsert = `INSERT INTO app_links(app_id,target_slug,scope,reason,enabled,declared,rule_id) VALUES(?,?,?,?,?,1,?)
   ON CONFLICT(app_id,target_slug,scope) DO UPDATE SET
     reason  = CASE WHEN declared=1 AND rule_id=0 THEN reason ELSE excluded.reason END,
     rule_id = CASE WHEN declared=1 AND rule_id=0 THEN 0 ELSE excluded.rule_id END,
     declared = 1`
	for _, r := range rules {
		if r.appID == appID {
			for _, t := range apps {
				if t.id != appID && t.offers[r.scope] {
					if _, err = tx.ExecContext(ctx, upsert, appID, t.slug, r.scope, r.reason, r.enabled, r.id); err != nil {
						return err
					}
				}
			}
		} else if self.slug != "" && self.offers[r.scope] {
			if _, err = tx.ExecContext(ctx, upsert, r.appID, self.slug, r.scope, r.reason, r.enabled, r.id); err != nil {
				return err
			}
		}
	}
	// Links rules made into this app for something it no longer offers go away
	// (they come back, switches kept, if it offers it again).
	if self.slug != "" {
		lrows, err := tx.QueryContext(ctx, `SELECT id, scope FROM app_links WHERE target_slug=? AND rule_id>0 AND declared=1`, self.slug)
		if err != nil {
			return err
		}
		var gone []int64
		for lrows.Next() {
			var id int64
			var scope string
			if err = lrows.Scan(&id, &scope); err != nil {
				lrows.Close()
				return err
			}
			if !self.offers[scope] {
				gone = append(gone, id)
			}
		}
		if err = lrows.Close(); err != nil {
			return err
		}
		for _, id := range gone {
			if _, err = tx.ExecContext(ctx, `UPDATE app_links SET declared=0 WHERE id=?`, id); err != nil {
				return err
			}
		}
	}
	// ...and so do the links of rules no app declares any more.
	if _, err = tx.ExecContext(ctx, `UPDATE app_links SET declared=0 WHERE rule_id>0 AND declared=1 AND rule_id NOT IN (SELECT id FROM app_link_rules WHERE declared=1)`); err != nil {
		return err
	}
	return tx.Commit()
}

const ruleCols = `r.id, r.app_id, a.slug, a.name, a.custom_name, r.scope, r.reason, r.enabled, r.created_at,
	(SELECT COUNT(*) FROM app_links l WHERE l.rule_id = r.id AND l.declared = 1),
	(SELECT COUNT(*) FROM app_links l WHERE l.rule_id = r.id AND l.declared = 1 AND l.enabled = 1)`

func (s *Store) scanRule(ctx context.Context, sc interface{ Scan(...any) error }) (*LinkRule, error) {
	var r LinkRule
	var custom string
	var en int
	if err := sc.Scan(&r.ID, &r.AppID, &r.AppSlug, &r.AppName, &custom, &r.Scope, &r.Reason, &en, &r.CreatedAt, &r.Links, &r.LinksOn); err != nil {
		return nil, notFound(err)
	}
	r.Enabled = en == 1
	r.AppName = DisplayName(r.AppName, custom, s.familyName(ctx))
	return &r, nil
}

// ListLinkRules returns every declared rule on the box.
func (s *Store) ListLinkRules(ctx context.Context) ([]LinkRule, error) {
	s.familyName(ctx) // before the rows hold the one connection: scanRule asks for it (see queryLinks)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+ruleCols+` FROM app_link_rules r JOIN apps a ON a.id = r.app_id WHERE r.declared = 1 ORDER BY a.name, r.scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LinkRule{}
	for rows.Next() {
		r, err := s.scanRule(ctx, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// GetLinkRule loads one rule.
func (s *Store) GetLinkRule(ctx context.Context, id int64) (*LinkRule, error) {
	return s.scanRule(ctx, s.DB.QueryRowContext(ctx, `SELECT `+ruleCols+` FROM app_link_rules r JOIN apps a ON a.id = r.app_id WHERE r.id = ?`, id))
}

// SetLinkRuleEnabled flips a rule and every link it made: one switch for
// "every app", after which each link can still be switched on its own.
func (s *Store) SetLinkRuleEnabled(ctx context.Context, id int64, on bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE app_link_rules SET enabled = ? WHERE id = ?`, boolInt(on), id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE app_links SET enabled = ? WHERE rule_id = ?`, boolInt(on), id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetLinkEnabled flips the admin's box-wide switch.
func (s *Store) SetLinkEnabled(ctx context.Context, id int64, on bool) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE app_links SET enabled = ? WHERE id = ?`, boolInt(on), id)
	return err
}

// LinkOptedOut reports whether a person switched a link off.
func (s *Store) LinkOptedOut(ctx context.Context, linkID, userID int64) bool {
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_link_optouts WHERE link_id = ? AND user_id = ?`, linkID, userID).Scan(&n)
	return n > 0
}

// SetLinkOptOut records (off) or clears (on) a person's own switch.
func (s *Store) SetLinkOptOut(ctx context.Context, linkID, userID int64, off bool) error {
	var err error
	if off {
		_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO app_link_optouts (link_id, user_id) VALUES (?, ?)`, linkID, userID)
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM app_link_optouts WHERE link_id = ? AND user_id = ?`, linkID, userID)
	}
	return err
}

// TouchLinks counts one issued token against each link.
func (s *Store) TouchLinks(ctx context.Context, ids []int64) {
	for _, id := range ids {
		_, _ = s.DB.ExecContext(ctx, `UPDATE app_links SET uses = uses + 1, last_used_at = ? WHERE id = ?`, Now(), id)
	}
}

// LinkToken is an issued pcx_ token.
type LinkToken struct {
	AppID      int64
	TargetSlug string
	UserID     int64
	Scope      string // space-separated
	ExpiresAt  string
}

// CreateLinkToken stores a token hash and returns the plain token.
func (s *Store) CreateLinkToken(ctx context.Context, t *LinkToken, ttl time.Duration) (string, error) {
	plain := crypto.Token("pcx_", 32)
	t.ExpiresAt = Stamp(time.Now().Add(ttl))
	_, err := s.DB.ExecContext(ctx, `INSERT INTO link_tokens (token_hash, app_id, target_slug, user_id, scope, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		crypto.Hash(plain), t.AppID, t.TargetSlug, t.UserID, t.Scope, t.ExpiresAt)
	if err == nil {
		bumpUsage(ctx, s.DB, t.TargetSlug, "link_calls", 0)
	}
	return plain, err
}

// GetLinkToken resolves a pcx_ token, ErrNotFound when expired or unknown.
func (s *Store) GetLinkToken(ctx context.Context, plain string) (*LinkToken, error) {
	var t LinkToken
	if err := s.DB.QueryRowContext(ctx, `SELECT app_id, target_slug, user_id, scope, expires_at FROM link_tokens WHERE token_hash = ?`, crypto.Hash(plain)).
		Scan(&t.AppID, &t.TargetSlug, &t.UserID, &t.Scope, &t.ExpiresAt); err != nil {
		return nil, notFound(err)
	}
	if ts, err := time.Parse(time.RFC3339Nano, t.ExpiresAt); err != nil || ts.Before(time.Now()) {
		return nil, ErrNotFound
	}
	return &t, nil
}

// LinkMode is how one person's connection from an app to a target is made, as
// the app reports it (core | direct | off).
type LinkMode struct {
	AppID     int64  `json:"app_id"`
	UserID    int64  `json:"user_id"`
	UserEmail string `json:"user_email"`
	UserName  string `json:"user_name"`
	Target    string `json:"target"`
	Mode      string `json:"mode"`
	UpdatedAt string `json:"updated_at"`
}

// SetLinkModes records what an app reports; one row per (app, person, target).
func (s *Store) SetLinkModes(ctx context.Context, appID int64, modes []LinkMode) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	for _, m := range modes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO link_modes (app_id, user_id, target, mode, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(app_id, user_id, target) DO UPDATE SET mode = excluded.mode, updated_at = excluded.updated_at`,
			appID, m.UserID, m.Target, m.Mode, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListLinkModes returns every reported mode with the person's name.
func (s *Store) ListLinkModes(ctx context.Context) ([]LinkMode, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.app_id, m.user_id, u.email, u.name, m.target, m.mode, m.updated_at
		FROM link_modes m JOIN users u ON u.id = m.user_id ORDER BY u.email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LinkMode{}
	for rows.Next() {
		var m LinkMode
		if err := rows.Scan(&m.AppID, &m.UserID, &m.UserEmail, &m.UserName, &m.Target, &m.Mode, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
