package server

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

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

// newestReleases keeps the newest release of every app (installer catalog + signed
// binaries) so an app's page hears about an update in milliseconds: asking the
// installer agent takes about half a second. Fresh for 5 minutes; an older list is
// answered at once and refreshed in the background. The app's own version is always
// read live, so an app that was just updated stops being offered the update right away.
type newestReleases struct {
	mu         sync.Mutex
	at         time.Time
	rels       map[string]newestRelease
	refreshing bool
}

type newestRelease struct {
	version, note string
	updatable     bool
}

const newestFresh = 5 * time.Minute

func (s *Server) newestRelease(ctx context.Context, slug string) (newestRelease, bool) {
	c := &s.newest
	c.mu.Lock()
	rels, age := c.rels, time.Since(c.at)
	if rels != nil && age >= newestFresh && !c.refreshing {
		c.refreshing = true
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			s.loadNewestReleases(ctx)
		}()
	}
	c.mu.Unlock()
	if rels == nil {
		rels = s.loadNewestReleases(ctx)
	}
	r, ok := rels[slug]
	return r, ok
}

// loadNewestReleases reads the catalog and keeps it.
func (s *Server) loadNewestReleases(ctx context.Context) map[string]newestRelease {
	out := map[string]newestRelease{}
	installerOn := s.inst != nil && s.installerState(ctx) == ""
	covered := map[string]bool{}
	if installerOn {
		if rels, err := s.inst.Catalog(ctx, false); err == nil {
			for _, rel := range rels {
				covered[rel.Slug] = true
				out[rel.Slug] = newestRelease{version: rel.Version, note: rel.UpdateNote, updatable: rel.Updatable}
			}
		}
	}
	for _, rel := range s.binaryReleases(ctx, false, covered) {
		out[rel.Slug] = newestRelease{version: rel.Version, note: rel.UpdateNote, updatable: rel.Updatable && installerOn}
	}
	c := &s.newest
	c.mu.Lock()
	c.rels, c.at, c.refreshing = out, time.Now(), false
	c.mu.Unlock()
	return out
}

// keepNewestReleases reads the list shortly after start and every few minutes, so
// no app's page waits for the installer agent.
func (s *Server) keepNewestReleases(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(20 * time.Second):
	}
	t := time.NewTicker(newestFresh - 30*time.Second)
	defer t.Stop()
	for {
		rctx, cancel := context.WithTimeout(ctx, time.Minute)
		s.loadNewestReleases(rctx)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// forgetNewestReleases drops the kept list (after an install or update changed what can be updated).
func (s *Server) forgetNewestReleases() {
	s.newest.mu.Lock()
	s.newest.at = time.Time{}
	s.newest.mu.Unlock()
}

// appUpdateFor finds a newer release of the app registered as slug. nil = none known.
func (s *Server) appUpdateFor(ctx context.Context, slug string) *appUpdate {
	if slug == "" || slug == "core" {
		return nil
	}
	a, err := s.store.GetAppBySlug(ctx, slug)
	if err != nil || a == nil || a.Version == "" {
		return nil
	}
	rel, ok := s.newestRelease(ctx, slug)
	if !ok {
		return nil
	}
	return newerRelease(a.Name, a.Version, rel.version, rel.updatable, rel.note, slug)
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
	upd := s.appUpdateFor(r.Context(), slug)
	if upd == nil {
		writeJSON(w, 200, map[string]any{"shown": false, "reason": "up_to_date"})
		return
	}
	writeJSON(w, 200, map[string]any{"shown": true, "update": upd, "path": "/apps/" + slug + "?update=1"})
}
