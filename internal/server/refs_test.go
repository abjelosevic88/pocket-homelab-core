package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// phase5Env: owner signed in (e.cj), a member, and two registered apps with entities.
func phase5Env(t *testing.T) (e *env, notes, tasks string) {
	t.Helper()
	e = newEnv(t)
	if c := e.do("POST", "/api/v1/auth/setup", "", map[string]string{"email": "owner@example.com", "password": "password123", "name": "Ana Owner"}, nil); c != 200 {
		t.Fatalf("setup %d", c)
	}
	e.do("POST", "/api/v1/users", "", map[string]string{"email": "kid@example.com", "password": "password123", "role": "member", "name": "Kid"}, nil)
	e.do("POST", "/api/v1/users", "", map[string]string{"email": "gran@example.com", "password": "password123", "role": "member", "name": "Gran"}, nil)
	settings, _ := e.st.GetSettings(context.Background())
	reg := func(m map[string]any) string {
		var r struct{ Token string }
		if c := e.tokenOnly("POST", "/api/v1/apps/register", settings.RegistrationKey, m, &r); c != 201 {
			t.Fatalf("register %v: %d", m["slug"], c)
		}
		return r.Token
	}
	notes = reg(map[string]any{"slug": "notes", "name": "Pocket Notes", "url": "http://notes", "public_url": "https://notes.example.com",
		"entities": []map[string]string{{"kind": "note", "name": "Note", "path": "/note/{id}"}}})
	tasks = reg(map[string]any{"slug": "tasks", "name": "Pocket Tasks", "url": "http://tasks", "public_url": "https://tasks.example.com",
		"entities": []map[string]string{{"kind": "task", "name": "Task", "path": "/?task={id}"}}})
	return e, notes, tasks
}

func TestRefsAndBacklinks(t *testing.T) {
	e, notes, tasks := phase5Env(t)
	var kept struct{ To []string }
	body := map[string]any{"user": "owner@example.com",
		"from": map[string]string{"uri": "pocket://notes/note/12", "title": "Trip  plan"},
		"to":   []string{"https://tasks.example.com/?task=7", "pocket://money/tx/9", "https://example.org/elsewhere", "pocket://notes/note/12", "pocket://money/tx/9"}}
	if c := e.tokenOnly("PUT", "/api/v1/refs", notes, body, &kept); c != 200 {
		t.Fatalf("put refs: %d", c)
	}
	if strings.Join(kept.To, ",") != "pocket://tasks/task/7,pocket://money/tx/9" {
		t.Fatalf("kept %v", kept.To)
	}
	// an app may only speak for its own items
	body["from"] = map[string]string{"uri": "pocket://tasks/task/1", "title": "x"}
	if c := e.tokenOnly("PUT", "/api/v1/refs", notes, body, nil); c != 400 {
		t.Fatalf("foreign from: %d", c)
	}
	var back []coreSDK.Backlink
	if c := e.tokenOnly("GET", "/api/v1/refs/backlinks?user=owner@example.com&uri=pocket://tasks/task/7", tasks, nil, &back); c != 200 || len(back) != 1 {
		t.Fatalf("backlinks: %d %+v", c, back)
	}
	if b := back[0]; b.Title != "Trip plan" || b.URL != "https://notes.example.com/note/12" || b.AppName != "Pocket Notes" || b.KindName != "Note" {
		t.Fatalf("backlink %+v", b)
	}
	// only for one's own items, only the same person
	if c := e.tokenOnly("GET", "/api/v1/refs/backlinks?user=owner@example.com&uri=pocket://tasks/task/7", notes, nil, nil); c != 400 {
		t.Fatalf("asking about another app's item: %d", c)
	}
	back = nil
	e.tokenOnly("GET", "/api/v1/refs/backlinks?user=kid@example.com&uri=pocket://tasks/task/7", tasks, nil, &back)
	if len(back) != 0 {
		t.Fatalf("another person sees the owner's links: %+v", back)
	}
	// the person sees both directions
	var mine struct {
		URI        string
		LinkedFrom []coreSDK.Backlink `json:"linked_from"`
		LinksTo    []map[string]any   `json:"links_to"`
	}
	if c := e.do("GET", "/api/v1/me/refs?uri=https://notes.example.com/note/12", "", nil, &mine); c != 200 || mine.URI != "pocket://notes/note/12" || len(mine.LinksTo) != 2 {
		t.Fatalf("me/refs: %d %+v", c, mine)
	}
	// replacing with nothing removes; dropping forgets both directions
	body["from"] = map[string]string{"uri": "pocket://notes/note/12", "title": "Trip plan"}
	body["to"] = []string{}
	e.tokenOnly("PUT", "/api/v1/refs", notes, body, nil)
	back = nil
	e.tokenOnly("GET", "/api/v1/refs/backlinks?user=owner@example.com&uri=pocket://tasks/task/7", tasks, nil, &back)
	if len(back) != 0 {
		t.Fatalf("not replaced: %+v", back)
	}
	e.tokenOnly("PUT", "/api/v1/refs", tasks, map[string]any{"user": "owner@example.com", "from": map[string]string{"uri": "pocket://tasks/task/7", "title": "Book"}, "to": []string{"pocket://notes/note/12"}}, nil)
	if c := e.tokenOnly("DELETE", "/api/v1/refs?user=owner@example.com&uri=pocket://notes/note/12", notes, nil, nil); c != 204 {
		t.Fatalf("drop: %d", c)
	}
	back = nil
	e.tokenOnly("GET", "/api/v1/refs/backlinks?user=owner@example.com&uri=pocket://notes/note/12", notes, nil, &back)
	if len(back) != 0 {
		t.Fatalf("dropped item still linked: %+v", back)
	}
}

func TestGoOpensItems(t *testing.T) {
	e, _, _ := phase5Env(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(e.srv.URL + "/go/tasks/task/a%20b")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 302 || res.Header.Get("Location") != "https://tasks.example.com/?task=a%20b" {
		t.Fatalf("go: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = client.Get(e.srv.URL + "/go/nosuch/thing/1")
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("unknown app: %d", res.StatusCode)
	}
}

func TestFromWeb(t *testing.T) {
	apps := map[string]*refApp{
		"notes":  {slug: "notes", public: "https://notes.example.com", entities: []coreSDK.Entity{{Kind: "note", Path: "/note/{id}"}}},
		"sub":    {slug: "sub", public: "https://box.example.com/money", entities: []coreSDK.Entity{{Kind: "tx", Path: "/tx/{id}/edit"}}},
		"tasks":  {slug: "tasks", public: "https://tasks.example.com", entities: cleanEntities([]coreSDK.Entity{{Kind: "task", Path: "/task/{id}", Also: []string{"/list/{_}?task={id}", "/index.php/t/{id}"}}})},
		"photos": {slug: "photos", public: "https://photos.example.com", entities: []coreSDK.Entity{{Kind: "photo", Path: "/?photo={id}"}}},
	}
	for in, want := range map[string]string{
		"https://notes.example.com/note/5":                 "pocket://notes/note/5",
		"https://notes.example.com/note/5/extra":           "",
		"https://notes.example.com/notes":                  "",
		"https://box.example.com/money/tx/77/edit":         "pocket://sub/tx/77",
		"https://box.example.com/tx/77/edit":               "",
		"pocket://Files/file/a%2Fb":                        "pocket://files/file/a%2Fb",
		"pocket://files/file/":                             "",
		"javascript:alert(1)":                              "",
		"https://tasks.example.com/task/9":                 "pocket://tasks/task/9",
		"https://tasks.example.com/list/3?task=7":          "pocket://tasks/task/7",
		"https://tasks.example.com/list/3?view=all&task=7": "pocket://tasks/task/7",
		"https://tasks.example.com/list/3":                 "",
		"https://tasks.example.com/list/3/x?task=7":        "",
		"https://tasks.example.com/index.php/t/12":         "pocket://tasks/task/12",
		"https://photos.example.com/?photo=ab-12&zoom=2":   "pocket://photos/photo/ab-12",
		"https://photos.example.com/albums?photo=ab-12":    "",
	} {
		if got := normalizeRef(apps, in); got != want {
			t.Errorf("%s → %q, want %q", in, got, want)
		}
	}
}

func TestSpaces(t *testing.T) {
	e, notes, _ := phase5Env(t)
	var sp coreSDK.Space
	if c := e.do("POST", "/api/v1/me/spaces", "", map[string]any{"name": "Us two", "kind": "partner", "members": []string{"kid@example.com", "gran@example.com"}}, nil); c != 400 {
		t.Fatalf("partner of three: %d", c)
	}
	if c := e.do("POST", "/api/v1/me/spaces", "", map[string]any{"name": "Us two", "kind": "partner", "members": []string{"kid@example.com"}}, &sp); c != 201 || sp.ID == "" || len(sp.Members) != 2 {
		t.Fatalf("create: %d %+v", c, sp)
	}
	if c := e.do("POST", "/api/v1/me/spaces", "", map[string]any{"name": "X", "members": []string{"nobody@example.com"}}, nil); c != 400 {
		t.Fatalf("unknown member: %d", c)
	}
	var spaces []coreSDK.Space
	if c := e.tokenOnly("GET", "/api/v1/spaces?user=kid@example.com", notes, nil, &spaces); c != 200 || len(spaces) != 2 || spaces[0].ID != "household" || len(spaces[0].Members) != 3 || spaces[1].ID != sp.ID {
		t.Fatalf("app reads kid's spaces: %d %+v", c, spaces)
	}
	spaces = nil
	e.tokenOnly("GET", "/api/v1/spaces?user=gran@example.com", notes, nil, &spaces)
	if len(spaces) != 1 {
		t.Fatalf("gran sees a space she is not in: %+v", spaces)
	}
	// a member who is not the maker: may rename it, may not change kind/members or delete it, may leave
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "kid@example.com", "password": "password123"}, nil); c != 200 {
		t.Fatalf("kid login: %d", c)
	}
	id := strings.TrimPrefix(sp.ID, "space:")
	if c := e.do("PUT", "/api/v1/me/spaces/"+id, "", map[string]any{"name": "Kid & Ana"}, nil); c != 200 {
		t.Fatalf("member rename: %d", c)
	}
	if c := e.do("PUT", "/api/v1/me/spaces/"+id, "", map[string]any{"kind": "custom"}, nil); c != 403 {
		t.Fatalf("member widening kind: %d", c)
	}
	if c := e.do("PUT", "/api/v1/me/spaces/"+id, "", map[string]any{"members": []string{"gran@example.com"}}, nil); c != 403 {
		t.Fatalf("member changing members: %d", c)
	}
	if c := e.do("DELETE", "/api/v1/me/spaces/"+id, "", nil, nil); c != 403 {
		t.Fatalf("member delete: %d", c)
	}
	if c := e.do("POST", "/api/v1/me/spaces/"+id+"/leave", "", nil, nil); c != 204 {
		t.Fatalf("leave: %d", c)
	}
	if c := e.do("PUT", "/api/v1/me/spaces/"+id, "", map[string]any{"name": "back in"}, nil); c != 404 {
		t.Fatalf("changing a space one left: %d", c)
	}
	// the change reached the bus
	evs, _ := e.st.ListEvents(context.Background(), storeEventFilter("core.space.changed"))
	if len(evs) < 3 {
		t.Fatalf("space events: %d", len(evs))
	}
}

func TestPickTokenAndSources(t *testing.T) {
	e, _, tasks := phase5Env(t)
	// a files app that offers attach, answering as the person its token names
	var seen string
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(coreSDK.AttachResults{Items: []coreSDK.AttachItem{{ID: "12", Kind: "file", Title: "Lease.pdf", Mime: "application/pdf", URL: "/f/12"}}})
	}))
	defer files.Close()
	settings, _ := e.st.GetSettings(context.Background())
	var reg struct{ Token string }
	if c := e.tokenOnly("POST", "/api/v1/apps/register", settings.RegistrationKey, map[string]any{"slug": "files", "name": "Pocket Files", "url": files.URL, "public_url": "https://files.example.com",
		"attach": map[string]any{"what": "Your files", "kinds": []string{"file"}}}, &reg); c != 201 {
		t.Fatalf("register files: %d", c)
	}
	var src struct {
		Sources []struct{ App string }
		Origins []string
	}
	if c := e.do("GET", "/api/v1/pick/sources", "", nil, &src); c != 200 || len(src.Sources) != 1 || src.Sources[0].App != "files" {
		t.Fatalf("sources: %d %+v", c, src)
	}
	if !strings.Contains(strings.Join(src.Origins, " "), "https://notes.example.com") {
		t.Fatalf("origins %v", src.Origins)
	}
	var items struct {
		Items []struct {
			URI, URL, Title string
		}
	}
	if c := e.do("GET", "/api/v1/pick/items?app=files", "", nil, &items); c != 200 || len(items.Items) != 1 || items.Items[0].URI != "pocket://files/file/12" || items.Items[0].URL != "https://files.example.com/f/12" {
		t.Fatalf("items: %d %+v", c, items)
	}
	// the token Core used: files may introspect it, as the owner with pocket:attach; others may not
	tok := strings.TrimPrefix(seen, "Bearer ")
	var in map[string]any
	e.tokenOnly("POST", "/api/v1/auth/introspect", reg.Token, map[string]string{"token": tok}, &in)
	if in["active"] != true || in["scope"] != coreSDK.ScopeAttach || in["user"].(map[string]any)["email"] != "owner@example.com" {
		t.Fatalf("introspect as files: %v", in)
	}
	in = nil
	e.tokenOnly("POST", "/api/v1/auth/introspect", tasks, map[string]string{"token": tok}, &in)
	if in["active"] != false {
		t.Fatalf("another app may use a pick token: %v", in)
	}
	res, err := http.Get(e.srv.URL + "/pick")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' https://files.example.com https://notes.example.com") || !strings.Contains(csp, "frame-ancestors 'self' https://files.example.com https://notes.example.com") {
		t.Fatalf("picker CSP: %s", csp)
	}
	// signed out: nothing
	if c := e.tokenOnly("GET", "/api/v1/pick/sources", "", nil, nil); c != 401 {
		t.Fatalf("signed out: %d", c)
	}
	if c := e.do("GET", "/api/v1/pick/items?app=tasks", "", nil, nil); c != 404 {
		t.Fatalf("app without attach: %d", c)
	}
	// audience restriction: a member excluded from files cannot see it, list items, fetch thumbs or introspect a pick token
	filesApp, err := e.st.GetAppBySlug(context.Background(), "files")
	if err != nil {
		t.Fatal(err)
	}
	filesSv, err := e.st.GetServiceByApp(context.Background(), filesApp.ID)
	if err != nil {
		t.Fatal(err)
	}
	filesSv.Audience = "admins"
	if err := e.st.SaveService(context.Background(), filesSv, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	kidUser, _ := e.st.GetUserByEmail(context.Background(), "kid@example.com")
	kidPickTok := e.s.mintPickToken(kidUser.ID, "files")
	in = nil
	e.tokenOnly("POST", "/api/v1/auth/introspect", reg.Token, map[string]string{"token": kidPickTok}, &in)
	if in["active"] != false || in["reason"] != linkNotInAudience {
		t.Fatalf("pick token outside audience: %v", in)
	}
	e.cj = nil
	if c := e.do("POST", "/api/v1/auth/login", "", map[string]string{"email": "kid@example.com", "password": "password123"}, nil); c != 200 {
		t.Fatalf("kid login: %d", c)
	}
	src = struct {
		Sources []struct{ App string }
		Origins []string
	}{}
	if c := e.do("GET", "/api/v1/pick/sources", "", nil, &src); c != 200 || len(src.Sources) != 0 {
		t.Fatalf("restricted member sees files source: %d %+v", c, src)
	}
	if c := e.do("GET", "/api/v1/pick/items?app=files", "", nil, nil); c != 404 {
		t.Fatalf("restricted member lists files: %d", c)
	}
	if c := e.do("GET", "/api/v1/pick/thumb?app=files&id=12", "", nil, nil); c != 404 {
		t.Fatalf("restricted member fetches thumb: %d", c)
	}
}

func TestRefsRespectAudience(t *testing.T) {
	e, notes, tasks := phase5Env(t)
	if c := e.tokenOnly("PUT", "/api/v1/refs", notes, map[string]any{
		"user": "kid@example.com",
		"from": map[string]string{"uri": "pocket://notes/note/3", "title": "Secret"},
		"to":   []string{"pocket://tasks/task/9"},
	}, nil); c != 200 {
		t.Fatalf("put refs: %d", c)
	}
	// restrict notes to admins only; kid's backlinks in tasks and /me/refs must not expose notes
	notesApp, _ := e.st.GetAppBySlug(context.Background(), "notes")
	notesSv, _ := e.st.GetServiceByApp(context.Background(), notesApp.ID)
	notesSv.Audience = "admins"
	if err := e.st.SaveService(context.Background(), notesSv, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	var back []coreSDK.Backlink
	if c := e.tokenOnly("GET", "/api/v1/refs/backlinks?user=kid@example.com&uri=pocket://tasks/task/9", tasks, nil, &back); c != 200 || len(back) != 0 {
		t.Fatalf("restricted notes leaked in backlinks: %d %+v", c, back)
	}
}

func storeEventFilter(topic string) store.EventFilter {
	return store.EventFilter{Topic: topic, Limit: 50}
}
