package server

import (
	"strings"
	"testing"
)

// The Ask AI button is shown by default, hidden per person from Settings → Profile,
// and only registered apps (and Core) may read the choice with the person's cookie.
func TestAskButtonSetting(t *testing.T) {
	f := newOAuthFixture(t)
	f.app("notes", "https://notes.test", "all")
	get := func(origin string, cookie bool) (string, string) {
		res, body := f.request("GET", "/api/v1/ask/button", "", origin, cookie)
		if res.StatusCode != 200 {
			t.Fatalf("GET /ask/button = %d %s", res.StatusCode, body)
		}
		return strings.TrimSpace(body), res.Header.Get("Access-Control-Allow-Origin")
	}
	if body, acao := get("https://notes.test", true); body != `{"shown":true}` || acao != "https://notes.test" {
		t.Fatalf("default: %s acao=%q", body, acao)
	}
	if _, acao := get("https://evil.test", true); acao != "" {
		t.Fatalf("unregistered origin allowed: %q", acao)
	}
	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{}`, oauthTestOrigin, true); res.StatusCode != 400 {
		t.Fatalf("empty put = %d %s", res.StatusCode, body)
	}
	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{"shown":false}`, "https://notes.test", true); res.StatusCode != 403 {
		t.Fatalf("an app's page changed the setting: %d %s", res.StatusCode, body)
	}
	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{"shown":false}`, oauthTestOrigin, true); res.StatusCode != 200 || strings.TrimSpace(body) != `{"shown":false}` {
		t.Fatalf("hide = %d %s", res.StatusCode, body)
	}
	if body, _ := get("https://notes.test", true); body != `{"shown":false}` {
		t.Fatalf("after hiding: %s", body)
	}
	if body, _ := get("https://notes.test", false); body != `{"shown":true}` {
		t.Fatalf("signed out should get the default: %s", body)
	}
	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{"shown":true}`, oauthTestOrigin, true); res.StatusCode != 200 || strings.TrimSpace(body) != `{"shown":true}` {
		t.Fatalf("show again = %d %s", res.StatusCode, body)
	}
}
