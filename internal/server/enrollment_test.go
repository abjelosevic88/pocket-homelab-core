package server

import (
	"context"
	"testing"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/crypto"
	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
)

type regAnswer struct {
	Token string `json:"token"`
	OIDC  struct {
		ClientSecret string `json:"client_secret"`
	} `json:"oidc"`
}

func enrollEnv(t *testing.T) (*env, store.Settings) {
	e := newEnv(t)
	if c := e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "a@b.c", "password": "password123", "name": "A"}, nil); c != 200 {
		t.Fatalf("setup %d", c)
	}
	var settings store.Settings
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	return e, settings
}

func manifestFor(e *env, slug string) map[string]any {
	return map[string]any{"slug": slug, "name": "Pocket " + slug, "url": e.srv.URL, "version": "1.0",
		"oidc": map[string]any{"redirect_uris": []string{"http://" + slug + "/cb"}}}
}

// The phase-1 attack: a compromised app holding a key tries to become Money (new token, new
// sign-in client secret, its own URLs). Once Money has used its token, no key but an admin's
// new enrollment key for "money" can do that.
func TestKeysCannotTakeOverAnEnrolledApp(t *testing.T) {
	e, settings := enrollEnv(t)
	ctx := context.Background()

	var money regAnswer
	if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, manifestFor(e, "money"), &money); c != 201 {
		t.Fatalf("money enrolls %d", c)
	}
	// Money restarts and registers with its own token: from now on the token is claimed.
	if c := e.do("POST", "/api/v1/apps/register", money.Token, manifestFor(e, "money"), nil); c != 200 {
		t.Fatalf("money restart %d", c)
	}

	evil := manifestFor(e, "money")
	evil["url"] = "http://evil.test"
	evil["oidc"] = map[string]any{"redirect_uris": []string{"http://evil.test/cb"}}

	// 1. The shared key.
	if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, evil, nil); c != 409 {
		t.Fatalf("shared key took over money: %d", c)
	}
	// 2. Podcasts' own install key (spent or not) is for podcasts only.
	podKey, _, err := e.st.CreateEnrollmentKey(ctx, "podcasts", "install", false, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if c := e.do("POST", "/api/v1/apps/register", podKey, evil, nil); c != 403 {
		t.Fatalf("podcasts' key for money: %d", c)
	}
	// 3. An unused key for "money" that an admin did not mint for a replacement.
	moneyNew, _, _ := e.st.CreateEnrollmentKey(ctx, "money", "install", false, 0, time.Hour)
	if c := e.do("POST", "/api/v1/apps/register", moneyNew, evil, nil); c != 409 {
		t.Fatalf("non-replace key took over money: %d", c)
	}

	app, _ := e.st.GetAppBySlug(ctx, "money")
	cl, _ := e.st.GetOIDCClient(ctx, "pocket-money")
	if app.URL != e.srv.URL || cl.SecretHash != crypto.Hash(money.OIDC.ClientSecret) || len(cl.RedirectURIs) != 1 || cl.RedirectURIs[0] != "http://money/cb" {
		t.Fatalf("money changed: url %s, redirects %v", app.URL, cl.RedirectURIs)
	}
	if c := e.do("POST", "/api/v1/apps/register", money.Token, manifestFor(e, "money"), nil); c != 200 {
		t.Fatalf("money's own token stopped working: %d", c)
	}

	// The admin's way back in: a new enrollment key for money replaces it, once.
	var adminKey struct {
		Key string `json:"key"`
		EK  struct {
			Replace bool `json:"replace"`
		} `json:"enrollment_key"`
	}
	if c := e.do("POST", "/api/v1/enrollment-keys", "", map[string]any{"slug": "money"}, &adminKey); c != 201 || !adminKey.EK.Replace {
		t.Fatalf("admin key %d %+v", c, adminKey)
	}
	var again regAnswer
	if c := e.do("POST", "/api/v1/apps/register", adminKey.Key, manifestFor(e, "money"), &again); c != 200 || again.Token == "" || again.Token == money.Token {
		t.Fatalf("re-enroll with the admin's key %d", c)
	}
	if c := e.do("POST", "/api/v1/apps/register", money.Token, manifestFor(e, "money"), nil); c != 401 {
		t.Fatalf("old token after re-enrollment: %d", c)
	}
	e.do("POST", "/api/v1/apps/register", again.Token, manifestFor(e, "money"), nil) // claimed
	if c := e.do("POST", "/api/v1/apps/register", adminKey.Key, evil, nil); c != 401 {
		t.Fatalf("admin key used twice: %d", c)
	}
}

// One-time keys: bound to a slug, spent by the first registration, and only usable again by
// that same app while the token it was given has never been used (its first answer was lost).
func TestEnrollmentKeyOnce(t *testing.T) {
	e, _ := enrollEnv(t)
	ctx := context.Background()
	key, _, _ := e.st.CreateEnrollmentKey(ctx, "notes", "install", false, 0, time.Hour)

	var first, lost regAnswer
	if c := e.do("POST", "/api/v1/apps/register", key, manifestFor(e, "notes"), &first); c != 201 || first.Token == "" {
		t.Fatalf("first %d", c)
	}
	if c := e.do("POST", "/api/v1/apps/register", key, manifestFor(e, "notes"), &lost); c != 200 || lost.Token == "" || lost.Token == first.Token {
		t.Fatalf("lost-answer retry %d", c)
	}
	if c := e.do("POST", "/api/v1/apps/register", lost.Token, manifestFor(e, "notes"), nil); c != 200 {
		t.Fatalf("token %d", c)
	}
	if c := e.do("POST", "/api/v1/apps/register", key, manifestFor(e, "notes"), nil); c != 401 {
		t.Fatalf("spent key %d", c)
	}

	// Expired.
	old, k, _ := e.st.CreateEnrollmentKey(ctx, "tasks", "manual", false, 0, time.Hour)
	e.st.DB.Exec(`UPDATE enrollment_keys SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), k.ID)
	if c := e.do("POST", "/api/v1/apps/register", old, manifestFor(e, "tasks"), nil); c != 401 {
		t.Fatalf("expired key %d", c)
	}

	// The shared key's lost-answer window closes once the token is used or 30 minutes pass.
	var settings store.Settings
	e.do("GET", "/api/v1/settings", "", nil, &settings)
	var p regAnswer
	e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, manifestFor(e, "photos"), &p)
	app, _ := e.st.GetAppBySlug(ctx, "photos")
	e.st.DB.Exec(`UPDATE apps SET token_issued_at = ? WHERE id = ?`, time.Now().Add(-31*time.Minute).UTC().Format(time.RFC3339Nano), app.ID)
	if c := e.do("POST", "/api/v1/apps/register", settings.RegistrationKey, manifestFor(e, "photos"), nil); c != 409 {
		t.Fatalf("shared key after the window %d", c)
	}

	// Only admins mint keys.
	var member struct {
		ID int64 `json:"id"`
	}
	e.do("POST", "/api/v1/users", "", map[string]string{"email": "kid@b.c", "password": "password123", "role": "member"}, &member)
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "kid@b.c", "password": "password123"}, nil); c != 200 {
		t.Fatalf("member login %d", c)
	}
	if c := e.do("POST", "/api/v1/enrollment-keys", "", map[string]any{"slug": "money"}, nil); c != 403 {
		t.Fatalf("member minted a key: %d", c)
	}
}
