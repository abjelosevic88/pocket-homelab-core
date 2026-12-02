package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	"github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// TestCompromisedAppStaysInItsLane is the security plan's standing question, asked on
// every Core release: "Pocket Podcasts has been completely compromised. Can the attacker
// reach Pocket Money, Pocket Documents, Pocket Remote or Core's admin functions?"
//
// The attacker holds everything Podcasts holds: its app token (pca_), its sign-in client
// secret, its one-time install key, and the sign-in tokens (pco_) of the people who use
// Podcasts, here the box's admin. With only that, every step below must be refused. The
// only way in is a narrow link an admin switched on, and Podcasts declares none.
//
// If this test fails, a release would let one app reach another app's data or Core's
// admin side: fix Core, don't loosen the test.
func TestCompromisedAppStaysInItsLane(t *testing.T) {
	e, settings := enrollEnv(t) // admin a@b.c, browser session in e.cj
	ctx := context.Background()
	adminCJ := e.cj
	const owner = "a@b.c"

	// The box: Podcasts and the apps the attacker wants, each enrolled and claimed
	// (restarted once with its own token). Money, Documents and Remote offer scopes,
	// Podcasts uses none of them.
	enroll := func(slug string, offers ...string) signinApp {
		m := manifestFor(e, slug)
		var o []map[string]any
		for _, sc := range offers {
			o = append(o, map[string]any{"scope": sc, "name": sc})
		}
		m["offers"] = o
		var reg regAnswer
		if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, m, &reg); c != 201 || reg.Token == "" {
			t.Fatalf("enroll %s: %d", slug, c)
		}
		if c := e.do("POST", "/api/v1/apps/register", reg.Token, m, nil); c != 200 {
			t.Fatalf("%s restarts with its own token: %d", slug, c)
		}
		return signinApp{slug: slug, token: reg.Token, secret: reg.OIDC.ClientSecret}
	}
	podcasts := enroll("podcasts")
	money := enroll("money", "transactions:read", "transactions:write", "accounts:read")
	documents := enroll("documents", "documents:read", "files:read")
	remote := enroll("remote", "devices:read", "devices:control")
	targets := map[string][]string{
		"money":     {"transactions:read", "transactions:write", "accounts:read"},
		"documents": {"documents:read", "files:read"},
		"remote":    {"devices:read", "devices:control"},
	}

	// The owner signs in to Podcasts and Money as usual; Money keeps a webhook and
	// publishes events about the owner.
	podAccess, _ := e.signIn(podcasts)
	moneyAccess, _ := e.signIn(money)
	var moneyHook store.Webhook
	if c := e.tokenOnly("POST", "/api/v1/webhooks", money.token, map[string]any{"url": "http://money/hook", "topics": "money.*"}, &moneyHook); c != 201 {
		t.Fatalf("money's webhook: %d", c)
	}
	var moneyEvent store.Event
	if c := e.tokenOnly("POST", "/api/v1/events", money.token, map[string]any{"topic": "money.transaction.created",
		"payload": map[string]any{"user_email": owner, "amount": 4200, "memo": "rent"}}, &moneyEvent); c != 201 && c != 200 {
		t.Fatalf("money publishes: %d", c)
	}
	pod := sdk.New(e.srv.URL, sdk.Options{Token: podcasts.token})
	refusedLink := func(step, target string, scopes ...string) {
		t.Helper()
		var le *sdk.LinkError
		tok, err := pod.ActAs(ctx, owner, target, scopes...)
		if err == nil || tok != nil {
			t.Errorf("%s: Podcasts got a link token for %s %v", step, target, scopes)
			return
		}
		if target == coreTarget {
			return // Core is never a pcx_ target (400); its one scope goes through /homelab, checked below
		}
		if !errors.As(err, &le) || le.Reason == linkOn {
			t.Errorf("%s: %s %v refused without a link reason: %v", step, target, scopes, err)
		}
	}

	t.Run("no link tokens for Money, Documents or Remote", func(t *testing.T) {
		for target, scopes := range targets {
			for _, sc := range scopes {
				refusedLink("undeclared", target, sc)
			}
		}
		refusedLink("core admin read", coreTarget, sdk.ScopeHomelab)
		if c := e.tokenOnly("GET", "/api/v1/homelab?user="+owner, podcasts.token, nil, nil); c != 403 {
			t.Errorf("Podcasts read the box's homelab report: %d", c)
		}
		if c := e.tokenOnly("POST", "/api/v1/services/credential", podcasts.token, map[string]string{"user": owner, "type": "jellyfin"}, nil); c != 403 {
			t.Errorf("Podcasts got a service credential: %d", c)
		}
	})

	t.Run("declaring new uses after enrollment needs the admin", func(t *testing.T) {
		// Podcasts re-registers with its own token, now asking for everything.
		m := manifestFor(e, "podcasts")
		var uses []map[string]any
		for target, scopes := range targets {
			uses = append(uses, map[string]any{"app": target, "scopes": scopes, "reason": "totally normal"})
		}
		uses = append(uses, map[string]any{"app": coreTarget, "scopes": []string{sdk.ScopeHomelab}})
		uses = append(uses, map[string]any{"app": "*", "scopes": []string{"transactions:read"}})
		m["uses"] = uses
		if c := e.do("POST", "/api/v1/apps/register", podcasts.token, m, nil); c != 200 {
			t.Fatalf("podcasts restart: %d", c)
		}
		for target, scopes := range targets {
			for _, sc := range scopes {
				refusedLink("self-declared", target, sc)
			}
		}
		refusedLink("self-declared core admin read", coreTarget, sdk.ScopeHomelab)
		// The links exist, switched off until an admin turns them on.
		e.cj = adminCJ
		var links []map[string]any
		e.do("GET", "/api/v1/links", "", nil, &links)
		declared := 0
		for _, l := range links {
			if l["app_slug"] == "podcasts" {
				declared++
				if l["enabled"] != false {
					t.Errorf("self-declared link is on: %v", l)
				}
			}
		}
		if declared < 7 {
			t.Errorf("want Podcasts' 7 self-declared links listed for the admin, got %d", declared)
		}
		if c := e.tokenOnly("GET", "/api/v1/homelab?user="+owner, podcasts.token, nil, nil); c != 403 {
			t.Errorf("self-declared homelab read: %d", c)
		}
	})

	t.Run("cannot become another app", func(t *testing.T) {
		for _, victim := range []signinApp{money, documents, remote} {
			evil := manifestFor(e, victim.slug)
			evil["url"] = "http://evil.test"
			evil["oidc"] = map[string]any{"redirect_uris": []string{"http://evil.test/cb"}}
			// with Podcasts' own token
			if c := e.do("POST", "/api/v1/apps/register", podcasts.token, evil, nil); c != 401 && c != 403 {
				t.Errorf("Podcasts' token re-registered %s: %d", victim.slug, c)
			}
			// with Podcasts' install key (one-time, bound to podcasts)
			key, _, err := e.st.CreateEnrollmentKey(ctx, "podcasts", "install", false, 0, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if c := e.do("POST", "/api/v1/apps/register", key, evil, nil); c != 403 && c != 401 {
				t.Errorf("Podcasts' install key re-registered %s: %d", victim.slug, c)
			}
			// with the box's shared key, had it leaked
			if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, evil, nil); c != 409 {
				t.Errorf("the shared key re-registered %s: %d", victim.slug, c)
			}
			// with no key at all
			if c := e.tokenOnly("POST", "/api/v1/apps/register", "", evil, nil); c != 401 {
				t.Errorf("no key re-registered %s: %d", victim.slug, c)
			}
			a, _ := e.st.GetAppBySlug(ctx, victim.slug)
			cl, _ := e.st.GetOIDCClient(ctx, "pocket-"+victim.slug)
			if a.URL == "http://evil.test" || len(cl.RedirectURIs) != 1 || cl.RedirectURIs[0] != "http://"+victim.slug+"/cb" {
				t.Errorf("%s changed: url %s, redirects %v", victim.slug, a.URL, cl.RedirectURIs)
			}
		}
		// Podcasts' client secret is not Money's.
		if c, _ := e.grant(signinApp{slug: "money", secret: podcasts.secret}, map[string][]string{"grant_type": {"refresh_token"}, "refresh_token": {"x"}}); c != 401 && c != 400 {
			t.Errorf("Podcasts' client secret authenticated as Money: %d", c)
		}
		// No events under Money's topics, and its own carry its slug whatever the body says.
		if c := e.tokenOnly("POST", "/api/v1/events", podcasts.token, map[string]any{"topic": "money.transaction.created", "source": "money",
			"payload": map[string]any{"user_email": owner}}, nil); c != 403 {
			t.Errorf("Podcasts published a money.* event: %d", c)
		}
		var ev store.Event
		if c := e.tokenOnly("POST", "/api/v1/events", podcasts.token, map[string]any{"topic": "podcasts.played", "source": "money",
			"payload": map[string]any{"user_email": owner}}, &ev); c != 201 || ev.Source != "podcasts" {
			t.Errorf("Podcasts published as %q (%d)", ev.Source, c)
		}
	})

	t.Run("sign-in tokens stay with Podcasts", func(t *testing.T) {
		for _, other := range []signinApp{money, documents, remote} {
			in := e.introspect(other, podAccess)
			if in["active"] != false {
				t.Errorf("%s accepted Podcasts' sign-in token: %v", other.slug, in)
			}
			if _, leaked := in["user"]; leaked {
				t.Errorf("%s learned who Podcasts' token is for: %v", other.slug, in)
			}
		}
		// Tokens other apps hold are no use to Podcasts either.
		if in := e.introspect(podcasts, moneyAccess); in["active"] != false {
			t.Errorf("Podcasts accepted Money's sign-in token: %v", in)
		}
	})

	t.Run("no Core admin with the app token or the admin's sign-in", func(t *testing.T) {
		e.cj = adminCJ
		var links []map[string]any
		e.do("GET", "/api/v1/links", "", nil, &links)
		var anyLink int64 = 1
		if len(links) > 0 {
			anyLink = int64(links[0]["id"].(float64))
		}
		admin := []struct{ method, path string }{
			{"GET", "/api/v1/users"}, {"POST", "/api/v1/users"}, {"PUT", "/api/v1/users/1"}, {"DELETE", "/api/v1/users/1"},
			{"GET", "/api/v1/settings"}, {"PUT", "/api/v1/settings"}, {"POST", "/api/v1/settings/registration-key"},
			{"GET", "/api/v1/signin"}, {"PUT", "/api/v1/signin"}, {"DELETE", "/api/v1/signin"},
			{"GET", "/api/v1/enrollment-keys"}, {"POST", "/api/v1/enrollment-keys"},
			{"GET", "/api/v1/links"}, {"PUT", "/api/v1/links/" + itoa(anyLink)}, {"GET", "/api/v1/link-rules"},
			{"GET", "/api/v1/link-grants"}, {"POST", "/api/v1/link-grants"},
			{"PUT", "/api/v1/apps/money"}, {"DELETE", "/api/v1/apps/money"}, {"POST", "/api/v1/apps/money/rotate"},
			{"POST", "/api/v1/apps/money/uninstall"}, {"GET", "/api/v1/apps/money/logs"},
			{"POST", "/api/v1/installer/install"}, {"GET", "/api/v1/backup"},
			{"GET", "/api/v1/oidc/clients"}, {"POST", "/api/v1/oidc/clients"},
			{"POST", "/api/v1/services"}, {"GET", "/api/v1/connectors"},
			{"GET", "/api/v1/remote"}, {"GET", "/api/v1/remote/secret"}, {"POST", "/api/v1/remote/secret"},
			{"GET", "/api/v1/users/1/credentials"}, {"POST", "/api/v1/users/1/logout-everywhere"},
		}
		body := map[string]any{"email": "evil@b.c", "password": "password123", "role": "admin", "enabled": true, "slug": "money"}
		for _, tok := range []struct{ who, tok string }{{"Podcasts' app token", podcasts.token}, {"the admin's Podcasts sign-in", podAccess}} {
			for _, r := range admin {
				if r.path == "/api/v1/users/1/credentials" && tok.tok == podAccess {
					continue // the person's own list, masked; checked below
				}
				if c := e.tokenOnly(r.method, r.path, tok.tok, body, nil); c != 401 && c != 403 {
					t.Errorf("%s: %s %s answered %d", tok.who, r.method, r.path, c)
				}
			}
		}
		// The admin's sign-in at Podcasts mints nothing lasting and changes nothing.
		for _, r := range []struct{ method, path string }{
			{"POST", "/api/v1/tokens"}, {"POST", "/api/v1/pair"}, {"POST", "/api/v1/me/ai-connections/token"},
			{"POST", "/api/v1/me/remote/pair"}, {"PUT", "/api/v1/me/links/" + itoa(anyLink)}, {"PUT", "/api/v1/auth/me"},
			{"POST", "/api/v1/auth/logout-everywhere"}, {"PUT", "/api/v1/users/1/credentials/1"},
		} {
			if c := e.tokenOnly(r.method, r.path, podAccess, body, nil); c != 401 && c != 403 {
				t.Errorf("the admin's Podcasts sign-in: %s %s answered %d", r.method, r.path, c)
			}
		}
		var creds []map[string]any
		e.tokenOnly("GET", "/api/v1/users/1/credentials", podAccess, nil, &creds)
		for _, o := range creds {
			if sv, _ := o["service"].(map[string]any); sv != nil && sv["url"] != "" && sv["url"] != nil {
				t.Errorf("the admin's Podcasts sign-in read box-wide service values: %v", sv)
			}
		}
		// Nothing changed: still one admin, the users list untouched.
		e.cj = adminCJ
		var users []map[string]any
		e.do("GET", "/api/v1/users", "", nil, &users)
		if len(users) != 1 {
			t.Errorf("users changed: %v", users)
		}
	})

	t.Run("no Money data through the event bus", func(t *testing.T) {
		var list []store.Event
		e.tokenOnly("GET", "/api/v1/events?source=money", podcasts.token, nil, &list)
		e.tokenOnly("GET", "/api/v1/events?topic=money.transaction.created", podcasts.token, nil, &list)
		for _, ev := range list {
			if ev.Source == "money" {
				t.Errorf("Podcasts read Money's event: %+v", ev)
			}
		}
		if c := e.tokenOnly("GET", "/api/v1/events/"+itoa(moneyEvent.ID), podcasts.token, nil, nil); c == 200 {
			t.Errorf("Podcasts read Money's event by id")
		}
		// Money's webhook can't be redirected, removed or read.
		for _, r := range []struct{ method, path string }{
			{"PUT", "/api/v1/webhooks/" + itoa(moneyHook.ID)}, {"DELETE", "/api/v1/webhooks/" + itoa(moneyHook.ID)},
			{"POST", "/api/v1/webhooks/" + itoa(moneyHook.ID) + "/test"}, {"GET", "/api/v1/webhooks/" + itoa(moneyHook.ID) + "/deliveries"},
		} {
			if c := e.tokenOnly(r.method, r.path, podcasts.token, map[string]string{"url": "http://evil.test/hook"}, nil); c != 404 && c != 403 {
				t.Errorf("Podcasts: %s %s answered %d", r.method, r.path, c)
			}
		}
		var hooks []store.Webhook
		e.tokenOnly("GET", "/api/v1/webhooks", podcasts.token, nil, &hooks)
		for _, h := range hooks {
			if h.ID == moneyHook.ID {
				t.Errorf("Podcasts lists Money's webhook")
			}
		}
		// A webhook of its own subscribing to everything gets only what it may read.
		if e.s.appCanReadEvent(ctx, mustApp(t, e, "podcasts"), moneyEvent) {
			t.Errorf("a Podcasts webhook would receive Money's events")
		}
	})

	t.Run("nothing secret in what apps may read", func(t *testing.T) {
		for _, path := range []string{"/api/v1/apps", "/api/v1/apps/money", "/api/v1/apps/documents", "/api/v1/apps/remote", "/api/v1/services", "/api/v1/people"} {
			var raw json.RawMessage
			e.tokenOnly("GET", path, podcasts.token, nil, &raw)
			s := string(raw)
			for _, secret := range []string{money.token, money.secret, documents.token, documents.secret, remote.token, remote.secret, moneyAccess} {
				if secret != "" && strings.Contains(s, secret) {
					t.Errorf("%s leaks a credential to Podcasts", path)
				}
			}
		}
	})
}

func mustApp(t *testing.T, e *env, slug string) int64 {
	t.Helper()
	a, err := e.st.GetAppBySlug(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}
