package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// App links: one Pocket app acting for a person in another. The acting app
// lists what it needs in its manifest (`uses`), the target lists what it
// allows (`offers`), Core keeps one switch per link for the admin and one per
// person, and swaps the acting app's pca_ token for a short-lived pcx_ token
// that only the target app accepts. See docs/links.md.

const linkTokenTTL = 5 * time.Minute

var scopeRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.:-]{0,60}$`)

// Offer is one scope an app lets other apps use for a person.
type Offer struct {
	Scope       string `json:"scope"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Admin       bool   `json:"admin,omitempty"` // only for people who are admins of Core
}

// scopeHomelab is the server-wide read for admins (docs/homelab.md). The name
// is reserved: it is admin-only whatever the offering app's manifest says.
const scopeHomelab = coreSDK.ScopeHomelab

// coreTarget is Core itself as a link target: it is not a registered app, it
// offers only the admin's server-wide read, and it is read through its own
// route (/api/v1/homelab) with the app's token, never with a pcx_ token.
const coreTarget = "core"

var coreOffers = map[string]Offer{
	scopeHomelab: {Scope: scopeHomelab, Admin: true, Name: "Read this box's deployments and use (admins only)",
		Description: "Which version of each app ran from when, and per day how many sign-ins, different people, calls from other apps and events each app had. Counts only, for admins of this box; no person's data."},
}

// adminOnly reports whether a scope may be used only for an admin.
func adminOnly(o Offer) bool { return o.Admin || o.Scope == scopeHomelab }

// Use is what an app needs in another app.
type Use struct {
	App    string   `json:"app"`
	Scopes []string `json:"scopes"`
	Reason string   `json:"reason,omitempty"`
}

// Link states, worst first; "on" is the only one that issues tokens.
const (
	linkOn            = "on"
	linkOffAdmin      = "off_admin"          // the admin switched it off for the box
	linkOffPerson     = "off_person"         // the person switched it off for themselves
	linkNoTarget      = "target_missing"     // the target app is not registered
	linkNotOffered    = "not_offered"        // the target does not offer the scope
	linkNotInAudience = "not_in_audience"    // the person may not use one of the two apps
	linkNotDeclared   = "not_declared"       // the acting app never asked for it
	linkAdminOnly     = "admin_only"         // only an admin of Core may have it
	linkNeedsConfirm  = "needs_confirmation" // a confirmed scope with no open admin grant (link_grants.go)
)

// capabilityOffers are the SDK's own words for the pocket:* scopes, for a rule
// (which has no single target to ask).
var capabilityOffers = func() map[string]coreSDK.Offer {
	all := coreSDK.Capabilities{Search: &coreSDK.Searchable{}, Day: &coreSDK.DayFeed{}, Widget: &coreSDK.Widget{}, Capture: &coreSDK.QuickCapture{Kinds: []coreSDK.CaptureKind{{Kind: "x"}}}, Attach: &coreSDK.Attachable{},
		Waiting: &coreSDK.WaitingList{Kinds: []coreSDK.WaitingKind{{Kind: "x", Actions: []coreSDK.WaitingAction{{Action: "x"}}}}}}
	out := map[string]coreSDK.Offer{}
	for _, o := range all.Offers() {
		out[o.Scope] = o
	}
	return out
}()

var linkStateText = map[string]string{
	linkOn:            "on",
	linkOffAdmin:      "switched off for the whole box",
	linkOffPerson:     "switched off by the person",
	linkNoTarget:      "the target app is not registered with Core",
	linkNotOffered:    "the target app does not offer this",
	linkNotInAudience: "the person does not have access to both apps",
	linkNotDeclared:   "the app did not ask for this in its manifest",
	linkAdminOnly:     "only for admins of this box",
	linkNeedsConfirm:  "needs an admin to confirm this run in Pocket Core (Links → Bulk export and import)",
}

// appOffers reads the offers from an app's stored manifest.
func appOffers(a *store.App) map[string]Offer {
	var m struct {
		Offers []Offer `json:"offers"`
	}
	_ = json.Unmarshal(a.Manifest, &m)
	out := map[string]Offer{}
	for _, o := range m.Offers {
		out[o.Scope] = o
	}
	return out
}

// cleanOffers and cleanUses validate the manifest parts; bad entries are dropped.
func cleanOffers(in []Offer) []Offer {
	out := []Offer{}
	seen := map[string]bool{}
	for _, o := range in {
		o.Scope = strings.ToLower(strings.TrimSpace(o.Scope))
		if !scopeRe.MatchString(o.Scope) || seen[o.Scope] {
			continue
		}
		seen[o.Scope] = true
		o.Name, o.Description = strings.TrimSpace(o.Name), strings.TrimSpace(o.Description)
		out = append(out, o)
	}
	return out
}

func cleanUses(self string, in []Use) []store.LinkWant {
	out := []store.LinkWant{}
	seen := map[[2]string]bool{}
	for _, u := range in {
		target := strings.ToLower(strings.TrimSpace(u.App))
		// "*" = every app that offers the scope (a rule, see store.SyncAppLinks)
		if target != store.EveryApp && (!slugRe.MatchString(target) || target == self) {
			continue
		}
		for _, sc := range u.Scopes {
			sc = strings.ToLower(strings.TrimSpace(sc))
			k := [2]string{target, sc}
			if !scopeRe.MatchString(sc) || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, store.LinkWant{Target: target, Scope: sc, Reason: strings.TrimSpace(u.Reason)})
		}
	}
	return out
}

// linkState decides whether a link works for a person right now.
func (s *Server) linkState(ctx context.Context, l *store.AppLink, u *store.User) string {
	if !l.Declared {
		return linkNotDeclared
	}
	if _, ok := serviceType(l.TargetSlug); ok {
		return s.serviceLinkState(ctx, l, u)
	}
	var offer Offer
	if l.TargetSlug == coreTarget {
		o, ok := coreOffers[l.Scope]
		if !ok {
			return linkNotOffered
		}
		offer = o
		if u != nil && !s.appAdmits(ctx, l.AppID, u) {
			return linkNotInAudience
		}
	} else {
		target, err := s.store.GetAppBySlug(ctx, l.TargetSlug)
		if err != nil {
			return linkNoTarget
		}
		o, ok := appOffers(target)[l.Scope]
		if !ok {
			return linkNotOffered
		}
		offer = o
		if u != nil && (!s.appAdmits(ctx, l.AppID, u) || !s.appAdmits(ctx, target.ID, u)) {
			return linkNotInAudience
		}
	}
	if u != nil && adminOnly(offer) && !u.IsAdmin() {
		return linkAdminOnly
	}
	if !l.Enabled {
		return linkOffAdmin
	}
	if u != nil && s.store.LinkOptedOut(ctx, l.ID, u.ID) {
		return linkOffPerson
	}
	if u != nil && confirmedScopes[l.Scope] && !s.store.HasLinkGrant(ctx, l.AppID, u.ID, l.Scope) {
		return linkNeedsConfirm
	}
	return linkOn
}

func splitScopes(scope string, list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, sc := range append(strings.Fields(scope), list...) {
		sc = strings.ToLower(strings.TrimSpace(sc))
		if sc != "" && !seen[sc] {
			seen[sc] = true
			out = append(out, sc)
		}
	}
	sort.Strings(out)
	return out
}

// linkPerson finds the person an app wants to act for, by email.
func (s *Server) linkPerson(ctx context.Context, email string) (*store.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, errors.New("user (email) required")
	}
	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil || u.Disabled {
		return nil, store.ErrNotFound
	}
	return u, nil
}

// handleLinkToken swaps the calling app's token for a pcx_ token that lets it
// act for one person in one target app, for the requested scopes.
//
//	POST /api/v1/links/token {"user": "a@b.c", "app": "money", "scope": "transactions:write"}
func (s *Server) handleLinkToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	var in struct {
		User   string   `json:"user"`
		App    string   `json:"app"`
		Scope  string   `json:"scope"`
		Scopes []string `json:"scopes"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	target := strings.ToLower(strings.TrimSpace(in.App))
	scopes := splitScopes(in.Scope, in.Scopes)
	if _, ok := serviceType(target); ok {
		writeErr(w, http.StatusBadRequest, "services are reached through /api/v1/services/credential")
		return
	}
	if target == "" || len(scopes) == 0 {
		writeErr(w, http.StatusBadRequest, "app and scope required")
		return
	}
	if target == coreTarget {
		writeErr(w, http.StatusBadRequest, "Pocket Core is read through /api/v1/homelab with the app's own token")
		return
	}
	u, err := s.linkPerson(ctx, in.User)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "unknown person", "reason": "unknown_user"})
		return
	}
	ids := []int64{}
	for _, sc := range scopes {
		l, err := s.store.FindLink(ctx, caller.App.ID, target, sc)
		state := linkNotDeclared
		if err == nil {
			state = s.linkState(ctx, l, u)
			ids = append(ids, l.ID)
		}
		if state != linkOn {
			out := map[string]any{"error": target + " " + sc + ": " + linkStateText[state], "reason": state, "scope": sc}
			if state == linkNeedsConfirm {
				out["confirm_url"] = s.grantConfirmURL(caller.App.Slug, u.Email)
				s.log.Info("link refused: no admin grant", "app", caller.App.Slug, "target", target, "user", u.Email, "scope", sc)
			}
			writeJSON(w, http.StatusForbidden, out)
			return
		}
	}
	targetApp, _ := s.store.GetAppBySlug(ctx, target)
	tok, err := s.store.CreateLinkToken(ctx, &store.LinkToken{AppID: caller.App.ID, TargetSlug: target, UserID: u.ID, Scope: strings.Join(scopes, " ")}, linkTokenTTL)
	if err != nil {
		s.fail(w, err, "link token")
		return
	}
	s.store.TouchLinks(ctx, ids)
	s.log.Debug("link token", "app", caller.App.Slug, "target", target, "user", u.Email, "scope", scopes)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": tok, "token_type": "Bearer", "expires_in": int(linkTokenTTL.Seconds()), "scope": strings.Join(scopes, " "),
		"app": target, "url": targetApp.URL, "public_url": targetApp.EffectivePublicURL(),
	})
}

// handleLinkStatus tells the calling app which of its links work for a person
// (so it can show or hide an option) without issuing anything.
//
//	GET /api/v1/links/status?user=a@b.c[&app=money]
func (s *Server) handleLinkStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	only := strings.ToLower(r.URL.Query().Get("app"))
	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	links, err := s.store.ListAppLinks(ctx, caller.App.ID)
	if err != nil {
		s.fail(w, err, "links")
		return
	}
	out := []map[string]any{}
	for i := range links {
		l := &links[i]
		if (only != "" && l.TargetSlug != only) || (scope != "" && l.Scope != scope) {
			continue
		}
		st := s.linkState(ctx, l, u)
		row := map[string]any{"app": l.TargetSlug, "scope": l.Scope, "state": st, "on": st == linkOn, "detail": linkStateText[st]}
		// With ?scope= the caller is finding out who offers something (sdk.Capable): say who each app is.
		if scope != "" {
			if t := s.linkTarget(ctx, l.TargetSlug); t != nil {
				row["target"] = t
			}
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleLinkIncoming answers an app which apps declared a link to it (with
// ?scope=, only for that scope) and how each stands for the person: Pocket AI
// lists the apps that may ask it for text, so a person can give each its own
// default model before the app has ever asked.
func (s *Server) handleLinkIncoming(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	links, err := s.store.ListLinksTo(ctx, caller.App.Slug)
	if err != nil {
		s.fail(w, err, "links")
		return
	}
	out := []map[string]any{}
	for i := range links {
		l := &links[i]
		if scope != "" && l.Scope != scope {
			continue
		}
		st := s.linkState(ctx, l, u)
		out = append(out, map[string]any{"app": l.AppSlug, "name": l.AppName, "scope": l.Scope, "state": st, "on": st == linkOn, "detail": linkStateText[st]})
	}
	writeJSON(w, http.StatusOK, out)
}

// linkTarget is what an app that found another through a rule needs to show
// it and to talk to it: its name, icon, addresses and what its manifest says
// about its capabilities. Nil for a service or an app that is not registered.
func (s *Server) linkTarget(ctx context.Context, slug string) map[string]any {
	if _, ok := serviceType(slug); ok {
		return nil
	}
	a, err := s.store.GetAppBySlug(ctx, slug)
	if err != nil {
		return nil
	}
	var m Manifest
	_ = json.Unmarshal(a.Manifest, &m)
	icon := a.Icon
	if icon != "" && !strings.HasPrefix(icon, "http://") && !strings.HasPrefix(icon, "https://") {
		icon = strings.TrimRight(a.EffectivePublicURL(), "/") + "/" + strings.TrimLeft(icon, "/")
	}
	t := map[string]any{"name": a.Name, "icon": icon, "url": a.URL, "public_url": a.EffectivePublicURL(), "version": a.Version, "category": m.Category}
	if m.Search != nil {
		t["search"] = m.Search
	}
	if m.Day != nil {
		t["day"] = m.Day
	}
	if m.Widget != nil {
		t["widget"] = m.Widget
	}
	if m.Capture != nil {
		t["capture"] = m.Capture
	}
	if m.Attach != nil {
		t["attach"] = m.Attach
	}
	if m.Waiting != nil {
		t["waiting"] = m.Waiting
	}
	return t
}

// introspectLinkToken answers for a pcx_ token: only the target app (or an
// admin) learns anything, and the links are re-checked so a switch turned off
// takes effect at once rather than when the token expires.
func (s *Server) introspectLinkToken(w http.ResponseWriter, r *http.Request, caller *Principal, tok string) {
	ctx := r.Context()
	inactive := func(reason string) {
		writeJSON(w, http.StatusOK, map[string]any{"active": false, "reason": reason})
	}
	t, err := s.store.GetLinkToken(ctx, tok)
	if err != nil {
		inactive("")
		return
	}
	if caller.App != nil && caller.App.Slug != t.TargetSlug {
		inactive("wrong_audience")
		return
	}
	u, err := s.store.GetUser(ctx, t.UserID)
	if err != nil || u.Disabled {
		inactive("")
		return
	}
	actor, err := s.store.GetApp(ctx, t.AppID)
	if err != nil {
		inactive("")
		return
	}
	for _, sc := range strings.Fields(t.Scope) {
		l, err := s.store.FindLink(ctx, t.AppID, t.TargetSlug, sc)
		if err != nil {
			inactive(linkNotDeclared)
			return
		}
		if st := s.linkState(ctx, l, u); st != linkOn {
			inactive(st)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active": true, "iss": s.oidc.Issuer, "kind": "delegated", "scope": t.Scope, "audience": t.TargetSlug, "expires_at": t.ExpiresAt,
		"user": map[string]any{"id": u.ID, "sub": u.Subject, "auth_revision": u.AuthRevision, "email": u.Email, "name": u.Name, "role": u.Role},
		"app":  map[string]any{"id": actor.ID, "slug": actor.Slug, "name": actor.Name},
	})
}

// linkView is a link with the names and words a person needs to decide.
func (s *Server) linkView(ctx context.Context, l *store.AppLink, u *store.User) map[string]any {
	v := map[string]any{"id": l.ID, "app_slug": l.AppSlug, "app_name": l.AppName, "target_slug": l.TargetSlug, "target_name": l.TargetSlug,
		"scope": l.Scope, "scope_name": l.Scope, "scope_description": "", "reason": l.Reason, "enabled": l.Enabled,
		"uses": l.Uses, "last_used_at": l.LastUsedAt, "opt_outs": l.OptOuts, "target_registered": false, "offered": false, "rule_id": l.RuleID}
	if typ, ok := serviceType(l.TargetSlug); ok {
		s.serviceLinkView(ctx, v, typ, u)
	} else if o, ok := coreOffers[l.Scope]; ok && l.TargetSlug == coreTarget {
		v["target_name"], v["target_registered"], v["offered"] = "Pocket Core", true, true
		v["scope_name"], v["scope_description"], v["admin_only"] = o.Name, o.Description, true
	} else if target, err := s.store.GetAppBySlug(ctx, l.TargetSlug); err == nil {
		v["target_name"], v["target_registered"] = target.Name, true
		if o, ok := appOffers(target)[l.Scope]; ok {
			v["offered"] = true
			if o.Name != "" {
				v["scope_name"] = o.Name
			}
			v["scope_description"] = o.Description
			v["admin_only"] = adminOnly(o)
		}
	}
	st := s.linkState(ctx, l, u)
	v["state"], v["detail"] = st, linkStateText[st]
	return v
}

// handleListLinks is the admin's view of every link on the box.
func (s *Server) handleListLinks(w http.ResponseWriter, r *http.Request) {
	links, err := s.store.ListLinks(r.Context())
	if err != nil {
		s.fail(w, err, "links")
		return
	}
	modes := s.modesByPair(r.Context())
	out := []map[string]any{}
	for i := range links {
		v := s.linkView(r.Context(), &links[i], nil)
		people := modes[[2]any{links[i].AppID, links[i].TargetSlug}]
		count := map[string]int{"core": 0, "direct": 0, "off": 0}
		for _, m := range people {
			count[m["mode"].(string)]++
		}
		v["modes"], v["mode_people"] = count, people
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

// modesByPair groups the reported connection modes by (app id, target).
func (s *Server) modesByPair(ctx context.Context) map[[2]any][]map[string]any {
	out := map[[2]any][]map[string]any{}
	list, err := s.store.ListLinkModes(ctx)
	if err != nil {
		return out
	}
	for _, m := range list {
		k := [2]any{m.AppID, m.Target}
		out[k] = append(out[k], map[string]any{"email": m.UserEmail, "name": m.UserName, "mode": m.Mode, "updated_at": m.UpdatedAt})
	}
	return out
}

// handleReportModes records how an app actually connects each person to each
// target: "core", "direct" (a pasted URL and key Core can't switch) or "off".
// Report only, so the Links page can show the whole map.
//
//	PUT /api/v1/links/modes {"modes": [{"user": "a@b.c", "target": "money", "mode": "direct"}]}
func (s *Server) handleReportModes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	var in struct {
		Modes []struct {
			User   string `json:"user"`
			Target string `json:"target"`
			Mode   string `json:"mode"`
		} `json:"modes"`
	}
	if err := decode(r, &in); err != nil || len(in.Modes) > 2000 {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	rows := []store.LinkMode{}
	skipped := 0
	for _, m := range in.Modes {
		target := strings.ToLower(strings.TrimSpace(m.Target))
		mode := strings.ToLower(strings.TrimSpace(m.Mode))
		typ, isSvc := serviceType(target)
		valid := (isSvc && slugRe.MatchString(typ)) || (!isSvc && slugRe.MatchString(target) && target != caller.App.Slug)
		if !valid || (mode != "core" && mode != "direct" && mode != "off") {
			skipped++
			continue
		}
		u, err := s.linkPerson(ctx, m.User)
		if err != nil {
			skipped++
			continue
		}
		rows = append(rows, store.LinkMode{UserID: u.ID, Target: target, Mode: mode})
	}
	if err := s.store.SetLinkModes(ctx, caller.App.ID, rows); err != nil {
		s.fail(w, err, "link modes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recorded": len(rows), "skipped": skipped})
}

// handleUpdateLink flips the box-wide switch.
func (s *Server) handleUpdateLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil || in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "enabled required")
		return
	}
	l, err := s.store.GetLink(r.Context(), idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "link")
		return
	}
	wasOn := l.Enabled
	if err := s.store.SetLinkEnabled(r.Context(), l.ID, *in.Enabled); err != nil {
		s.fail(w, err, "link")
		return
	}
	if wasOn && !*in.Enabled {
		s.replaceKeysAfterSwitchOff(r.Context(), l, nil, linkOffAdmin) // everyone's connector-made key there
	}
	l, _ = s.store.GetLink(r.Context(), l.ID)
	_ = s.hub.Publish(r.Context(), &store.Event{Topic: "core.link.changed", Source: "core", Subject: "app:" + l.AppSlug,
		Payload: mustJSON(map[string]any{"app": l.AppSlug, "target": l.TargetSlug, "scope": l.Scope, "enabled": l.Enabled})})
	writeJSON(w, http.StatusOK, s.linkView(r.Context(), l, nil))
}

// handleListLinkRules is the admin's view of the "every app" rules: an app
// asking for one scope in every app that offers it.
func (s *Server) handleListLinkRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.store.ListLinkRules(r.Context())
	if err != nil {
		s.fail(w, err, "link rules")
		return
	}
	out := make([]map[string]any, 0, len(rules))
	for i := range rules {
		out = append(out, s.linkRuleView(&rules[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) linkRuleView(r *store.LinkRule) map[string]any {
	name, desc := r.Scope, ""
	if o, ok := capabilityOffers[r.Scope]; ok {
		name, desc = o.Name, o.Description
	}
	return map[string]any{"id": r.ID, "app_slug": r.AppSlug, "app_name": r.AppName, "scope": r.Scope, "scope_name": name, "scope_description": desc,
		"reason": r.Reason, "enabled": r.Enabled, "links": r.Links, "links_on": r.LinksOn, "created_at": r.CreatedAt}
}

// handleUpdateLinkRule flips a rule: every link it made follows, and apps
// installed later start the same way. Each link keeps its own switch after.
func (s *Server) handleUpdateLinkRule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil || in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "enabled required")
		return
	}
	rule, err := s.store.GetLinkRule(r.Context(), idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "link rule")
		return
	}
	if err := s.store.SetLinkRuleEnabled(r.Context(), rule.ID, *in.Enabled); err != nil {
		s.fail(w, err, "link rule")
		return
	}
	rule, _ = s.store.GetLinkRule(r.Context(), rule.ID)
	_ = s.hub.Publish(r.Context(), &store.Event{Topic: "core.link.changed", Source: "core", Subject: "app:" + rule.AppSlug,
		Payload: mustJSON(map[string]any{"app": rule.AppSlug, "target": store.EveryApp, "scope": rule.Scope, "enabled": rule.Enabled})})
	writeJSON(w, http.StatusOK, s.linkRuleView(rule))
}

// handleMyLinks lists the links that can act for the caller, with their own switch.
func (s *Server) handleMyLinks(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	if u == nil {
		writeErr(w, http.StatusForbidden, "people only")
		return
	}
	links, err := s.store.ListLinks(r.Context())
	if err != nil {
		s.fail(w, err, "links")
		return
	}
	modes := s.modesByPair(r.Context())
	out := []map[string]any{}
	for i := range links {
		v := s.linkView(r.Context(), &links[i], u)
		switch v["state"] {
		case linkNoTarget, linkNotOffered, linkNotInAudience, linkAdminOnly:
			continue // nothing the person could switch
		}
		v["on_for_me"] = !s.store.LinkOptedOut(r.Context(), links[i].ID, u.ID)
		for _, m := range modes[[2]any{links[i].AppID, links[i].TargetSlug}] {
			if m["email"] == u.Email {
				v["my_mode"] = m["mode"]
			}
		}
		delete(v, "opt_outs")
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleUpdateMyLink is the person's own switch for a link.
func (s *Server) handleUpdateMyLink(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	if u == nil {
		writeErr(w, http.StatusForbidden, "people only")
		return
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil || in.Enabled == nil {
		writeErr(w, http.StatusBadRequest, "enabled required")
		return
	}
	l, err := s.store.GetLink(r.Context(), idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "link")
		return
	}
	wasOn := l.Enabled && !s.store.LinkOptedOut(r.Context(), l.ID, u.ID)
	if err := s.store.SetLinkOptOut(r.Context(), l.ID, u.ID, !*in.Enabled); err != nil {
		s.fail(w, err, "link")
		return
	}
	if wasOn && !*in.Enabled {
		s.replaceKeysAfterSwitchOff(r.Context(), l, u, linkOffPerson) // their connector-made key there
	}
	v := s.linkView(r.Context(), l, u)
	v["on_for_me"] = *in.Enabled
	writeJSON(w, http.StatusOK, v)
}
