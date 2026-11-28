package sdk

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestURIRoundTrip(t *testing.T) {
	u := URI("files", "file", "a/b c")
	if u != "pocket://files/file/a%2Fb%20c" {
		t.Fatalf("uri %q", u)
	}
	r, ok := ParseURI(u)
	if !ok || r.App != "files" || r.Kind != "file" || r.ID != "a/b c" || r.String() != u {
		t.Fatalf("parse %+v %v", r, ok)
	}
	for _, bad := range []string{"", "pocket://", "pocket://files/file/", "pocket://Fi les/x/1", "https://files/file/1", "pocket://files/file/" + strings.Repeat("x", 300)} {
		if _, ok := ParseURI(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFindLinks(t *testing.T) {
	got := FindLinks("See pocket://tasks/task/7, and (https://money.example.com/tx/9). Again pocket://tasks/task/7")
	if strings.Join(got, " ") != "pocket://tasks/task/7 https://money.example.com/tx/9" {
		t.Fatalf("%q", got)
	}
}

func TestAttachLinkAndHandler(t *testing.T) {
	c := Capabilities{Attach: &Attachable{What: "Files", Kinds: []string{"file"}}}
	ok := func(method, path string, scopes ...string) bool {
		return c.LinkAllows(scopes, httptest.NewRequest(method, path, nil))
	}
	if !ok("GET", AttachPath, ScopeAttach) || !ok("GET", AttachPath+"/12/thumb", ScopeAttach) || ok("POST", AttachPath, ScopeAttach) || ok("GET", AttachPath+"/12/content", ScopeAttach) || ok("GET", AttachPath, ScopeSearch) {
		t.Fatal("attach link routes")
	}
	if len(c.Offers()) != 1 || c.Offers()[0].Scope != ScopeAttach || !c.Any() {
		t.Fatal("offer")
	}
	h := AttachHandler(func(r *http.Request, q AttachQuery) (*AttachResults, error) {
		if q.Limit != 5 || len(q.Accept) != 1 {
			t.Fatalf("query %+v", q)
		}
		return &AttachResults{Items: []AttachItem{{ID: "1", Title: "a.png", Mime: "image/png"}, {ID: "2", Title: "b.pdf", Mime: "application/pdf"}, {ID: "bad/id", Title: "x", Mime: "image/png"}, {ID: "3", Title: "c", Mime: ""}}}, nil
	})
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", AttachPath+"?limit=5&accept=image/*", nil))
	if !strings.Contains(w.Body.String(), `"a.png"`) || strings.Contains(w.Body.String(), "b.pdf") || strings.Contains(w.Body.String(), `"x"`) || strings.Contains(w.Body.String(), `"c"`) {
		t.Fatalf("filtered: %s", w.Body.String())
	}
}

func TestValidShare(t *testing.T) {
	for s, want := range map[string]bool{"": true, "household": true, "space:12": true, "space:": false, "space:1a": false, "space:-1": false, "everyone": false} {
		if ValidShare(s) != want {
			t.Errorf("%q", s)
		}
	}
}
