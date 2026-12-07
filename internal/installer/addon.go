package installer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Add-ons on demand (options.go): an app asks Core to switch on (or off) an optional part of its
// stack, Core asks the agent. The agent finds the app's folder the way restart does, edits its .env
// (COMPOSE_PROFILES plus the add-on's lines) and runs `docker compose up -d`, which re-reads .env
// (a restart wouldn't). Switching off also removes the profile's containers; their volumes and
// folders are never deleted. Pocket Box's agent answers the same two calls.
//
//	POST /v1/addon {"slug","addon","enable","profile","env","url"} → 202 {"addon","state","message"}
//	GET  /v1/addon?slug=&addon=[&profile=&url=]                     → 200 {"addon","state","message"}

const addonsFile = ".pocket-addons.json" // in the app's folder: the last answer per add-on

var (
	profileRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,40}$`)
	envKeyRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,80}$`)
)

type savedAddon struct {
	AddonState
	At time.Time `json:"at"`
}

func (a *Agent) addonRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/addon", func(w http.ResponseWriter, r *http.Request) {
		var req AddonRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil || !slugOK(req.Slug) || !slugOK(req.Addon) {
			writeErr(w, http.StatusBadRequest, "slug and addon are required")
			return
		}
		if req.Profile == "" {
			if d, ok := AddonFor(req.Slug, req.Addon); ok {
				req.Profile, req.Env = d.Profile, d.Env
			}
		}
		if !profileRe.MatchString(req.Profile) {
			writeErr(w, http.StatusBadRequest, "profile is required")
			return
		}
		for k, v := range req.Env {
			if !envKeyRe.MatchString(k) || k == "COMPOSE_PROFILES" || strings.ContainsAny(v, "\r\n") {
				writeErr(w, http.StatusBadRequest, "env has a key or value that can't go into .env: "+k)
				return
			}
		}
		if a.cfg.protected(req.Slug) {
			writeErr(w, http.StatusForbidden, req.Slug+" is not changed from here")
			return
		}
		t, err := a.target(r.Context(), req.Slug, req.URL)
		if err == nil && t.loc == nil {
			err = fmt.Errorf("%s was not installed into its own folder under %s, so its add-ons are switched by hand (COMPOSE_PROFILES in its .env)", displayName(req.Slug), a.cfg.AppsDir)
		}
		if err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		st := AddonState{Addon: req.Addon, State: "installing", Message: "Switching on " + req.Addon}
		kind := "addon-on"
		if !req.Enable {
			st.State, st.Message, kind = "removing", "Switching off "+req.Addon, "addon-off"
		}
		// Saved before the job starts (a quick failure must not be overwritten); put back if it can't.
		prev, had := a.savedAddons(t.loc.wd)[req.Addon]
		a.saveAddon(t.loc.wd, st)
		_, status, err := a.launch(kind, req.Slug, true, func(ctx context.Context, j *Job) error {
			err := a.switchAddon(ctx, j, t, req)
			done := AddonState{Addon: req.Addon, State: "ready", Message: req.Addon + " is on"}
			switch {
			case err != nil:
				done.State, done.Message = "failed", err.Error()
			case !req.Enable:
				done.State, done.Message = "absent", req.Addon+" is off"
			}
			a.saveAddon(t.loc.wd, done)
			return err
		})
		if err != nil {
			if had {
				a.saveAddon(t.loc.wd, prev.AddonState)
			} else {
				a.forgetAddon(t.loc.wd, req.Addon)
			}
			writeErr(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, st)
	})
	mux.HandleFunc("GET /v1/addon", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		slug, name, profile := q.Get("slug"), q.Get("addon"), q.Get("profile")
		if !slugOK(slug) || !slugOK(name) {
			writeErr(w, http.StatusBadRequest, "slug and addon are required")
			return
		}
		if profile == "" {
			if d, ok := AddonFor(slug, name); ok {
				profile = d.Profile
			}
		}
		if !profileRe.MatchString(profile) {
			writeErr(w, http.StatusBadRequest, "profile is required")
			return
		}
		t, err := a.target(r.Context(), slug, q.Get("url"))
		if err == nil && t.loc == nil {
			err = fmt.Errorf("%s was not installed into its own folder under %s", displayName(slug), a.cfg.AppsDir)
		}
		if err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, a.addonState(r.Context(), slug, name, profile, t.loc))
	})
}

// switchAddon does the work of one POST /v1/addon.
func (a *Agent) switchAddon(ctx context.Context, j *Job, t *opsTarget, req AddonRequest) error {
	wd := t.loc.wd
	env := envPathIn(wd)
	list := strings.Join(envProfiles(env), ",")
	args := t.loc.composeArgs()
	if req.Enable {
		kv := map[string]string{"COMPOSE_PROFILES": profiles(list, req.Profile, "")}
		for k, v := range req.Env {
			kv[k] = v
		}
		if err := envFileSet(env, kv, a.cfg.FilesOwner); err != nil {
			return err
		}
		a.logf(j, "Switched on the %s profile in %s", req.Profile, env)
		a.logf(j, "Downloading what %s needs", req.Addon)
		if err := a.pull(ctx, j, wd, append(slices.Clone(args), "pull", "--quiet")...); err != nil {
			return err
		}
		a.logf(j, "Starting it")
		if _, err := a.dk.run(ctx, wd, append(slices.Clone(args), "up", "-d")...); err != nil {
			return explainDocker(err)
		}
	} else {
		if err := envFileSet(env, map[string]string{"COMPOSE_PROFILES": profiles(list, "", req.Profile)}, a.cfg.FilesOwner); err != nil {
			return err
		}
		a.logf(j, "Switched off the %s profile in %s", req.Profile, env)
		// Containers of a profile that is off aren't orphans to compose: remove them by name (their
		// volumes and folders stay).
		if svcs := profileServices(composeFiles(t.loc), req.Profile); len(svcs) > 0 {
			a.logf(j, "Stopping %s", strings.Join(svcs, ", "))
			rm := append(append(slices.Clone(args), "--profile", req.Profile, "rm", "--stop", "--force"), svcs...)
			if _, err := a.dk.run(ctx, wd, rm...); err != nil {
				return err
			}
		}
		if _, err := a.dk.run(ctx, wd, append(slices.Clone(args), "up", "-d", "--remove-orphans")...); err != nil {
			return explainDocker(err)
		}
	}
	if t.port > 0 {
		a.logf(j, "Waiting for %s to answer", displayName(req.Slug))
		if err := a.waitHealthy(ctx, t.port); err != nil {
			return err
		}
	}
	a.logf(j, "Done")
	return nil
}

// addonState says where an add-on stands: a switch on its way, the last one that failed, else what
// the folder shows (the profile in .env, its containers running).
func (a *Agent) addonState(ctx context.Context, slug, name, profile string, loc *located) AddonState {
	saved, _ := a.savedAddons(loc.wd)[name]
	busy := false
	a.mu.Lock()
	for _, j := range a.jobs {
		if j.Slug == slug && j.State == "running" && strings.HasPrefix(j.Kind, "addon-") {
			busy = true
		}
	}
	a.mu.Unlock()
	switch {
	case busy && (saved.State == "installing" || saved.State == "removing"):
		return saved.AddonState
	case saved.State == "failed" && time.Since(saved.At) < 15*time.Minute:
		return saved.AddonState // then what the folder shows (it may have come up after all)
	}
	on := slices.Contains(envProfiles(envPathIn(loc.wd)), profile)
	if !on {
		return AddonState{Addon: name, State: "absent", Message: name + " is off"}
	}
	svcs := profileServices(composeFiles(loc), profile)
	cs, err := a.dk.containers(ctx)
	if err != nil {
		return AddonState{Addon: name, State: "failed", Message: err.Error()}
	}
	up := 0
	for _, c := range cs {
		if p, _, _ := c.project(); p == loc.proj && c.Running && slices.Contains(svcs, c.Labels["com.docker.compose.service"]) {
			up++
		}
	}
	switch {
	case up >= len(svcs):
		return AddonState{Addon: name, State: "ready", Message: name + " is on"}
	case saved.State == "installing" || saved.State == "removing":
		return AddonState{Addon: name, State: "failed", Message: "the switch was cut off (the installer restarted); ask again"}
	}
	return AddonState{Addon: name, State: "failed", Message: fmt.Sprintf("%s is on, but only %d of its %d containers run", name, up, len(svcs))}
}

func (a *Agent) savedAddons(dir string) map[string]savedAddon {
	out := map[string]savedAddon{}
	readJSON(filepath.Join(dir, addonsFile), &out)
	return out
}

func (a *Agent) saveAddon(dir string, st AddonState) {
	all := a.savedAddons(dir)
	all[st.Addon] = savedAddon{AddonState: st, At: time.Now().UTC()}
	path := filepath.Join(dir, addonsFile)
	if err := writeJSONFile(path, all, 0o644); err != nil {
		a.log.Warn("saving add-on state", "dir", dir, "err", err)
		return
	}
	a.cfg.FilesOwner.chown(path)
}

func (a *Agent) forgetAddon(dir, name string) {
	all := a.savedAddons(dir)
	delete(all, name)
	_ = writeJSONFile(filepath.Join(dir, addonsFile), all, 0o644)
}

// composeFiles are the files the app's project was started from (its folder's docker-compose.yml
// when the labels don't say).
func composeFiles(l *located) []string {
	if len(l.files) > 0 {
		return l.files
	}
	return []string{filepath.Join(l.wd, "docker-compose.yml")}
}

// profileServices lists the services of the compose files that belong to the profile.
func profileServices(files []string, profile string) []string {
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var doc yaml.Node
		if yaml.Unmarshal(b, &doc) != nil || len(doc.Content) == 0 {
			continue
		}
		svcs := mapGet(doc.Content[0], "services")
		if svcs == nil || svcs.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(svcs.Content); i += 2 {
			ps := mapGet(svcs.Content[i+1], "profiles")
			if ps == nil || ps.Kind != yaml.SequenceNode {
				continue
			}
			for _, p := range ps.Content {
				if p.Value == profile && !slices.Contains(out, svcs.Content[i].Value) {
					out = append(out, svcs.Content[i].Value)
				}
			}
		}
	}
	return out
}
