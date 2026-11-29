package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/go-chi/chi/v5"
)

// Cross-app links (docs/refs.md). Apps say what one of their items points to
// (PUT /api/v1/refs) and ask what points to one of theirs (GET
// /api/v1/refs/backlinks); people see both for any item (GET /api/v1/me/refs);
// /go/{app}/{kind}/{id} opens an item from its pocket:// address.

const (
	maxRefsPerItem = 200
	maxBacklinks   = 100
)

// refApp is what turning addresses into web addresses needs about one app.
type refApp struct {
	id                       int64
	slug, name, icon, public string
	entities                 []coreSDK.Entity
}

// refApps reads every registered app's public address and entities once per request.
func (s *Server) refApps(ctx context.Context) map[string]*refApp {
	out := map[string]*refApp{}
	apps, err := s.store.ListApps(ctx)
	if err != nil {
		return out
	}
	for i := range apps {
		a := &apps[i]
		var m struct {
			Entities []coreSDK.Entity `json:"entities"`
		}
		_ = json.Unmarshal(a.Manifest, &m)
		public := strings.TrimRight(a.EffectivePublicURL(), "/")
		icon := a.Icon
		if icon != "" && !strings.HasPrefix(icon, "http://") && !strings.HasPrefix(icon, "https://") {
			icon = public + "/" + strings.TrimLeft(icon, "/")
		}
		out[a.Slug] = &refApp{id: a.ID, slug: a.Slug, name: a.Name, icon: icon, public: public, entities: cleanEntities(m.Entities)}
	}
	return out
}

// cleanEntities keeps entities with a kind and a path holding {id} once
// (and no {_}); other addresses (Also) are kept when they hold {id} once too.
func cleanEntities(in []coreSDK.Entity) []coreSDK.Entity {
	var out []coreSDK.Entity
	ok := func(p string) bool {
		return strings.HasPrefix(p, "/") && strings.Count(p, "{id}") == 1 && len(p) <= 200
	}
	for _, e := range in {
		e.Kind = strings.ToLower(strings.TrimSpace(e.Kind))
		if e.Kind == "" || len(e.Kind) > 40 || !ok(e.Path) || strings.Contains(e.Path, "{_}") {
			continue
		}
		var also []string
		for _, a := range e.Also {
			if ok(a) && len(also) < 4 {
				also = append(also, a)
			}
		}
		e.Also = also
		out = append(out, e)
	}
	return out
}

// matchEntityPath reads the id out of an address (path below the app's own
// prefix, and the query) when it fits a path template: {id} is the id, {_}
// any one path part or query value; query keys may come in any order and
// other keys are ignored.
func matchEntityPath(tmpl, path string, query url.Values) (string, bool) {
	tp, tq, _ := strings.Cut(tmpl, "?")
	id := ""
	tparts, parts := strings.Split(tp, "/"), strings.Split(path, "/")
	if len(tparts) != len(parts) {
		return "", false
	}
	for i, t := range tparts {
		p := parts[i]
		switch {
		case t == "{id}":
			if p == "" {
				return "", false
			}
			v, err := url.PathUnescape(p)
			if err != nil {
				return "", false
			}
			id = v
		case t == "{_}":
			if p == "" {
				return "", false
			}
		case strings.Contains(t, "{id}"): // a prefix or suffix around the id in one part
			before, after, _ := strings.Cut(t, "{id}")
			if len(p) <= len(before)+len(after) || !strings.HasPrefix(p, before) || !strings.HasSuffix(p, after) {
				return "", false
			}
			v, err := url.PathUnescape(p[len(before) : len(p)-len(after)])
			if err != nil {
				return "", false
			}
			id = v
		case t != p:
			return "", false
		}
	}
	if tq != "" {
		for _, kv := range strings.Split(tq, "&") {
			k, want, _ := strings.Cut(kv, "=")
			got := query.Get(k)
			switch {
			case got == "":
				return "", false
			case want == "{id}":
				id = got
			case want == "{_}":
			case got != want:
				return "", false
			}
		}
	}
	return id, id != "" && len(id) <= 200 && !strings.ContainsAny(id, "\x00\n\r")
}

func (a *refApp) entity(kind string) *coreSDK.Entity {
	for i := range a.entities {
		if a.entities[i].Kind == kind {
			return &a.entities[i]
		}
	}
	return nil
}

// webURL is where a browser opens an item; the app's home when its kind has no path.
func (a *refApp) webURL(r coreSDK.Ref) string {
	if e := a.entity(r.Kind); e != nil {
		return a.public + strings.Replace(e.Path, "{id}", url.PathEscape(r.ID), 1)
	}
	return a.public + "/"
}

// fromWeb turns a web address of an item in a registered app into its ref.
func fromWeb(apps map[string]*refApp, raw string) (coreSDK.Ref, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return coreSDK.Ref{}, false
	}
	for _, a := range apps {
		base, err := url.Parse(a.public)
		if err != nil || !strings.EqualFold(base.Host, u.Host) || len(a.entities) == 0 {
			continue
		}
		prefix := strings.TrimRight(base.Path, "/")
		path := u.EscapedPath()
		if prefix != "" {
			if !strings.HasPrefix(path, prefix+"/") {
				continue
			}
			path = strings.TrimPrefix(path, prefix)
		}
		query := u.Query()
		for _, e := range a.entities {
			for _, tmpl := range append([]string{e.Path}, e.Also...) {
				if id, ok := matchEntityPath(tmpl, path, query); ok {
					return coreSDK.Ref{App: a.slug, Kind: e.Kind, ID: id}, true
				}
			}
		}
	}
	return coreSDK.Ref{}, false
}

// normalizeRef turns one address an app sent into a pocket:// one ("" = not an item).
func normalizeRef(apps map[string]*refApp, raw string) string {
	raw = strings.TrimSpace(raw)
	if r, ok := coreSDK.ParseURI(raw); ok {
		return r.String()
	}
	if r, ok := fromWeb(apps, raw); ok {
		return r.String()
	}
	return ""
}

func (s *Server) refsRoutes(r chi.Router) {
	// for apps, with the app token
	r.Put("/refs", s.handlePutRefs)
	r.Delete("/refs", s.handleDropRefs)
	r.Get("/refs/backlinks", s.handleBacklinks)
}

// handlePutRefs replaces what one of the calling app's items points to.
//
//	PUT /api/v1/refs {"user": "a@b.c", "from": {"uri": "pocket://notes/note/12", "title": "…", "url": ""}, "to": ["pocket://tasks/task/7", "https://money…/tx/9"]}
func (s *Server) handlePutRefs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	var in struct {
		User string          `json:"user"`
		From coreSDK.RefFrom `json:"from"`
		To   []string        `json:"to"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	from, ok := coreSDK.ParseURI(in.From.URI)
	if !ok || from.App != caller.App.Slug {
		writeErr(w, http.StatusBadRequest, "from.uri must be one of your own pocket:// addresses")
		return
	}
	if len(in.To) > maxRefsPerItem*2 {
		writeErr(w, http.StatusBadRequest, "too many links")
		return
	}
	u, err := s.linkPerson(ctx, in.User)
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown person")
		return
	}
	apps := s.refApps(ctx)
	self := from.String()
	seen := map[string]bool{}
	kept := []string{}
	for _, t := range in.To {
		n := normalizeRef(apps, t)
		if n == "" || n == self || seen[n] {
			continue
		}
		seen[n] = true
		kept = append(kept, n)
		if len(kept) == maxRefsPerItem {
			break
		}
	}
	title := oneLineCut(in.From.Title, 300)
	link := strings.TrimSpace(in.From.URL)
	if len(link) > 500 || (link != "" && !strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://")) {
		link = ""
	}
	if err := s.store.SetRefs(ctx, u.ID, self, caller.App.Slug, title, link, kept); err != nil {
		s.fail(w, err, "save links")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"to": kept})
}

// handleDropRefs forgets one of the calling app's items (it was deleted).
func (s *Server) handleDropRefs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	ref, ok := coreSDK.ParseURI(r.URL.Query().Get("uri"))
	if !ok || ref.App != caller.App.Slug {
		writeErr(w, http.StatusBadRequest, "uri must be one of your own pocket:// addresses")
		return
	}
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "unknown person")
		return
	}
	if err := s.store.DropRefs(ctx, u.ID, ref.String()); err != nil {
		s.fail(w, err, "drop links")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBacklinks lists what points to one of the calling app's items.
func (s *Server) handleBacklinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	ref, ok := coreSDK.ParseURI(r.URL.Query().Get("uri"))
	if !ok || ref.App != caller.App.Slug {
		writeErr(w, http.StatusBadRequest, "uri must be one of your own pocket:// addresses")
		return
	}
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeJSON(w, http.StatusOK, []coreSDK.Backlink{})
		return
	}
	out, err := s.backlinks(ctx, u, ref.String())
	if err != nil {
		s.fail(w, err, "backlinks")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) backlinks(ctx context.Context, u *store.User, uri string) ([]coreSDK.Backlink, error) {
	rows, err := s.store.Backlinks(ctx, u.ID, uri, maxBacklinks)
	if err != nil {
		return nil, err
	}
	apps := s.refApps(ctx)
	out := []coreSDK.Backlink{}
	for _, row := range rows {
		ref, ok := coreSDK.ParseURI(row.FromURI)
		if !ok {
			continue
		}
		b := coreSDK.Backlink{URI: row.FromURI, App: ref.App, AppName: ref.App, Kind: ref.Kind, Title: row.FromTitle, UpdatedAt: row.UpdatedAt}
		if a := apps[ref.App]; a != nil && s.appAdmits(ctx, a.id, u) {
			b.AppName, b.Icon = a.name, a.icon
			if e := a.entity(ref.Kind); e != nil {
				b.KindName = e.Name
			}
			switch {
			case strings.HasPrefix(row.FromURL, "http://") || strings.HasPrefix(row.FromURL, "https://"):
				b.URL = row.FromURL
			case strings.HasPrefix(row.FromURL, "/"):
				b.URL = a.public + row.FromURL
			default:
				b.URL = a.webURL(ref)
			}
		} else {
			continue // the app is gone: nothing to open
		}
		if b.Title == "" {
			b.Title = strings.TrimSpace(b.KindName + " " + ref.ID)
		}
		out = append(out, b)
	}
	return out, nil
}

// handleMyRefs shows a person both directions for any item address.
//
//	GET /api/v1/me/refs?uri=pocket://notes/note/12   (or a web address of an item)
func (s *Server) handleMyRefs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := principalFrom(ctx)
	if p.User == nil {
		writeErr(w, http.StatusForbidden, "people only")
		return
	}
	apps := s.refApps(ctx)
	uri := normalizeRef(apps, r.URL.Query().Get("uri"))
	if uri == "" {
		writeErr(w, http.StatusBadRequest, "uri must be a pocket:// address or the web address of an item in a Pocket app")
		return
	}
	from, err := s.backlinks(ctx, p.User, uri)
	if err != nil {
		s.fail(w, err, "backlinks")
		return
	}
	rows, err := s.store.RefsFrom(ctx, p.User.ID, uri, maxRefsPerItem)
	if err != nil {
		s.fail(w, err, "links")
		return
	}
	to := []map[string]any{}
	for _, row := range rows {
		ref, ok := coreSDK.ParseURI(row.ToURI)
		if !ok {
			continue
		}
		a := apps[ref.App]
		if a != nil && !s.appAdmits(ctx, a.id, p.User) {
			continue
		}
		item := map[string]any{"uri": row.ToURI, "app": ref.App, "kind": ref.Kind, "id": ref.ID, "title": s.store.RefTitle(ctx, p.User.ID, row.ToURI)}
		if a != nil {
			item["app_name"], item["icon"], item["url"] = a.name, a.icon, a.webURL(ref)
		}
		to = append(to, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"uri": uri, "linked_from": from, "links_to": to})
}

// handleGo opens an item from its address: /go/notes/note/12 → the note in
// Pocket Notes. Only registered apps' own addresses: never an open redirect.
func (s *Server) handleGo(w http.ResponseWriter, r *http.Request) {
	ref, ok := coreSDK.ParseURI(coreSDK.URIScheme + chi.URLParam(r, "app") + "/" + chi.URLParam(r, "kind") + "/" + chi.URLParam(r, "id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	a := s.refApps(r.Context())[ref.App]
	if a == nil || a.public == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, a.webURL(ref), http.StatusFound)
}

// oneLineCut folds whitespace and cuts to max runes.
func oneLineCut(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}
