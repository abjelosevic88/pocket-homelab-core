package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
)

// signinApp is a registered Pocket app with an OIDC client.
type signinApp struct {
	slug, token, secret string
}

// registerSigninApp registers slug with an OIDC client (redirect http://<slug>/cb).
func (e *env) registerSigninApp(slug string) signinApp {
	e.t.Helper()
	var settings store.Settings
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	var reg struct {
		Token string `json:"token"`
		OIDC  struct {
			ClientSecret string `json:"client_secret"`
		} `json:"oidc"`
	}
	m := map[string]any{"slug": slug, "name": "Pocket " + slug, "url": e.srv.URL, "oidc": map[string]any{"redirect_uris": []string{"http://" + slug + "/cb"}}}
	if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, m, &reg); c != 201 || reg.Token == "" || reg.OIDC.ClientSecret == "" {
		e.t.Fatalf("register %s: %d", slug, c)
	}
	return signinApp{slug: slug, token: reg.Token, secret: reg.OIDC.ClientSecret}
}

// code runs /oidc/authorize for the app with the browser session in e.cj.
func (e *env) code(a signinApp) string {
	e.t.Helper()
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", e.srv.URL+"/oidc/authorize?client_id=pocket-"+a.slug+"&redirect_uri=http://"+a.slug+"/cb&response_type=code&scope=openid%20email&state=s1"+pkceS256, nil)
	for _, c := range e.cj {
		req.AddCookie(c)
	}
	res, err := cl.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
	loc, _ := url.Parse(res.Header.Get("Location"))
	code := loc.Query().Get("code")
	if code == "" {
		e.t.Fatalf("authorize %s: %s", a.slug, res.Header.Get("Location"))
	}
	return code
}

// grant posts to /oidc/token as the app.
func (e *env) grant(a signinApp, form url.Values) (int, map[string]any) {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/oidc/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("pocket-"+a.slug, a.secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) exchange(a signinApp, code string) (int, map[string]any) {
	return e.grant(a, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"http://" + a.slug + "/cb"}, "code_verifier": {pkceVerifier}})
}

// signIn signs the browser's person into the app: access and refresh token.
func (e *env) signIn(a signinApp) (access, refresh string) {
	e.t.Helper()
	c, tok := e.exchange(a, e.code(a))
	access, _ = tok["access_token"].(string)
	refresh, _ = tok["refresh_token"].(string)
	if c != 200 || access == "" || refresh == "" {
		e.t.Fatalf("sign in to %s: %d %v", a.slug, c, tok)
	}
	return access, refresh
}

// introspect asks Core about tok with the app's own token.
func (e *env) introspect(a signinApp, tok string) map[string]any {
	e.t.Helper()
	var out map[string]any
	if c := e.tokenOnly("POST", "/api/v1/auth/introspect", a.token, map[string]string{"token": tok}, &out); c != 200 {
		e.t.Fatalf("introspect as %s: %d", a.slug, c)
	}
	return out
}

// The "compromised Podcasts" case: the token someone signed into Podcasts
// with is good at Podcasts only. Money (or any other app) asking Core about
// it hears active:false, so Podcasts can't act as that person anywhere else.
func TestSignInTokenIsForItsOwnApp(t *testing.T) {
	e, _ := secEnv(t)
	podcasts := e.registerSigninApp("podcasts")
	money := e.registerSigninApp("money")
	access, _ := e.signIn(podcasts)

	if in := e.introspect(podcasts, access); in["active"] != true {
		t.Fatalf("Podcasts refused its own sign-in token: %v", in)
	}
	in := e.introspect(money, access)
	if in["active"] != false || in["reason"] != "other_app" {
		t.Fatalf("Money accepted Podcasts' sign-in token: %v", in)
	}
	if _, leaked := in["user"]; leaked {
		t.Fatalf("Money learned who the token is for: %v", in)
	}
	// Money's own sign-in token still works at Money, and not at Podcasts.
	maccess, _ := e.signIn(money)
	if in := e.introspect(money, maccess); in["active"] != true {
		t.Fatalf("Money refused its own sign-in token: %v", in)
	}
	if in := e.introspect(podcasts, maccess); in["active"] != false {
		t.Fatalf("Podcasts accepted Money's sign-in token: %v", in)
	}
	// An admin (no app) may still look any token up.
	var adm map[string]any
	e.do("POST", "/api/v1/auth/introspect", "", map[string]string{"token": access}, &adm)
	if adm["active"] != true {
		t.Fatalf("admin introspection: %v", adm)
	}
}

// At Core's own API an app's sign-in token reads (Pocket Hub's launcher and
// feed) but changes nothing for the person.
func TestSignInTokenOnlyReadsAtCore(t *testing.T) {
	e, _ := secEnv(t)
	podcasts := e.registerSigninApp("podcasts")
	access, _ := e.signIn(podcasts)
	for _, p := range []string{"/api/v1/auth/me", "/api/v1/me/services", "/api/v1/me/links"} {
		if c := e.tokenOnly("GET", p, access, nil, nil); c != 200 {
			t.Fatalf("GET %s with a sign-in token: %d, want 200", p, c)
		}
	}
	for _, w := range []struct{ m, p string }{
		{"PUT", "/api/v1/auth/me"},
		{"PUT", "/api/v1/me/links/1"},
		{"POST", "/api/v1/me/spaces"},
		{"PUT", "/api/v1/users/1/credentials/1"},
		{"DELETE", "/api/v1/me/remote/devices/1"},
		{"POST", "/api/v1/auth/logout-everywhere"},
	} {
		if c := e.tokenOnly(w.m, w.p, access, map[string]any{"name": "x"}, nil); c != 403 {
			t.Fatalf("%s %s with a sign-in token: %d, want 403", w.m, w.p, c)
		}
	}
}

// Sign out everywhere ends Core's browser sessions, every app's sign-in
// tokens (access, refresh, pending codes) and the apps' own sessions (their
// auth_revision check).
func TestSignOutEverywhere(t *testing.T) {
	e, _ := secEnv(t)
	podcasts := e.registerSigninApp("podcasts")
	access, refresh := e.signIn(podcasts)
	pending := e.code(podcasts)
	var me struct {
		User store.User `json:"user"`
	}
	e.do("GET", "/api/v1/auth/me", "", nil, &me)
	oldRev := me.User.AuthRevision
	oldSession := e.cj

	// A second browser session that must end too.
	saved := e.cj
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "a@b.c", "password": "password123"}, nil); c != 200 {
		t.Fatalf("second login %d", c)
	}
	other := e.cj
	e.cj = saved

	var out struct {
		OK           bool  `json:"ok"`
		AuthRevision int64 `json:"auth_revision"`
	}
	if c := e.do("POST", "/api/v1/auth/logout-everywhere", "", nil, &out); c != 200 || !out.OK || out.AuthRevision != oldRev+1 {
		t.Fatalf("logout everywhere: %d %+v", c, out)
	}
	if in := e.introspect(podcasts, access); in["active"] != false {
		t.Fatalf("access token survived: %v", in)
	}
	if c, tok := e.grant(podcasts, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); c != 400 {
		t.Fatalf("refresh token survived: %d %v", c, tok)
	}
	if c, tok := e.exchange(podcasts, pending); c != 400 {
		t.Fatalf("pending code survived: %d %v", c, tok)
	}
	for name, cj := range map[string][]*http.Cookie{"this": oldSession, "other": other} {
		e.cj = cj
		if c := e.do("GET", "/api/v1/auth/me", "", nil, nil); c != 401 {
			t.Fatalf("%s browser session survived: %d", name, c)
		}
	}
	// The app's own session (sub + auth_revision from the ID token) ends too.
	var sub map[string]any
	e.tokenOnly("POST", "/api/v1/auth/subject", podcasts.token, map[string]any{"sub": me.User.Subject, "auth_revision": oldRev}, &sub)
	if sub["active"] != false {
		t.Fatalf("app session survived: %v", sub)
	}
}

// Anything else that bumps auth_revision (a new password, a role change,
// disabling) ends sign-in tokens issued before it, refresh tokens included.
func TestRevisionBumpEndsSignInTokens(t *testing.T) {
	e, _ := secEnv(t)
	podcasts := e.registerSigninApp("podcasts")
	if c := e.do("POST", "/api/v1/users", "", map[string]string{"email": "m@b.c", "password": "password123", "role": "member"}, nil); c != 201 {
		t.Fatalf("create member %d", c)
	}
	admin := e.cj
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "m@b.c", "password": "password123"}, nil); c != 200 {
		t.Fatalf("member login %d", c)
	}
	var me struct {
		User store.User `json:"user"`
	}
	e.do("GET", "/api/v1/auth/me", "", nil, &me)
	access, refresh := e.signIn(podcasts)
	member := e.cj

	// A member can't sign someone else out.
	if c := e.do("POST", "/api/v1/users/1/logout-everywhere", "", nil, nil); c != 403 {
		t.Fatalf("member signed the admin out: %d", c)
	}

	e.cj = admin
	if c := e.do("PUT", "/api/v1/users/"+itoa(me.User.ID), "", map[string]any{"password": "another-pass-123"}, nil); c != 200 {
		t.Fatalf("set password %d", c)
	}
	if in := e.introspect(podcasts, access); in["active"] != false {
		t.Fatalf("access token survived a new password: %v", in)
	}
	if c, _ := e.grant(podcasts, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); c != 400 {
		t.Fatalf("refresh token survived a new password: %d", c)
	}

	// The admin signs the member out everywhere.
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "m@b.c", "password": "another-pass-123"}, nil); c != 200 {
		t.Fatalf("member login again %d", c)
	}
	access, _ = e.signIn(podcasts)
	member = e.cj
	e.cj = admin
	if c := e.do("POST", "/api/v1/users/"+itoa(me.User.ID)+"/logout-everywhere", "", nil, nil); c != 200 {
		t.Fatalf("admin logout everywhere %d", c)
	}
	if in := e.introspect(podcasts, access); in["active"] != false {
		t.Fatalf("access token survived the admin's sign out: %v", in)
	}
	e.cj = member
	if c := e.do("GET", "/api/v1/auth/me", "", nil, nil); c != 401 {
		t.Fatalf("member session survived: %d", c)
	}
	e.cj = admin
	if c := e.do("GET", "/api/v1/auth/me", "", nil, nil); c != 200 {
		t.Fatalf("admin's own session ended: %d", c)
	}
}
