package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/go-chi/chi/v5"
)

// "Attach from Pocket" (docs/attach.md). Any app opens Core's picker over its
// page (pocketApp.pick in /pocket-ask.js); the person, signed in to Core,
// picks a file kept in an app that offers the attach capability (Files,
// Photos, Documents…) and the app gets its address back: pocket://files/file/12,
// a title and a web address. Nothing is copied.
//
// Core reads the source app as the person with a pick token: a pcx_ token
// that lives two minutes, reaches one app with pocket:attach only, and exists
// only in this process. No link switch: it is the person choosing, in Core,
// from their own things.

//go:embed pick.html
var pickHTML []byte

const pickTokenTTL = 2 * time.Minute

type pickToken struct {
	userID int64
	target string
	exp    time.Time
}

// mintPickToken makes a pick token for one person and one app.
func (s *Server) mintPickToken(userID int64, target string) string {
	now := time.Now()
	s.picks.Range(func(k, v any) bool {
		if v.(pickToken).exp.Before(now) {
			s.picks.Delete(k)
		}
		return true
	})
	tok := crypto.Token("pcx_", 32)
	s.picks.Store(crypto.Hash(tok), pickToken{userID: userID, target: target, exp: now.Add(pickTokenTTL)})
	return tok
}

// introspectPickToken answers for a pick token (false = not one of them).
func (s *Server) introspectPickToken(w http.ResponseWriter, r *http.Request, caller *Principal, tok string) bool {
	v, ok := s.picks.Load(crypto.Hash(tok))
	if !ok {
		return false
	}
	t := v.(pickToken)
	inactive := func(reason string) {
		writeJSON(w, http.StatusOK, map[string]any{"active": false, "reason": reason})
	}
	if t.exp.Before(time.Now()) {
		s.picks.Delete(crypto.Hash(tok))
		inactive("")
		return true
	}
	if caller.App != nil && caller.App.Slug != t.target {
		inactive("wrong_audience")
		return true
	}
	u, err := s.store.GetUser(r.Context(), t.userID)
	if err != nil || u.Disabled {
		inactive("")
		return true
	}
	targetApp, err := s.store.GetAppBySlug(r.Context(), t.target)
	if err != nil || !s.appAdmits(r.Context(), targetApp.ID, u) {
		inactive(linkNotInAudience)
		return true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active": true, "iss": s.oidc.Issuer, "kind": "delegated", "scope": coreSDK.ScopeAttach, "audience": t.target, "expires_at": store.Stamp(t.exp),
		"user": map[string]any{"id": u.ID, "sub": u.Subject, "auth_revision": u.AuthRevision, "email": u.Email, "name": u.Name, "role": u.Role},
		"app":  map[string]any{"id": 0, "slug": "core", "name": "Pocket Core"},
	})
	return true
}

func (s *Server) pickRoutes(r chi.Router) {
	r.Get("/pick", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		origins := strings.Join(s.appOrigins(r), " ")
		// app icons load from the apps' own addresses; thumbnails come through Core
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src "+origins+" data:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; frame-ancestors "+origins+"; base-uri 'none'; form-action 'none'")
		w.Write(pickHTML)
	})
	r.Route("/api/v1/pick", func(r chi.Router) {
		r.Use(s.pickAuth)
		r.Get("/sources", s.handlePickSources)
		r.Get("/items", s.handlePickItems)
		r.Get("/thumb", s.handlePickThumb)
	})
}

// appOrigins are Core's own and every registered app's web origin: who may frame
// the picker and receive what was picked.
func (s *Server) appOrigins(r *http.Request) []string {
	out := []string{"'self'"}
	apps, _ := s.store.ListApps(r.Context())
	seen := map[string]bool{}
	for _, a := range apps {
		if u, e := url.Parse(a.EffectivePublicURL()); e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && !seen[u.Host] {
			seen[u.Host] = true
			out = append(out, u.Scheme+"://"+u.Host)
		}
	}
	return out
}

func (s *Server) pickAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		u := s.sessionUser(r)
		if u == nil || u.Disabled {
			writeErr(w, http.StatusUnauthorized, "Sign in to Pocket Core to pick from your apps.")
			return
		}
		next.ServeHTTP(w, r.WithContext(withPickUser(r.Context(), u)))
	})
}

// handlePickSources lists the apps the person can pick from, and the origins
// the picker may hand a choice to.
func (s *Server) handlePickSources(w http.ResponseWriter, r *http.Request) {
	u := pickUser(r.Context())
	apps := s.refApps(r.Context())
	list, err := s.store.ListApps(r.Context())
	if err != nil {
		s.fail(w, err, "apps")
		return
	}
	type source struct {
		App   string   `json:"app"`
		Name  string   `json:"name"`
		Icon  string   `json:"icon,omitempty"`
		What  string   `json:"what,omitempty"`
		Kinds []string `json:"kinds,omitempty"`
	}
	out := []source{}
	for _, a := range list {
		if !s.appAdmits(r.Context(), a.ID, u) {
			continue
		}
		var m Manifest
		if json.Unmarshal(a.Manifest, &m) != nil || m.Attach == nil {
			continue
		}
		ra := apps[a.Slug]
		if ra == nil {
			continue
		}
		out = append(out, source{App: a.Slug, Name: a.Name, Icon: ra.icon, What: m.Attach.What, Kinds: m.Attach.Kinds})
	}
	// Files, Photos, Documents first: what people attach most
	rank := map[string]int{"files": 0, "photos": 1, "documents": 2}
	sort.SliceStable(out, func(i, j int) bool {
		ri, ok := rank[out[i].App]
		if !ok {
			ri = 9
		}
		rj, ok := rank[out[j].App]
		if !ok {
			rj = 9
		}
		return ri < rj
	})
	origins := s.appOrigins(r)[1:]
	if base, err := url.Parse(s.cfg.BaseURL); err == nil && base.Host != "" {
		origins = append(origins, base.Scheme+"://"+base.Host)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": out, "origins": origins})
}

// pickTarget finds an app the person may pick from, and its API address.
func (s *Server) pickTarget(w http.ResponseWriter, r *http.Request) (*store.App, *url.URL) {
	u := pickUser(r.Context())
	slug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("app")))
	a, err := s.store.GetAppBySlug(r.Context(), slug)
	if err == nil && s.appAdmits(r.Context(), a.ID, u) {
		var m Manifest
		if json.Unmarshal(a.Manifest, &m) == nil && m.Attach != nil {
			if base, err := url.Parse(a.URL); err == nil && base.Host != "" && base.User == nil && (base.Scheme == "http" || base.Scheme == "https") {
				return a, base
			}
		}
	}
	writeErr(w, http.StatusNotFound, "that app has nothing to pick from")
	return nil, nil
}

// handlePickItems lists one app's files for the person, with their addresses.
//
//	GET /api/v1/pick/items?app=files&q=&kind=&accept=image/*&cursor=
func (s *Server) handlePickItems(w http.ResponseWriter, r *http.Request) {
	u := pickUser(r.Context())
	a, base := s.pickTarget(w, r)
	if a == nil {
		return
	}
	q := url.Values{"limit": {"40"}}
	for _, k := range []string{"q", "kind", "accept", "cursor"} {
		if v := strings.TrimSpace(r.URL.Query().Get(k)); v != "" && len(v) <= 300 {
			q.Set(k, v)
		}
	}
	target := strings.TrimRight(base.String(), "/") + coreSDK.AttachPath + "?" + q.Encode()
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+s.mintPickToken(u.ID, a.Slug))
	req.Header.Set("Accept", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, a.Name+" did not answer")
		return
	}
	defer res.Body.Close()
	var got coreSDK.AttachResults
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&got) != nil {
		writeErr(w, http.StatusBadGateway, a.Name+" could not list your files")
		return
	}
	public := strings.TrimRight(a.EffectivePublicURL(), "/")
	type item struct {
		coreSDK.AttachItem
		URI      string `json:"uri"`
		App      string `json:"app"`
		AppName  string `json:"app_name"`
		ThumbURL string `json:"thumb_url,omitempty"`
	}
	out := []item{}
	for _, it := range got.Items {
		if it.ID == "" || it.Title == "" {
			continue
		}
		kind := it.Kind
		if kind == "" {
			kind = "file"
		}
		ref, ok := coreSDK.ParseURI(coreSDK.URI(a.Slug, kind, it.ID))
		if !ok {
			continue
		}
		x := item{AttachItem: it, URI: ref.String(), App: a.Slug, AppName: a.Name}
		x.Kind = kind
		switch {
		case strings.HasPrefix(it.URL, "https://") || strings.HasPrefix(it.URL, "http://"):
		case strings.HasPrefix(it.URL, "/"):
			x.URL = public + it.URL
		default:
			x.URL = public + "/"
		}
		if it.Thumb {
			x.ThumbURL = "/api/v1/pick/thumb?" + url.Values{"app": {a.Slug}, "id": {it.ID}}.Encode()
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "next": got.Next})
}

// handlePickThumb passes on a small picture of one file (images only, ≤ 2 MB).
func (s *Server) handlePickThumb(w http.ResponseWriter, r *http.Request) {
	u := pickUser(r.Context())
	a, base := s.pickTarget(w, r)
	if a == nil {
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" || len(id) > 120 || strings.ContainsAny(id, "/?#%\\") {
		http.NotFound(w, r)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(base.String(), "/")+coreSDK.AttachPath+"/"+url.PathEscape(id)+"/thumb", nil)
	req.Header.Set("Authorization", "Bearer "+s.mintPickToken(u.ID, a.Slug))
	res, err := s.http.Do(req)
	if err != nil {
		http.Error(w, "no picture", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]))
	if res.StatusCode != http.StatusOK || !(ct == "image/jpeg" || ct == "image/png" || ct == "image/webp" || ct == "image/gif" || ct == "image/avif") {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20+1))
	if err != nil || len(body) > 2<<20 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Write(body)
}

type pickUserKey struct{}

func withPickUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, pickUserKey{}, u)
}

func pickUser(ctx context.Context) *store.User {
	u, _ := ctx.Value(pickUserKey{}).(*store.User)
	return u
}
