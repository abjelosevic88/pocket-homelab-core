package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Apps show the Ask AI button only to someone who can use Ask (signed in, Ask on,
// Pocket AI shared, Ask enabled) and hasn't hidden it in Settings → Profile. Only
// the person's own pages carry their (Lax) cookie, so other sites hear signed_out.
func TestAskButtonSetting(t *testing.T) {
	f := newOAuthFixture(t)
	f.app("notes", "https://notes.test", "all")
	type answer struct {
		Shown     bool   `json:"shown"`
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	}
	button := func(origin string, cookie bool) (answer, string) {
		t.Helper()
		res, body := f.request("GET", "/api/v1/ask/button", "", origin, cookie)
		var a answer
		if res.StatusCode != 200 || json.Unmarshal([]byte(body), &a) != nil {
			t.Fatalf("GET /ask/button = %d %s", res.StatusCode, body)
		}
		return a, res.Header.Get("Access-Control-Allow-Origin")
	}
	mine := func(method, body string) answer {
		t.Helper()
		res, out := f.request(method, "/api/v1/me/ask-button", body, oauthTestOrigin, true)
		var a answer
		if res.StatusCode != 200 || json.Unmarshal([]byte(out), &a) != nil {
			t.Fatalf("%s /me/ask-button = %d %s", method, res.StatusCode, out)
		}
		return a
	}
	expect := func(step string, a answer, shown bool, reason string) {
		t.Helper()
		if a.Shown != shown || a.Reason != reason {
			t.Fatalf("%s: got %+v, want shown=%v reason=%q", step, a, shown, reason)
		}
	}

	a, _ := button("https://notes.test", false)
	expect("signed out", a, false, "signed_out")
	a, acao := button("https://notes.test", true)
	expect("ask off on the server", a, false, "ask_off")
	if acao != "https://notes.test" {
		t.Fatalf("app not allowed: %q", acao)
	}
	if _, acao := button("http://192.168.1.20:8182", true); acao != "http://192.168.1.20:8182" {
		t.Fatalf("an app opened at another address can't ask: %q", acao)
	}

	// The switch stays the person's while Ask is off: it can go off and back on.
	if m := mine("PUT", `{"shown":false}`); m.Shown || m.Available || m.Reason != "ask_off" {
		t.Fatalf("hide while Ask is off: %+v", m)
	}
	if m := mine("PUT", `{"shown":true}`); !m.Shown {
		t.Fatalf("could not switch back on while Ask is off: %+v", m)
	}

	f.s.cfg.MCPAppToolsEnabled = true
	a, _ = button("https://notes.test", true)
	expect("no Pocket AI", a, false, "no_ai")

	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer ai.Close()
	f.app("ai", ai.URL, "all")
	a, _ = button("https://notes.test", true)
	expect("Ask not enabled", a, false, "not_enabled")
	if m := mine("GET", ""); !m.Shown || m.Available || m.Reason != "not_enabled" {
		t.Fatalf("profile before enabling: %+v", m)
	}

	if res, body := f.request("POST", "/api/v1/ask/connect", `{"approved":true}`, oauthTestOrigin, true); res.StatusCode >= 300 {
		t.Fatalf("enable = %d %s", res.StatusCode, body)
	}
	a, _ = button("https://notes.test", true)
	expect("ready", a, true, "")

	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{}`, oauthTestOrigin, true); res.StatusCode != 400 {
		t.Fatalf("empty put = %d %s", res.StatusCode, body)
	}
	if res, body := f.request("PUT", "/api/v1/me/ask-button", `{"shown":false}`, "https://notes.test", true); res.StatusCode != 403 {
		t.Fatalf("an app's page changed the setting: %d %s", res.StatusCode, body)
	}
	if m := mine("PUT", `{"shown":false}`); m.Shown || !m.Available {
		t.Fatalf("hide: %+v", m)
	}
	a, _ = button("https://notes.test", true)
	expect("hidden by the person", a, false, "hidden")
	mine("PUT", `{"shown":true}`)
	a, _ = button("https://notes.test", true)
	expect("shown again", a, true, "")
}
