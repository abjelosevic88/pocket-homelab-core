package server

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-core/internal/installer"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
)

// An agent that answers the add-on op like installer/addon.go (and a Pocket Box).
func startAddonAgent(t *testing.T, e *env) (got *[]installer.AddonRequest, mu *sync.Mutex) {
	t.Helper()
	dir, err := os.MkdirTemp("", "pca")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mu = &sync.Mutex{}
	got = &[]installer.AddonRequest{}
	state := "absent"
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/addon", func(w http.ResponseWriter, r *http.Request) {
		var req installer.AddonRequest
		json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		*got = append(*got, req)
		state = "ready"
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(installer.AddonState{State: "installing", Message: "Switching on immich"})
	})
	mux.HandleFunc("GET /v1/addon", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Query().Get("profile") != "immich" || r.URL.Query().Get("slug") != "photos" {
			http.Error(w, `{"error":"bad query"}`, http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(installer.AddonState{State: state, Message: "immich is " + state})
	})
	const token = "test-installer-token-0123456789"
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, `{"error":"token rejected"}`, http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	e.s.inst = installer.NewClient(sock, token)
	return got, mu
}

func TestSelfAddons(t *testing.T) {
	e := newEnv(t)
	if c := e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@b.c", "password": "password123", "name": "Owner", "box_name": "Box"}, nil); c != 200 {
		t.Fatalf("setup %d", c)
	}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"status":"ok"}`) }))
	defer app.Close()
	var settings store.Settings
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	register := func(slug string) string {
		var reg struct {
			Token string `json:"token"`
		}
		if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, map[string]any{"slug": slug, "name": "Pocket " + slug, "url": app.URL}, &reg); c != 201 || reg.Token == "" {
			t.Fatalf("register %s: %d", slug, c)
		}
		return reg.Token
	}
	photos, lookout := register("photos"), register("lookout")

	var st map[string]string
	// A person's session isn't an app.
	if c := e.do("GET", "/api/v1/apps/self/addons/immich", "", nil, &st); c != 403 {
		t.Fatalf("person: %d", c)
	}
	// Add-ons Core doesn't declare for the app: 404 that names the add-on (a Core without the route
	// answers a plain 404).
	st = nil
	if c := e.do("GET", "/api/v1/apps/self/addons/ml", photos, nil, &st); c != 404 || st["addon"] != "ml" {
		t.Fatalf("unknown add-on: %d %v", c, st)
	}
	st = nil
	if c := e.do("POST", "/api/v1/apps/self/addons/immich", lookout, map[string]bool{"enable": true}, &st); c != 404 || st["addon"] != "immich" {
		t.Fatalf("another app's add-on: %d %v", c, st)
	}
	// No installer agent here: said in the add-on's shape.
	st = nil
	if c := e.do("POST", "/api/v1/apps/self/addons/immich", photos, map[string]bool{"enable": true}, &st); c != 409 || st["state"] != "failed" || st["message"] == "" {
		t.Fatalf("no agent: %d %v", c, st)
	}

	got, mu := startAddonAgent(t, e)
	if c := e.do("POST", "/api/v1/apps/self/addons/immich", photos, map[string]any{}, nil); c != 400 {
		t.Fatalf("no enable: %d", c)
	}
	st = nil
	if c := e.do("POST", "/api/v1/apps/self/addons/immich", photos, map[string]bool{"enable": true}, &st); c != 202 || st["state"] != "installing" || st["addon"] != "immich" {
		t.Fatalf("switch on: %d %v", c, st)
	}
	mu.Lock()
	if len(*got) != 1 || (*got)[0].Slug != "photos" || !(*got)[0].Enable || (*got)[0].Profile != "immich" || (*got)[0].URL != app.URL ||
		(*got)[0].Env["IMMICH_URL"] != "http://immich-server:2283" || (*got)[0].Env["IMMICH_BUNDLED"] != "auto" {
		t.Fatalf("agent got %+v", *got)
	}
	mu.Unlock()
	st = nil
	if c := e.do("GET", "/api/v1/apps/self/addons/immich", photos, nil, &st); c != 200 || st["state"] != "ready" || st["addon"] != "immich" {
		t.Fatalf("status: %d %v", c, st)
	}
	st = nil
	if c := e.do("POST", "/api/v1/apps/self/addons/immich", photos, map[string]bool{"enable": false}, &st); c != 202 {
		t.Fatalf("switch off: %d %v", c, st)
	}
	mu.Lock()
	if len(*got) != 2 || (*got)[1].Enable || len((*got)[1].Env) != 0 {
		t.Fatalf("switch off sent %+v", (*got)[1])
	}
	mu.Unlock()

	// The admin's view on the app's page.
	var list struct {
		Addons []map[string]string `json:"addons"`
	}
	if c := e.do("GET", "/api/v1/apps/photos/addons", "", nil, &list); c != 200 || len(list.Addons) != 1 || list.Addons[0]["state"] != "ready" || list.Addons[0]["label"] != "Immich" {
		t.Fatalf("admin view: %d %+v", c, list)
	}
	list.Addons = nil
	if c := e.do("GET", "/api/v1/apps/lookout/addons", "", nil, &list); c != 200 || len(list.Addons) != 0 {
		t.Fatalf("no add-ons: %d %+v", c, list)
	}
}

func TestInstallOptionsReachTheAgent(t *testing.T) {
	e := newEnv(t)
	if c := e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@b.c", "password": "password123", "name": "Owner", "box_name": "Box"}, nil); c != 200 {
		t.Fatalf("setup %d", c)
	}
	f := startFakeInstaller(t, e)
	if c := e.do("POST", "/api/v1/installer/install", "", map[string]any{"slug": "photos", "options": map[string]string{"LIBRARY_DRIVER": "s3"}}, nil); c != 400 {
		t.Fatalf("bad choice: %d", c)
	}
	if c := e.do("POST", "/api/v1/installer/install", "", map[string]any{"slug": "habits", "options": map[string]string{"LIBRARY_DRIVER": "native"}}, nil); c != 400 {
		t.Fatalf("option for an app without any: %d", c)
	}
	var j map[string]any
	if c := e.do("POST", "/api/v1/installer/install", "", map[string]any{"slug": "photos", "options": map[string]string{"LIBRARY_DRIVER": "immich-bundled"}}, &j); c != 202 {
		t.Fatalf("install: %d %v", c, j)
	}
	f.mu.Lock()
	if f.gotReq.Slug != "photos" || f.gotReq.Options["LIBRARY_DRIVER"] != "immich-bundled" {
		t.Fatalf("agent got %+v", f.gotReq)
	}
	f.mu.Unlock()
	waitJob(t, e, j["id"].(string))
	// A restore keeps what it had: the options don't go along.
	j = nil
	if c := e.do("POST", "/api/v1/installer/install", "", map[string]any{"slug": "lookout", "restore_from": "pocket-lookout-20261101", "options": map[string]string{"X": "y"}}, &j); c != 202 {
		t.Fatalf("restore: %d %v", c, j)
	}
	f.mu.Lock()
	if f.gotReq.Slug != "lookout" || f.gotReq.Options != nil || f.gotReq.RestoreFrom == "" {
		t.Fatalf("restore sent %+v", f.gotReq)
	}
	f.mu.Unlock()
	waitJob(t, e, j["id"].(string))
}
