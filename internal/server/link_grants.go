package server

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// Confirmed scopes (docs/links.md, "Bulk export and import"). move:export and
// move:import open an app's whole export or import, in every app that offers
// them, so a compromised Pocket Move (or anything else holding them) would
// otherwise reach everyone's data at once. Core issues them only while an
// admin's grant is open for that acting app and person: a run window (an
// hour by default) or a standing grant (Pocket Insights' nightly read). The
// link switches still apply on top.
var confirmedScopes = map[string]bool{coreSDK.ScopeMoveExport: true, coreSDK.ScopeMoveImport: true}

const (
	grantDefaultWindow = time.Hour
	grantMaxWindow     = 7 * 24 * time.Hour
)

// grantConfirmURL is where an admin confirms a run for app and person.
func (s *Server) grantConfirmURL(app, email string) string {
	q := url.Values{"confirm": {app}, "user": {email}}
	return strings.TrimRight(s.publicBase(), "/") + "/links?" + q.Encode()
}

// GET /api/v1/link-grants (admin): the grants open now.
func (s *Server) handleListLinkGrants(w http.ResponseWriter, r *http.Request) {
	gs, err := s.store.ListLinkGrants(r.Context())
	if err != nil {
		s.fail(w, err, "link grants")
		return
	}
	scopes := []string{}
	for sc := range confirmedScopes {
		scopes = append(scopes, sc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": gs, "scopes": splitScopes("", scopes)})
}

// POST /api/v1/link-grants (admin)
//
//	{"app": "move", "user": "a@b.c", "scopes": ["move:export"], "minutes": 60}
//	{"app": "insights", "user": "a@b.c", "scopes": ["move:export"], "standing": true}
func (s *Server) handleCreateLinkGrant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		App      string   `json:"app"`
		User     string   `json:"user"`
		Scopes   []string `json:"scopes"`
		Minutes  int      `json:"minutes"`
		Standing bool     `json:"standing"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	app, err := s.store.GetAppBySlug(ctx, strings.ToLower(strings.TrimSpace(in.App)))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "unknown app")
		return
	}
	u, err := s.linkPerson(ctx, in.User)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "unknown person")
		return
	}
	scopes := splitScopes("", in.Scopes)
	if len(scopes) == 0 {
		writeErr(w, http.StatusBadRequest, "scopes required")
		return
	}
	for _, sc := range scopes {
		if !confirmedScopes[sc] {
			writeErr(w, http.StatusBadRequest, sc+" needs no confirmation")
			return
		}
	}
	ttl := grantDefaultWindow
	if in.Standing {
		ttl = 0
	} else if in.Minutes > 0 {
		ttl = time.Duration(in.Minutes) * time.Minute
		if ttl > grantMaxWindow {
			writeErr(w, http.StatusBadRequest, "a run window lasts at most 7 days; use standing for longer")
			return
		}
	}
	var by int64
	if p := principalFrom(ctx); p.User != nil {
		by = p.User.ID
	}
	for _, sc := range scopes {
		if _, err := s.store.CreateLinkGrant(ctx, app.ID, u.ID, sc, ttl, by); err != nil {
			s.fail(w, err, "link grant")
			return
		}
	}
	s.log.Info("link grant", "app", app.Slug, "user", u.Email, "scopes", scopes, "standing", ttl == 0, "window", ttl.String())
	_ = s.hub.Publish(ctx, &store.Event{Topic: "core.link.changed", Source: "core", Subject: "app:" + app.Slug,
		Payload: mustJSON(map[string]any{"app": app.Slug, "scopes": scopes, "granted": true})})
	s.handleListLinkGrants(w, r)
}

// DELETE /api/v1/link-grants/{id} (admin): ends a grant at once (tokens
// already issued live out their five minutes).
func (s *Server) handleDeleteLinkGrant(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteLinkGrant(r.Context(), idParam(r, "id")); err != nil {
		s.fail(w, err, "link grant")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
