package server

import (
	"testing"
)

// An app learns which apps declared a link to it, and how each stands for the
// person: Pocket AI lists the apps that may ask it for text.
func TestLinkIncoming(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@b.c", "password": "password123"}, nil)
	var settings struct {
		RegistrationKey string `json:"registration_key"`
	}
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	register := func(m map[string]any) string {
		var reg struct {
			Token string `json:"token"`
		}
		if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, m, &reg); c != 201 && c != 200 {
			t.Fatalf("register %v: %d", m["slug"], c)
		}
		return reg.Token
	}
	aiTok := register(map[string]any{"slug": "ai", "name": "Pocket AI", "url": "http://ai"})
	register(map[string]any{"slug": "flows", "name": "Pocket Flows", "url": "http://flows",
		"uses": []map[string]any{{"app": "ai", "scopes": []string{"inference:write"}}, {"app": "money", "scopes": []string{"events:read"}}}})
	register(map[string]any{"slug": "money", "name": "Pocket Money", "url": "http://money",
		"uses": []map[string]any{{"app": "ai", "scopes": []string{"inference:write", "threads:write"}}}})
	kitchenTok := register(map[string]any{"slug": "kitchen", "name": "Pocket Kitchen", "url": "http://kitchen"})

	var rows []map[string]any
	if c := e.do("GET", "/api/v1/links/incoming?user=owner@b.c&scope=inference:write", aiTok, nil, &rows); c != 200 {
		t.Fatalf("incoming %d", c)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r["app"].(string)] = r["name"].(string)
		if r["scope"] != "inference:write" || r["state"] == "" {
			t.Fatalf("row %+v", r)
		}
	}
	if len(got) != 2 || got["flows"] != "Pocket Flows" || got["money"] != "Pocket Money" {
		t.Fatalf("apps that use ai: %+v", rows)
	}
	// without a scope: every link to the caller; another app sees its own
	rows = nil
	e.do("GET", "/api/v1/links/incoming?user=owner@b.c", aiTok, nil, &rows)
	if len(rows) != 3 {
		t.Fatalf("all links to ai: %+v", rows)
	}
	rows = nil
	e.do("GET", "/api/v1/links/incoming?user=owner@b.c", kitchenTok, nil, &rows)
	if len(rows) != 0 {
		t.Fatalf("kitchen has no incoming links: %+v", rows)
	}
	// people cannot call it
	if c := e.do("GET", "/api/v1/links/incoming?user=owner@b.c", "", nil, nil); c != 403 && c != 401 {
		t.Fatalf("a person called an apps-only route: %d", c)
	}
}
