package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	"github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// The admin-only server-wide read (docs/homelab.md): an app's offer of
// homelab:admin-read and Core's own target "core" issue nothing for a member,
// a demoted admin loses it at once, and Core's read carries deployments and
// use as counts.
func TestHomelabAdminOnly(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@b.c", "password": "password123"}, nil)
	var settings struct {
		RegistrationKey string `json:"registration_key"`
	}
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	var member struct {
		ID int64 `json:"id"`
	}
	e.do("POST", "/api/v1/users", "", map[string]string{"email": "kid@b.c", "password": "password123", "role": "member"}, &member)
	register := func(m map[string]any) string {
		var reg struct {
			Token string `json:"token"`
		}
		if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, m, &reg); c != 201 && c != 200 {
			t.Fatalf("register %v: %d", m["slug"], c)
		}
		return reg.Token
	}
	// Errors offers the scope without marking it admin-only: the name is reserved.
	errorsTok := register(map[string]any{"slug": "errors", "name": "Pocket Errors", "url": "http://errors", "version": "0.4.0",
		"offers": []map[string]any{{"scope": sdk.ScopeHomelab, "name": "Read error counts"}, {"scope": "errors:read", "name": "See your errors"}}})
	// Monitoring marks another scope admin-only itself.
	register(map[string]any{"slug": "monitoring", "name": "Pocket Monitoring", "url": "http://monitoring",
		"offers": []map[string]any{{"scope": "box:read", "admin": true}}})
	insights := register(map[string]any{"slug": "insights", "name": "Pocket Insights", "url": "http://insights", "version": "0.9.0",
		"uses": []map[string]any{
			{"app": "errors", "scopes": []string{sdk.ScopeHomelab, "errors:read"}},
			{"app": "monitoring", "scopes": []string{"box:read"}},
			{"app": "core", "scopes": []string{sdk.ScopeHomelab}},
		}})
	core := sdk.New(e.srv.URL, sdk.Options{Token: insights})
	ctx := context.Background()
	var le *sdk.LinkError

	tok, err := core.ActAs(ctx, "owner@b.c", "errors", sdk.ScopeHomelab)
	if err != nil {
		t.Fatalf("admin: %v", err)
	}
	if _, err := core.ActAs(ctx, "kid@b.c", "errors", sdk.ScopeHomelab); !errors.As(err, &le) || le.Reason != linkAdminOnly {
		t.Fatalf("member must get admin_only, got %v", err)
	}
	if _, err := core.ActAs(ctx, "kid@b.c", "monitoring", "box:read"); !errors.As(err, &le) || le.Reason != linkAdminOnly {
		t.Fatalf("offer marked admin: member must get admin_only, got %v", err)
	}
	if _, err := core.ActAs(ctx, "kid@b.c", "errors", "errors:read"); err != nil {
		t.Fatalf("ordinary scope for a member: %v", err)
	}
	if on, why := core.LinkOn(ctx, "kid@b.c", "core", sdk.ScopeHomelab); on || why != linkAdminOnly {
		t.Fatalf("core target for a member: %v %s", on, why)
	}
	if on, why := core.LinkOn(ctx, "owner@b.c", "core", sdk.ScopeHomelab); !on {
		t.Fatalf("core target for the admin: %s", why)
	}
	// Core itself is read with the app's token, never with a pcx_ token.
	if _, err := core.ActAs(ctx, "owner@b.c", "core", sdk.ScopeHomelab); err == nil {
		t.Fatal("a pcx_ token for core must be refused")
	}
	introspect := func() map[string]any {
		var out map[string]any
		e.do("POST", "/api/v1/auth/introspect", errorsTok, map[string]string{"token": tok.AccessToken}, &out)
		return out
	}
	if in := introspect(); in["active"] != true || in["user"].(map[string]any)["role"] != "admin" {
		t.Fatalf("introspection %+v", in)
	}

	// Members never see the admin-only links among their own.
	// (the session cookie is the owner's; check through the store view instead)
	kid, _ := e.st.GetUserByEmail(ctx, "kid@b.c")
	links, _ := e.st.ListLinks(ctx)
	for i := range links {
		if links[i].Scope == sdk.ScopeHomelab {
			if v := e.s.linkView(ctx, &links[i], kid); v["state"] != linkAdminOnly || v["admin_only"] != true {
				t.Fatalf("member's view %+v", v)
			}
		}
	}

	// Core's read: the app version (a deployment) and use.
	if c := e.do("POST", "/api/v1/apps/register", errorsTok, map[string]any{"slug": "errors", "name": "Pocket Errors", "url": "http://errors", "version": "0.5.0",
		"offers": []map[string]any{{"scope": sdk.ScopeHomelab}}}, nil); c != 200 {
		t.Fatalf("re-register %d", c)
	}
	e.st.CreateOIDCToken(ctx, oidcTok("pocket-errors", kid.ID), time.Minute)
	e.st.CreateOIDCToken(ctx, oidcTok("pocket-errors", kid.ID), time.Minute)
	rep, err := core.Homelab(ctx, "owner@b.c", "")
	if err != nil {
		t.Fatalf("homelab: %v", err)
	}
	if rep.SchemaVersion != sdk.HomelabSchema || rep.App != "core" || !rep.Complete || len(rep.Apps) < 3 {
		t.Fatalf("report %+v", rep)
	}
	var deploy *sdk.HomelabEvent
	for i, ev := range rep.Events {
		if ev.Kind == "deploy" && ev.Target == "errors" && ev.Name == "0.5.0" {
			deploy = &rep.Events[i]
		}
	}
	if deploy == nil || deploy.Detail != "from 0.4.0" {
		t.Fatalf("deployment missing: %+v", rep.Events)
	}
	got := map[string]float64{}
	for _, d := range rep.Days {
		if d.Target == "errors" {
			got[d.Metric] += d.Value
		}
	}
	if got["sessions"] != 2 || got["people"] != 1 || got["link_calls"] < 1 {
		t.Fatalf("use %+v", got)
	}
	for _, d := range rep.Days {
		if d.Name == "kid@b.c" || d.Name == "owner@b.c" {
			t.Fatal("a person's address left Core")
		}
	}
	if _, err := core.Homelab(ctx, "kid@b.c", ""); !errors.As(err, &le) || le.Reason != linkAdminOnly {
		t.Fatalf("member reading core: %v", err)
	}

	// Demoted: the live token dies at the next introspection, Core's read refuses.
	owner, _ := e.st.GetUserByEmail(ctx, "owner@b.c")
	other := *owner
	other.Email, other.Role = "second@b.c", "admin"
	if err := e.st.CreateUser(ctx, &other); err != nil {
		t.Fatal(err)
	}
	owner.Role = "member"
	if err := e.st.UpdateUser(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if in := introspect(); in["active"] != false || in["reason"] != linkAdminOnly {
		t.Fatalf("demoted admin's token: %+v", in)
	}
	if _, err := core.Homelab(ctx, "owner@b.c", ""); !errors.As(err, &le) || le.Reason != linkAdminOnly {
		t.Fatalf("demoted admin reading core: %v", err)
	}
	// An app that never asked for it.
	if _, err := sdk.New(e.srv.URL, sdk.Options{Token: errorsTok}).Homelab(ctx, "second@b.c", ""); !errors.As(err, &le) || le.Reason != linkNotDeclared {
		t.Fatalf("undeclared: %v", err)
	}
}

func oidcTok(client string, user int64) *store.OIDCToken {
	return &store.OIDCToken{Kind: "access", ClientID: client, UserID: user}
}
