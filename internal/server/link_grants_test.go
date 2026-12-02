package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// TestLinkGrants: move:export and move:import are issued only while an admin's
// grant is open for that acting app and person; other scopes are untouched.
func TestLinkGrants(t *testing.T) {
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
	register(map[string]any{"slug": "money", "name": "Pocket Money", "url": "http://money",
		"offers": []map[string]any{{"scope": "move:export"}, {"scope": "move:import"}, {"scope": "transactions:write"}}})
	move := register(map[string]any{"slug": "move", "name": "Pocket Move", "url": "http://move",
		"uses": []map[string]any{{"app": "money", "scopes": []string{"move:export", "move:import"}}}})
	other := register(map[string]any{"slug": "insights", "name": "Pocket Insights", "url": "http://insights",
		"uses": []map[string]any{{"app": "money", "scopes": []string{"move:export"}}}})
	garage := register(map[string]any{"slug": "garage", "name": "Pocket Garage", "url": "http://garage",
		"uses": []map[string]any{{"app": "money", "scopes": []string{"transactions:write"}}}})

	ctx := context.Background()
	mv := sdk.New(e.srv.URL, sdk.Options{Token: move})
	ins := sdk.New(e.srv.URL, sdk.Options{Token: other})
	var le *sdk.LinkError
	refused := func(c *sdk.Client, who, scope string) bool {
		t.Helper()
		_, err := c.ActAs(ctx, who, "money", scope)
		return errors.As(err, &le) && le.Reason == linkNeedsConfirm
	}

	// Nothing open: refused, with where to confirm; status says so too.
	if !refused(mv, "owner@b.c", "move:export") || !refused(mv, "owner@b.c", "move:import") {
		t.Fatalf("move:* without a grant: %v", le)
	}
	var raw map[string]any
	if c := e.do("POST", "/api/v1/links/token", move, map[string]string{"user": "owner@b.c", "app": "money", "scope": "move:export"}, &raw); c != 403 ||
		!strings.HasPrefix(raw["confirm_url"].(string), "http://core.test/links?confirm=move&user=owner%40b.c") {
		t.Fatalf("refusal %d %+v", c, raw)
	}
	if on, why := mv.LinkOn(ctx, "owner@b.c", "money", "move:export"); on || why != linkNeedsConfirm {
		t.Fatalf("status %v %s", on, why)
	}
	// Other scopes need no grant.
	if _, err := sdk.New(e.srv.URL, sdk.Options{Token: garage}).ActAs(ctx, "owner@b.c", "money", "transactions:write"); err != nil {
		t.Fatalf("ordinary link: %v", err)
	}

	// Bad grants.
	for _, body := range []map[string]any{
		{"app": "move", "user": "owner@b.c", "scopes": []string{"transactions:write"}},
		{"app": "move", "user": "owner@b.c", "scopes": []string{"move:export"}, "minutes": 8 * 24 * 60},
		{"app": "nope", "user": "owner@b.c", "scopes": []string{"move:export"}},
		{"app": "move", "user": "nobody@b.c", "scopes": []string{"move:export"}},
	} {
		if c := e.do("POST", "/api/v1/link-grants", "", body, nil); c != 400 {
			t.Fatalf("bad grant %+v: %d", body, c)
		}
	}

	// The admin opens an hour of export for Move, for the owner only.
	var list struct {
		Grants []struct {
			ID        int64  `json:"id"`
			App       string `json:"app"`
			UserEmail string `json:"user_email"`
			Scope     string `json:"scope"`
			ExpiresAt string `json:"expires_at"`
			GrantedBy string `json:"granted_by"`
		} `json:"grants"`
	}
	if c := e.do("POST", "/api/v1/link-grants", "", map[string]any{"app": "move", "user": "owner@b.c", "scopes": []string{"move:export"}}, &list); c != 200 ||
		len(list.Grants) != 1 || list.Grants[0].ExpiresAt == "" || list.Grants[0].GrantedBy != "owner@b.c" {
		t.Fatalf("grant %d %+v", c, list)
	}
	if _, err := mv.ActAs(ctx, "owner@b.c", "money", "move:export"); err != nil {
		t.Fatalf("granted export: %v", err)
	}
	if !refused(mv, "owner@b.c", "move:import") { // import is its own grant
		t.Fatal("export grant opened import")
	}
	if !refused(mv, "kid@b.c", "move:export") { // another person
		t.Fatal("owner's grant opened the kid's data")
	}
	if !refused(ins, "owner@b.c", "move:export") { // another app
		t.Fatal("Move's grant opened Insights")
	}
	// The link switches still apply on top of a grant.
	var all []map[string]any
	e.do("GET", "/api/v1/links", "", nil, &all)
	var exportID int64
	for _, l := range all {
		if l["app_slug"] == "move" && l["scope"] == "move:export" {
			exportID = int64(l["id"].(float64))
		}
	}
	if exportID == 0 {
		t.Fatal("no move:export link listed")
	}
	e.do("PUT", "/api/v1/links/"+itoa(exportID), "", map[string]bool{"enabled": false}, nil)
	if _, err := mv.ActAs(ctx, "owner@b.c", "money", "move:export"); !errors.As(err, &le) || le.Reason != linkOffAdmin {
		t.Fatalf("switched-off link with a grant: %v", err)
	}
	e.do("PUT", "/api/v1/links/"+itoa(exportID), "", map[string]bool{"enabled": true}, nil)

	// Ending the grant closes it again.
	if c := e.do("DELETE", "/api/v1/link-grants/"+itoa(list.Grants[0].ID), "", nil, nil); c != 204 {
		t.Fatalf("delete grant %d", c)
	}
	if !refused(mv, "owner@b.c", "move:export") {
		t.Fatal("ended grant still works")
	}

	// A window that has passed is closed and drops off the list.
	owner, _ := e.st.GetUserByEmail(ctx, "owner@b.c")
	ownerID := owner.ID
	moveApp, _ := e.st.GetAppBySlug(ctx, "move")
	if _, err := e.st.CreateLinkGrant(ctx, moveApp.ID, ownerID, "move:export", time.Millisecond, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if !refused(mv, "owner@b.c", "move:export") {
		t.Fatal("expired window still works")
	}
	e.do("GET", "/api/v1/link-grants", "", nil, &list)
	if len(list.Grants) != 0 {
		t.Fatalf("expired grant listed: %+v", list.Grants)
	}

	// Standing: Insights' nightly read.
	if c := e.do("POST", "/api/v1/link-grants", "", map[string]any{"app": "insights", "user": "owner@b.c", "scopes": []string{"move:export"}, "standing": true}, &list); c != 200 ||
		len(list.Grants) != 1 || list.Grants[0].ExpiresAt != "" {
		t.Fatalf("standing %d %+v", c, list)
	}
	if _, err := ins.ActAs(ctx, "owner@b.c", "money", "move:export"); err != nil {
		t.Fatalf("standing grant: %v", err)
	}

	// Members can neither list nor open grants.
	var pair struct {
		Code string `json:"code"`
	}
	e.do("POST", "/api/v1/pair", "", map[string]int64{"user_id": member.ID}, &pair)
	var prof Profile
	e.do("POST", "/api/v1/pair/claim", "", map[string]string{"code": pair.Code, "name": "kid phone"}, &prof)
	e.cj = nil
	if c := e.do("GET", "/api/v1/link-grants", prof.Token, nil, nil); c != 403 {
		t.Fatalf("member lists grants %d", c)
	}
	if c := e.do("POST", "/api/v1/link-grants", prof.Token, map[string]any{"app": "move", "user": "kid@b.c", "scopes": []string{"move:export"}}, nil); c != 403 {
		t.Fatalf("member grants %d", c)
	}
	// An app can't open one for itself either.
	if c := e.do("POST", "/api/v1/link-grants", move, map[string]any{"app": "move", "user": "owner@b.c", "scopes": []string{"move:export"}}, nil); c != 403 && c != 401 {
		t.Fatalf("app grants itself %d", c)
	}
}
