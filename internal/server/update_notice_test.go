package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-core/internal/installer"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
)

// An app's page hears about a newer release of itself, only for admins: notes
// can be updated by Core, tasks only by hand (with the agent's note), habits is current.
func TestUpdateNotice(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var updates []string
	e.s.inst = installer.NewClient(fakeInstallerAgent(t, &updates), strings.Repeat("t", 32))
	for _, a := range []store.App{{Slug: "notes", Name: "Pocket Notes", Version: "0.11.0"}, {Slug: "tasks", Name: "Pocket Tasks", Version: "v0.4.0"}, {Slug: "habits", Name: "Pocket Habits", Version: "0.4.6"}} {
		a.URL, a.AppName, a.HealthPath, a.EnvPrefix, a.Manifest = "http://127.0.0.1:1", a.Name, "/healthz", strings.ToUpper(a.Slug), json.RawMessage(`{}`)
		if _, err := e.st.CreateApp(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	type notice struct {
		Shown  bool       `json:"shown"`
		Reason string     `json:"reason"`
		Path   string     `json:"path"`
		Update *appUpdate `json:"update"`
	}
	ask := func(slug string) notice {
		t.Helper()
		var n notice
		if c := e.do("GET", "/api/v1/update-notice/"+slug, "", nil, &n); c != 200 {
			t.Fatalf("%s: %d", slug, c)
		}
		return n
	}
	if n := ask("notes"); n.Shown || n.Reason != "signed_out" {
		t.Fatalf("signed out: %+v", n)
	}
	if c := e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@b.c", "password": "password123", "name": "Owner", "box_name": "Box"}, nil); c != 200 {
		t.Fatalf("setup %d", c)
	}
	n := ask("notes")
	if !n.Shown || n.Update == nil || n.Update.Current != "0.11.0" || n.Update.Latest != "0.12.0" || !n.Update.Updatable || n.Path != "/apps/notes?update=1" {
		t.Fatalf("notes: %+v %+v", n, n.Update)
	}
	n = ask("tasks")
	if !n.Shown || n.Update.Updatable || n.Update.Current != "0.4.0" || !strings.Contains(n.Update.Note, "by hand") {
		t.Fatalf("tasks: %+v %+v", n, n.Update)
	}
	for _, slug := range []string{"habits", "nope", "core"} {
		if n := ask(slug); n.Shown || n.Reason != "up_to_date" {
			t.Fatalf("%s: %+v", slug, n)
		}
	}
	// Apps' pages ask cross-origin with the cookie.
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/update-notice/notes", nil)
	req.Header.Set("Origin", "https://notes.test")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Access-Control-Allow-Origin") != "https://notes.test" || res.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("cors: %v", res.Header)
	}
	// Updated (registers its new version): no notice, even from the kept catalog.
	a, _ := e.st.GetAppBySlug(ctx, "notes")
	a.Version = "0.12.0"
	if err := e.st.UpdateApp(ctx, a); err != nil {
		t.Fatal(err)
	}
	if n := ask("notes"); n.Shown {
		t.Fatalf("after the update: %+v", n)
	}
	if len(updates) != 0 {
		t.Fatalf("asking must not update anything: %v", updates)
	}
}
