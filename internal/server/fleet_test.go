package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

func TestHealthSlotsSpreadApps(t *testing.T) {
	iv := time.Minute
	seen := map[time.Duration]bool{}
	for _, slug := range []string{"notes", "tasks", "money", "calendar", "photos", "mail", "files", "day"} {
		d := healthSlot(slug, iv)
		if d < 0 || d >= iv {
			t.Fatalf("%s slot %v outside the interval", slug, d)
		}
		if healthSlot(slug, iv) != d {
			t.Fatal("slot not stable")
		}
		seen[d/(5*time.Second)] = true
	}
	if len(seen) < 4 {
		t.Fatalf("8 apps landed in only %d five-second buckets", len(seen))
	}
}

func TestFleetShowsOutboxAndSDK(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "a@b.c", "password": "password123"}, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","version":"1.2.0","core_outbox":{"pending":3,"retrying":2,"actions_pending":0,"actions_retrying":1}}`))
	}))
	defer srv.Close()
	var settings store.Settings
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	for _, m := range []map[string]any{
		{"slug": "notes", "name": "Pocket Notes", "url": srv.URL, "health_path": "/healthz", "sdk": coreSDK.SDKVersion},
		{"slug": "money", "name": "Pocket Money", "url": "http://127.0.0.1:1", "health_path": "/healthz"},
	} {
		if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, m, nil); c != 201 {
			t.Fatalf("register %d", c)
		}
	}
	for _, slug := range []string{"notes", "money"} {
		a, _ := e.st.GetAppBySlug(t.Context(), slug)
		e.s.removing.Store(slug, true) // keep the janitor out of the test
		e.s.checkApp(t.Context(), a)
	}
	var out struct {
		Apps []fleetApp `json:"apps"`
		Need int        `json:"need_a_look"`
		Old  int        `json:"sdk_old"`
		Core struct {
			DB map[string]any `json:"db"`
		} `json:"core"`
	}
	if c := e.do("GET", "/api/v1/fleet", "", nil, &out); c != 200 {
		t.Fatalf("fleet %d", c)
	}
	rows := map[string]fleetApp{}
	for _, a := range out.Apps {
		rows[a.Slug] = a
	}
	n := rows["notes"]
	if n.Outbox == nil || n.Outbox.Retrying != 2 || n.SDKOld || len(n.Issues) != 2 {
		t.Fatalf("notes row %+v", n)
	}
	m := rows["money"]
	if m.Status != "down" || !m.SDKOld || len(m.Issues) == 0 {
		t.Fatalf("money row %+v", m)
	}
	if out.Need != 2 || out.Old != 1 || out.Core.DB == nil {
		t.Fatalf("summary %+v", out)
	}
}
