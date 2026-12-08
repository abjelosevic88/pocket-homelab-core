package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// "A new version is out" inside every app. Each app's shared script
// (sdk/ask-widget.js) asks GET /api/v1/update-notice/{slug} with the person's
// Core cookie; admins hear about a newer release of that app and get a link to
// its page here (/apps/{slug}?update=1), where Update moves it to the newest
// release with the installer's usual backup and rollback. Everyone else hears
// shown=false: only an admin can update apps.

// appUpdate is a newer release of one registered app.
type appUpdate struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Updatable bool   `json:"can_update"` // Core can move it (else Note says how)
	Note      string `json:"note,omitempty"`
}

// appUpdateFor finds a newer release of the app registered as slug in the app
// catalog (installer releases, then signed binary releases). nil = none known.
func (s *Server) appUpdateFor(ctx context.Context, slug string, refresh bool) *appUpdate {
	if slug == "" || slug == "core" {
		return nil
	}
	a, err := s.store.GetAppBySlug(ctx, slug)
	if err != nil || a == nil || a.Version == "" {
		return nil
	}
	installerOn := s.inst != nil && s.installerState(ctx) == ""
	covered := map[string]bool{}
	if installerOn {
		if rels, err := s.inst.Catalog(ctx, refresh); err == nil {
			for _, rel := range rels {
				covered[rel.Slug] = true
				if rel.Slug == slug {
					return newerRelease(a.Name, a.Version, rel.Version, rel.Updatable, rel.UpdateNote, slug)
				}
			}
		}
	}
	for _, rel := range s.binaryReleases(ctx, refresh, covered) {
		if rel.Slug == slug {
			return newerRelease(a.Name, a.Version, rel.Version, rel.Updatable && installerOn, rel.UpdateNote, slug)
		}
	}
	return nil
}

func newerRelease(name, have, latest string, updatable bool, note, slug string) *appUpdate {
	if !semverNewer(have, latest) {
		return nil
	}
	if !updatable && note == "" {
		note = "update it by hand"
	}
	return &appUpdate{Slug: slug, Name: name, Current: strings.TrimPrefix(have, "v"), Latest: strings.TrimPrefix(latest, "v"), Updatable: updatable, Note: note}
}

func (s *Server) updateNoticeRoutes(r chi.Router) {
	r.Get("/api/v1/update-notice/{slug}", s.handleUpdateNotice)
}

// handleUpdateNotice answers an app's page: {shown, reason} plus, when shown,
// the newer release and where to update it (a path under Core).
// Like /ask/button any page may ask with credentials: the Lax session cookie
// only travels from the box's own (same-site) addresses, and only admins hear more
// than shown=false.
func (s *Server) handleUpdateNotice(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Origin")
	if origin := r.Header.Get("Origin"); origin != "" && len(r.Header.Values("Origin")) == 1 {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
	}
	u := s.sessionUser(r)
	switch {
	case u == nil || u.Disabled:
		writeJSON(w, 200, map[string]any{"shown": false, "reason": "signed_out"})
		return
	case u.Role != "admin":
		writeJSON(w, 200, map[string]any{"shown": false, "reason": "not_admin"})
		return
	}
	slug := chi.URLParam(r, "slug")
	upd := s.appUpdateFor(r.Context(), slug, false)
	if upd == nil {
		writeJSON(w, 200, map[string]any{"shown": false, "reason": "up_to_date"})
		return
	}
	writeJSON(w, 200, map[string]any{"shown": true, "update": upd, "path": "/apps/" + slug + "?update=1"})
}
