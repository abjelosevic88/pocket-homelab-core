package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Install options and add-ons: the few choices an app's install offers (Pocket Photos: where the
// photos live) and the optional parts an app may switch on later (Photos' bundled Immich). Core
// declares them here, per slug, so Core (the wizard, the app-token routes) and the agent (BuildPlan,
// the add-on op) read the same list. An option lands in the app's .env as KEY=value and picks the
// compose profiles the app starts with; an add-on is one compose profile plus the .env lines it needs.

// InstallOption is one question the install asks.
type InstallOption struct {
	Key     string         `json:"key"` // the .env key: LIBRARY_DRIVER
	Label   string         `json:"label"`
	Help    string         `json:"help,omitempty"`
	Default string         `json:"default"`
	Choices []OptionChoice `json:"choices"`
}

// OptionChoice is one answer. Profiles are the compose profiles the app starts with when it is picked
// (COMPOSE_PROFILES, replacing what the release's sample .env says).
type OptionChoice struct {
	Value    string   `json:"value"`
	Label    string   `json:"label"`
	Text     string   `json:"text"`
	Facts    []string `json:"facts,omitempty"`
	Profiles []string `json:"profiles"`
}

// Addon is an optional part of an app's stack that the app can ask Core to switch on or off.
type Addon struct {
	Name    string            `json:"name"`
	Label   string            `json:"label"`
	Profile string            `json:"profile"`
	Env     map[string]string `json:"env,omitempty"` // written to .env when it is switched on
}

// AddonState is where an add-on stands (the agent op's and the app-token route's answer).
type AddonState struct {
	Addon   string `json:"addon,omitempty"`
	State   string `json:"state"` // installing | removing | ready | absent | failed
	Message string `json:"message"`
}

// AddonRequest asks the agent to switch an app's add-on on or off. Pocket Box's agent answers the
// same shape.
type AddonRequest struct {
	Slug    string            `json:"slug"`
	Addon   string            `json:"addon"`
	Enable  bool              `json:"enable"`
	Profile string            `json:"profile"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"` // where Core reaches the app (finds its container)
}

var appOptions = map[string][]InstallOption{
	"photos": {{
		Key:     "LIBRARY_DRIVER",
		Label:   "Where your photos live",
		Help:    "You can switch later in Photos → Settings → Library; your photos are moved, nothing is lost.",
		Default: "native",
		Choices: []OptionChoice{
			{Value: "native", Label: "Pocket library",
				Text:     "Built in, no extra containers. Phones back up through the Pocket Photos app or WebDAV (PhotoSync, FolderSync). Smart search and faces come later with an optional ML add-on.",
				Facts:    []string{"No extra containers", "Light on memory"},
				Profiles: []string{}},
			{Value: "immich-bundled", Label: "Immich, installed with Photos",
				Text:     "4 extra containers (more memory). Immich's face recognition, smart search and phone app.",
				Facts:    []string{"Faces and smart search", "Immich phone app"},
				Profiles: []string{"immich"}},
			{Value: "immich-external", Label: "Immich I already run",
				Text:     "No extra containers. Each person adds their Immich API key in Pocket Core (or the admin enters keys in Photos).",
				Facts:    []string{"No extra containers", "Uses your Immich"},
				Profiles: []string{}},
		},
	}},
}

var appAddons = map[string][]Addon{
	"photos": {{Name: "immich", Label: "Immich", Profile: "immich",
		Env: map[string]string{"IMMICH_URL": "http://immich-server:2283", "IMMICH_BUNDLED": "auto"}}},
}

// OptionsFor is what an app's install asks (nil = nothing).
func OptionsFor(slug string) []InstallOption { return appOptions[slug] }

// AddonsFor lists the add-ons an app may switch on.
func AddonsFor(slug string) []Addon { return appAddons[slug] }

// AddonFor finds one of an app's add-ons.
func AddonFor(slug, name string) (Addon, bool) {
	for _, a := range appAddons[slug] {
		if a.Name == name {
			return a, true
		}
	}
	return Addon{}, false
}

// ResolveOptions checks the answers against what the app declares and returns them in the
// declared order plus the compose profiles they pick. Unanswered options take their default; no
// answers at all = nil (the install does what it always did).
func ResolveOptions(slug string, opts map[string]string) ([]envVar, []string, error) {
	if len(opts) == 0 {
		return nil, nil, nil
	}
	decl := appOptions[slug]
	known := map[string]bool{}
	for _, o := range decl {
		known[o.Key] = true
	}
	for k := range opts {
		if !known[k] {
			return nil, nil, fmt.Errorf("%s has no install option %s", displayName(slug), k)
		}
	}
	var env []envVar
	profiles := []string{}
	for _, o := range decl {
		v, ok := opts[o.Key]
		if !ok || v == "" {
			v = o.Default
		}
		i := slices.IndexFunc(o.Choices, func(c OptionChoice) bool { return c.Value == v })
		if i < 0 {
			vals := make([]string, len(o.Choices))
			for j, c := range o.Choices {
				vals[j] = c.Value
			}
			return nil, nil, fmt.Errorf("%s is one of %s, not %q", o.Key, strings.Join(vals, ", "), v)
		}
		env = append(env, envVar{o.Key, v})
		for _, p := range o.Choices[i].Profiles {
			if !slices.Contains(profiles, p) {
				profiles = append(profiles, p)
			}
		}
	}
	return env, profiles, nil
}

// ---- an app's .env ----

// envFileGet reads one key of a .env file ("" when it isn't set).
func envFileGet(path, key string) string {
	v := ""
	for _, line := range strings.Split(readFile(path), "\n") {
		if k, val, ok := strings.Cut(line, "="); ok && strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export ")) == key {
			v = strings.TrimSpace(val)
		}
	}
	return v
}

// envFileSet changes (or adds) keys in a .env file and keeps every other line as it is. A missing
// file is created (0600).
func envFileSet(path string, kv map[string]string, own owner) error {
	mode := os.FileMode(0o600)
	text := ""
	if fi, err := os.Stat(path); err == nil {
		mode, text = fi.Mode().Perm(), readFile(path)
	} else if !os.IsNotExist(err) {
		return err
	}
	var lines []string
	if t := strings.TrimRight(text, "\n"); t != "" {
		lines = strings.Split(t, "\n")
	}
	done := map[string]bool{}
	for i, line := range lines {
		if k, _, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			k = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export "))
			if v, want := kv[k]; want {
				lines[i] = k + "=" + v
				done[k] = true
			}
		}
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		if !done[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		lines = append(lines, k+"="+kv[k])
	}
	if err := writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), mode); err != nil {
		return err
	}
	own.chown(path)
	return nil
}

// envProfiles is the COMPOSE_PROFILES list of an app's .env.
func envProfiles(path string) []string {
	var out []string
	for _, p := range strings.Split(strings.Trim(envFileGet(path, "COMPOSE_PROFILES"), `"'`), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func envPathIn(dir string) string { return filepath.Join(dir, ".env") }
