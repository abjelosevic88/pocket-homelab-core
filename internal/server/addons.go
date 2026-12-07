package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/abjelosevic88/pocket-homelab-core/internal/installer"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
)

// App add-ons on demand: an app switches on (or off) an optional part of its stack that Core declared
// for it (installer/options.go: Pocket Photos' bundled Immich), with its own token. The installer
// agent does the work in the background (installer/addon.go; a Pocket Box's agent answers the same).
//
//	POST /api/v1/apps/self/addons/{name} {"enable": true|false} → 202 {"addon","state","message"}
//	GET  /api/v1/apps/self/addons/{name}                         → 200 {"addon","state","message"}
//
// state: installing | removing | ready | absent | failed. An add-on Core doesn't declare for the app
// answers 404 with "addon" set (a Core without these routes answers a plain 404).

func (s *Server) addonCaller(w http.ResponseWriter, r *http.Request) (*store.App, installer.Addon, bool) {
	caller := principalFrom(r.Context())
	if caller == nil || caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return nil, installer.Addon{}, false
	}
	name := chi.URLParam(r, "name")
	d, ok := installer.AddonFor(caller.App.Slug, name)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": caller.App.Name + " has no add-on " + name, "addon": name, "state": "absent",
			"message": "Pocket Core has no add-on " + name + " for " + caller.App.Name})
		return nil, installer.Addon{}, false
	}
	return caller.App, d, true
}

// addonErr answers with the error and the add-on's shape, so an app reads one kind of answer.
func addonErr(w http.ResponseWriter, status int, addon, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "addon": addon, "state": "failed", "message": msg})
}

func (s *Server) addonAgentErr(w http.ResponseWriter, addon string, err error) {
	var ie *installer.Error
	if errors.As(err, &ie) {
		addonErr(w, ie.Status, addon, ie.Msg)
		return
	}
	addonErr(w, http.StatusBadGateway, addon, err.Error())
}

func (s *Server) handleSelfAddonStatus(w http.ResponseWriter, r *http.Request) {
	a, d, ok := s.addonCaller(w, r)
	if !ok {
		return
	}
	if s.inst == nil {
		addonErr(w, http.StatusConflict, d.Name, "this server has no installer agent, so add-ons are switched by hand")
		return
	}
	st, err := s.inst.AddonStatus(r.Context(), a.Slug, d.Name, d.Profile, a.URL)
	if err != nil {
		s.addonAgentErr(w, d.Name, err)
		return
	}
	st.Addon = d.Name
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSelfAddonSwitch(w http.ResponseWriter, r *http.Request) {
	a, d, ok := s.addonCaller(w, r)
	if !ok {
		return
	}
	var in struct {
		Enable *bool `json:"enable"`
	}
	if err := decode(r, &in); err != nil || in.Enable == nil {
		addonErr(w, http.StatusBadRequest, d.Name, `body is {"enable": true|false}`)
		return
	}
	if why := s.installerState(r.Context()); why != "" {
		addonErr(w, http.StatusConflict, d.Name, "add-ons can't be switched from here: installs are "+why)
		return
	}
	if s.jobRunningFor(a.Slug) {
		addonErr(w, http.StatusConflict, d.Name, "something else is being done to "+a.Name+" right now")
		return
	}
	req := installer.AddonRequest{Slug: a.Slug, Addon: d.Name, Enable: *in.Enable, Profile: d.Profile, URL: a.URL}
	if req.Enable {
		req.Env = d.Env
	}
	// The app is recreated on the way: no "app down" event meanwhile.
	s.removing.Store(a.Slug, true)
	st, err := s.inst.Addon(r.Context(), req)
	if err != nil {
		s.removing.Delete(a.Slug)
		s.addonAgentErr(w, d.Name, err)
		return
	}
	st.Addon = d.Name
	s.log.Info("app add-on switch started", "slug", a.Slug, "addon", d.Name, "enable", req.Enable)
	go s.followAddon(a, d)
	writeJSON(w, http.StatusAccepted, st)
}

// followAddon waits for the switch to end, then lets health checks report the app again.
func (s *Server) followAddon(a *store.App, d installer.Addon) {
	defer s.removing.Delete(a.Slug)
	ctx, cancel := context.WithTimeout(s.ctx, 25*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		st, err := s.inst.AddonStatus(ctx, a.Slug, d.Name, d.Profile, a.URL)
		if err != nil {
			s.log.Warn("app add-on", "slug", a.Slug, "addon", d.Name, "err", err)
			return
		}
		if st.State != "installing" && st.State != "removing" {
			s.log.Info("app add-on switched", "slug", a.Slug, "addon", d.Name, "state", st.State, "message", st.Message)
			return
		}
	}
}

// handleAppAddons is the admin's view of an app's add-ons (its page in Core): each declared one and
// where it stands. Empty when the app has none or there is no installer agent.
func (s *Server) handleAppAddons(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, err := s.store.GetAppBySlug(ctx, chi.URLParam(r, "slug"))
	if err != nil {
		s.fail(w, err, "get app")
		return
	}
	out := []map[string]string{}
	for _, d := range installer.AddonsFor(a.Slug) {
		item := map[string]string{"addon": d.Name, "label": d.Label, "state": "", "message": ""}
		if s.inst != nil {
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			st, err := s.inst.AddonStatus(c, a.Slug, d.Name, d.Profile, a.URL)
			cancel()
			if err == nil {
				item["state"], item["message"] = st.State, st.Message
			} else {
				item["message"] = err.Error()
			}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"addons": out})
}
