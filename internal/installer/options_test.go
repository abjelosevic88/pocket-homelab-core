package installer

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const photosCompose = `services:
  pocket-photos:
    image: ghcr.io/abjelosevic88/pocket-homelab-photos:latest
    ports: ["8080:8080"]
    environment:
      IMMICH_URL: ${IMMICH_URL:-http://immich-server:2283}
      DB_PASSWORD: ${DB_PASSWORD:-postgres}
  immich-server:
    image: ghcr.io/immich-app/immich-server:v3
    profiles: [immich]
  immich-redis:
    image: redis:7
    profiles: ["immich", "other"]
`

func photosPlan(t *testing.T, opts map[string]string) (*Plan, error) {
	t.Helper()
	rel := &Release{Slug: "photos", Repo: "pocket-homelab-photos", RepoURL: "https://github.com/abjelosevic88/pocket-homelab-photos", Version: "1.2.3", Tag: "v1.2.3",
		Image: "ghcr.io/abjelosevic88/pocket-homelab-photos", Container: "pocket-photos", compose: []byte(photosCompose),
		envExample: []byte("TZ=Europe/Berlin\nCOMPOSE_PROFILES=immich\nDB_PASSWORD=change-me\n")}
	return BuildPlan(PlanInput{Release: rel, PublicURL: "https://photos.example.org", CoreURL: "http://host.docker.internal:8179",
		AdminEmail: "me@example.org", TZ: "Europe/Sarajevo", NextPort: ports(8300), Now: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Options: opts})
}

func TestPlanInstallOptions(t *testing.T) {
	// No answers: what the release's sample .env says, as before (its Immich on).
	p, err := photosPlan(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if envf := string(p.envFile()); !strings.Contains(envf, "\nCOMPOSE_PROFILES=immich\n") || strings.Contains(envf, "LIBRARY_DRIVER") {
		t.Fatalf("no options:\n%s", envf)
	}
	for drv, want := range map[string]string{"native": "", "immich-external": "", "immich-bundled": "immich"} {
		p, err := photosPlan(t, map[string]string{"LIBRARY_DRIVER": drv})
		if err != nil {
			t.Fatal(drv, err)
		}
		envf := string(p.envFile())
		if !strings.Contains(envf, "\nLIBRARY_DRIVER="+drv+"\n") || !strings.Contains(envf, "\nCOMPOSE_PROFILES="+want+"\n") || strings.Count(envf, "COMPOSE_PROFILES=") != 1 {
			t.Fatalf("%s:\n%s", drv, envf)
		}
		if !strings.Contains(envf, "\nDB_PASSWORD=") || strings.Contains(envf, "change-me") {
			t.Fatalf("%s: the database secret must still be made:\n%s", drv, envf)
		}
	}
	// An empty answer takes the default.
	if p, err := photosPlan(t, map[string]string{"LIBRARY_DRIVER": ""}); err != nil || !strings.Contains(string(p.envFile()), "\nLIBRARY_DRIVER=native\n") {
		t.Fatalf("default: %v", err)
	}
}

func TestResolveOptions(t *testing.T) {
	if env, prof, err := ResolveOptions("photos", nil); env != nil || prof != nil || err != nil {
		t.Fatalf("nil options: %v %v %v", env, prof, err)
	}
	if _, _, err := ResolveOptions("photos", map[string]string{"LIBRARY_DRIVER": "s3"}); err == nil || !strings.Contains(err.Error(), "immich-bundled") {
		t.Fatalf("unknown value: %v", err)
	}
	if _, _, err := ResolveOptions("photos", map[string]string{"OTHER": "x"}); err == nil {
		t.Fatal("unknown key accepted")
	}
	if _, _, err := ResolveOptions("habits", map[string]string{"LIBRARY_DRIVER": "native"}); err == nil {
		t.Fatal("options for an app that has none")
	}
	env, prof, err := ResolveOptions("photos", map[string]string{"LIBRARY_DRIVER": "immich-bundled"})
	if err != nil || len(env) != 1 || env[0] != (envVar{"LIBRARY_DRIVER", "immich-bundled"}) || !slices.Equal(prof, []string{"immich"}) {
		t.Fatalf("%v %v %v", env, prof, err)
	}
	if o := OptionsFor("photos"); len(o) != 1 || o[0].Default != "native" || len(o[0].Choices) != 3 {
		t.Fatalf("declaration: %+v", o)
	}
	if d, ok := AddonFor("photos", "immich"); !ok || d.Profile != "immich" || d.Env["IMMICH_URL"] != "http://immich-server:2283" || d.Env["IMMICH_BUNDLED"] != "auto" {
		t.Fatalf("addon: %+v", d)
	}
	if _, ok := AddonFor("photos", "ml"); ok {
		t.Fatal("unknown addon found")
	}
}

func TestEnvFileSet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	orig := "# Written by Pocket Core\nADMIN_EMAIL=me@example.org\nCOMPOSE_PROFILES=immich,extra\n# IMMICH_URL=commented\nexport TZ=UTC\n"
	if err := os.WriteFile(path, []byte(orig), 0o640); err != nil {
		t.Fatal(err)
	}
	if got := envProfiles(path); !slices.Equal(got, []string{"immich", "extra"}) {
		t.Fatalf("profiles %v", got)
	}
	if err := envFileSet(path, map[string]string{"COMPOSE_PROFILES": profiles("immich,extra", "", "immich"), "IMMICH_URL": "http://immich-server:2283", "TZ": "Europe/Sarajevo"}, owner{}); err != nil {
		t.Fatal(err)
	}
	want := "# Written by Pocket Core\nADMIN_EMAIL=me@example.org\nCOMPOSE_PROFILES=extra\n# IMMICH_URL=commented\nTZ=Europe/Sarajevo\nIMMICH_URL=http://immich-server:2283\n"
	if got := readFile(path); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	if envFileGet(path, "IMMICH_URL") != "http://immich-server:2283" || envFileGet(path, "NOPE") != "" {
		t.Fatal("get")
	}
	// A missing file is made, private.
	fresh := filepath.Join(dir, "new.env")
	if err := envFileSet(fresh, map[string]string{"B": "2", "A": "1"}, owner{}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(fresh); got != "A=1\nB=2\n" {
		t.Fatalf("fresh %q", got)
	}
	if fi, _ := os.Stat(fresh); fi.Mode().Perm() != 0o600 {
		t.Fatalf("fresh mode %v", fi.Mode().Perm())
	}
	if got := profiles("", "immich", ""); got != "immich" {
		t.Fatalf("add to empty: %q", got)
	}
}

func TestProfileServices(t *testing.T) {
	f := filepath.Join(t.TempDir(), "docker-compose.yml")
	os.WriteFile(f, []byte(photosCompose), 0o644)
	if got := profileServices([]string{f, "/nonexistent.yml"}, "immich"); !slices.Equal(got, []string{"immich-server", "immich-redis"}) {
		t.Fatalf("%v", got)
	}
	if got := profileServices([]string{f}, "none"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestAgentAddonRequests(t *testing.T) {
	cfg := &Config{Token: strings.Repeat("t", 32), Owner: "abjelosevic88", RepoPrefix: "pocket-homelab-", Protected: []string{"core"}, AppsDir: t.TempDir()}
	a := NewAgent(cfg, nil)
	a.dk.Bin = "/nonexistent-docker"
	h := a.Handler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/v1/addon", `{"slug":"photos"}`, http.StatusBadRequest},
		{"POST", "/v1/addon", `{"slug":"habits","addon":"x","enable":true}`, http.StatusBadRequest},                                         // no profile declared or given
		{"POST", "/v1/addon", `{"slug":"photos","addon":"immich","enable":true}`, http.StatusConflict},                                      // the declared profile; then no docker here
		{"POST", "/v1/addon", `{"slug":"photos","addon":"immich","enable":true,"profile":"x","env":{"A":"1\nB=2"}}`, http.StatusBadRequest}, // newline in a value
		{"POST", "/v1/addon", `{"slug":"core","addon":"immich","enable":true,"profile":"x"}`, http.StatusForbidden},
		{"GET", "/v1/addon?slug=photos", "", http.StatusBadRequest},
		{"GET", "/v1/addon?slug=photos&addon=immich", "", http.StatusConflict},
	} {
		if rec := call(c.method, c.path, c.body); rec.Code != c.code {
			t.Errorf("%s %s %s: %d %s", c.method, c.path, c.body, rec.Code, rec.Body)
		}
	}
}
