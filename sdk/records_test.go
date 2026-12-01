package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type testNote struct {
	ID          int64          `json:"id"`
	Title       string         `json:"title"`
	Body        string         `json:"body"`
	Tags        []string       `json:"tags"`
	Folder      map[string]any `json:"folder"`
	Attachments []testAttach   `json:"attachments"`
	Words       int            `json:"words"`
	Pinned      bool           `json:"pinned"`
	Deleted     *string        `json:"deleted_at"`
}

type testAttach struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
	Data string `json:"data"`
}

func testRecords() *Records {
	return &Records{Schema: "1",
		Meta: func(*http.Request) (map[string]any, error) {
			return map[string]any{"app": "pocket-notes", "version": "1.2.3", "nested": map[string]any{"x": 1}, "home": "EUR"}, nil
		},
		Kinds: []RecordKind{{
			Kind:   "note",
			Fields: []string{"id", "title", "tags[]", "folder.name", "attachments[].mime", "attachments[].size", "words", "pinned", "deleted_at"},
			List: func(*http.Request) (map[string]any, error) {
				return map[string]any{
					"10": testNote{ID: 10, Title: "Second", Body: "secret body", Tags: []string{"a"}, Folder: map[string]any{"name": "Work", "path": "/srv/x"},
						Attachments: []testAttach{{Name: "scan.pdf", Mime: "application/pdf", Size: 3, Data: "JVBERi0="}}},
					"9":  testNote{ID: 9, Title: strings.Repeat("x", MaxRecordString+1), Body: "b"},
					"x1": map[string]any{"id": "x1", "title": "Map", "secret": "no"},
				}, nil
			},
		}},
	}
}

func TestRecordsProjection(t *testing.T) {
	rs := testRecords()
	out, err := rs.Read(httptest.NewRequest("GET", RecordsPath, nil))
	if err != nil {
		t.Fatal(err)
	}
	if out.Format != RecordsFormat || !out.Full || !out.Complete || !out.Filtered {
		t.Fatalf("header %+v", out)
	}
	if out.Meta["schema_version"] != "1" || out.Meta["app"] != "pocket-notes" || out.Meta["nested"] != nil || out.Meta["count"] != 3 || out.Meta["cut"] != 1 {
		t.Fatalf("meta %+v", out.Meta)
	}
	ids := []string{}
	for _, c := range out.Changes {
		ids = append(ids, c.ID)
	}
	if !reflect.DeepEqual(ids, []string{"9", "10", "x1"}) {
		t.Fatalf("order %v", ids)
	}
	raw, _ := json.Marshal(out)
	for _, bad := range []string{"secret body", "JVBERi0", "scan.pdf", "/srv/x", `"body"`, `"secret"`, "xxxxxxxx"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("%q crossed: %s", bad, raw)
		}
	}
	got := RecordPaths(out.Changes[1].Record)
	want := []string{"attachments[].mime", "attachments[].size", "deleted_at", "folder.name", "id", "pinned", "tags[]", "title", "words"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paths %v", got)
	}
	// the over-long title is left out, the rest of the record stays
	if r := out.Changes[0].Record.(map[string]any); r["title"] != nil || r["id"] == nil {
		t.Fatalf("long %v", r)
	}
}

func TestRecordsObjectNeedsListedFields(t *testing.T) {
	// listing an object or a list of objects by its own name lets nothing of it out
	v, _, err := ProjectRecord(map[string]any{"folder": map[string]any{"name": "x"}, "atts": []any{map[string]any{"data": "y"}}, "nums": []any{1, 2}},
		[]string{"folder", "atts[]", "nums"})
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if _, ok := m["folder"]; ok {
		t.Fatalf("object crossed: %v", m)
	}
	if a, _ := m["atts"].([]any); len(a) != 0 {
		t.Fatalf("objects in a list crossed: %v", m)
	}
	if n, _ := m["nums"].([]any); len(n) != 2 {
		t.Fatalf("plain list: %v", m)
	}
}

func TestRecordsLinkAllows(t *testing.T) {
	rs := testRecords()
	cases := []struct {
		scopes []string
		method string
		path   string
		want   bool
	}{
		{[]string{ScopeRecords}, "GET", RecordsPath, true},
		{[]string{ScopeRecords}, "POST", RecordsPath, false},
		{[]string{ScopeRecords}, "GET", "/api/v1/export.json", false},
		{[]string{ScopeRecords}, "GET", ChangesPath, false},
		{[]string{ScopeMoveExport}, "GET", RecordsPath, false},
	}
	for _, c := range cases {
		if got := rs.LinkAllows(c.scopes, httptest.NewRequest(c.method, c.path, nil)); got != c.want {
			t.Errorf("%v %s %s = %v", c.scopes, c.method, c.path, got)
		}
	}
	var nilRS *Records
	if nilRS.LinkAllows([]string{ScopeRecords}, httptest.NewRequest("GET", RecordsPath, nil)) {
		t.Fatal("nil records")
	}
	if o := rs.Offer(); o.Scope != ScopeRecords {
		t.Fatal(o)
	}
}

func TestRecordsHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	testRecords().Handler()(rec, httptest.NewRequest("GET", RecordsPath, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"format":"pocket-records/1"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rs := &Records{Kinds: []RecordKind{}}
	rec = httptest.NewRecorder()
	rs.Handler()(rec, httptest.NewRequest("GET", RecordsPath, nil))
	if rec.Code != 500 {
		t.Fatal("no schema version must fail")
	}
}
