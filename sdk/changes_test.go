package sdk

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

var testFeed = &ChangeFeed{Sources: []ChangeSource{
	{Kind: "invoice", Table: "invoices", ID: "{row}.id", Owner: "{row}.user_id"},
	{Kind: "invoice", Table: "lines", ID: "{row}.invoice_id", Owner: "(SELECT user_id FROM invoices WHERE id = {row}.invoice_id)"},
	{Kind: "client", Table: "clients", ID: "{row}.id", Owner: "{row}.user_id"},
}}

func openFeedDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func feedDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.db")
	db := openFeedDB(t, path)
	for _, s := range []string{
		`CREATE TABLE clients (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, name TEXT)`,
		`CREATE TABLE invoices (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, number TEXT, deleted INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE lines (id INTEGER PRIMARY KEY, invoice_id INTEGER NOT NULL REFERENCES invoices(id) ON DELETE CASCADE, amount INTEGER)`,
	} {
		mustExec(t, db, s)
	}
	if err := testFeed.Install(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db, path
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// reader acts for the user in the X-User header; Load reads the current rows
// the way an export would (an invoice with its lines; soft-deleted = gone).
func feedReader(db *sql.DB) ChangeReader {
	return ChangeReader{
		Owner: func(r *http.Request) (string, error) { return r.Header.Get("X-User"), nil },
		Meta: func(r *http.Request) (map[string]any, error) {
			return map[string]any{"app": "test", "schema_version": "1"}, nil
		},
		Load: func(r *http.Request, kind string, ids []string) (map[string]any, error) {
			out := map[string]any{}
			for _, id := range ids {
				switch kind {
				case "invoice":
					var num string
					err := db.QueryRow(`SELECT number FROM invoices WHERE id = ? AND user_id = ? AND deleted = 0`, id, r.Header.Get("X-User")).Scan(&num)
					if err == sql.ErrNoRows {
						continue
					}
					if err != nil {
						return nil, err
					}
					var total int64
					_ = db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM lines WHERE invoice_id = ?`, id).Scan(&total)
					out[id] = map[string]any{"id": id, "number": num, "total": total}
				case "client":
					var name string
					if err := db.QueryRow(`SELECT name FROM clients WHERE id = ? AND user_id = ?`, id, r.Header.Get("X-User")).Scan(&name); err == nil {
						out[id] = map[string]any{"id": id, "name": name}
					}
				}
			}
			return out, nil
		},
	}
}

func readFeed(t *testing.T, db *sql.DB, user, since string, limit int) *Changes {
	t.Helper()
	u := ChangesPath + "?since=" + since
	if limit > 0 {
		u += fmt.Sprintf("&limit=%d", limit)
	}
	req := httptest.NewRequest("GET", u, nil)
	req.Header.Set("X-User", user)
	rec := httptest.NewRecorder()
	testFeed.Handler(db, feedReader(db)).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("feed answered %d: %s", rec.Code, rec.Body)
	}
	var out Changes
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Format != ChangesFormat || out.Meta["app"] != "test" {
		t.Fatalf("format/meta = %q %v", out.Format, out.Meta)
	}
	return &out
}

func summary(c *Changes) string {
	var parts []string
	for _, ch := range c.Changes {
		s := ch.Kind + ":" + ch.ID + ":" + ch.Op
		if m, ok := ch.Record.(map[string]any); ok && m["total"] != nil {
			s += fmt.Sprintf("=%v", m["total"])
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestChangeFeedFlow(t *testing.T) {
	db, _ := feedDB(t)
	// Records from before the reader started: a reset, with the head cursor.
	mustExec(t, db, `INSERT INTO invoices(id, user_id, number) VALUES (1, 7, 'A-1'), (2, 7, 'A-2'), (3, 8, 'B-1')`)
	first := readFeed(t, db, "7", "", 0)
	if !first.Reset || len(first.Changes) != 0 || first.Cursor == "" {
		t.Fatalf("no cursor should reset with a head cursor: %+v", first)
	}
	// Nothing since: no changes, the cursor stays usable.
	same := readFeed(t, db, "7", first.Cursor, 0)
	if same.Reset || len(same.Changes) != 0 || same.Cursor != first.Cursor {
		t.Fatalf("nothing changed: %+v", same)
	}

	// An update, a line added (a child row: the invoice changed), a new
	// client, a delete, a soft delete, someone else's change.
	mustExec(t, db, `UPDATE invoices SET number = 'A-1b' WHERE id = 1`)
	mustExec(t, db, `INSERT INTO lines(invoice_id, amount) VALUES (1, 500), (1, 250)`)
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (9, 7, 'Acme')`)
	mustExec(t, db, `DELETE FROM invoices WHERE id = 2`)
	mustExec(t, db, `INSERT INTO invoices(id, user_id, number) VALUES (4, 7, 'A-4')`)
	mustExec(t, db, `UPDATE invoices SET deleted = 1 WHERE id = 4`)
	mustExec(t, db, `UPDATE invoices SET number = 'B-1b' WHERE id = 3`)

	got := readFeed(t, db, "7", same.Cursor, 0)
	if got.Reset || got.More {
		t.Fatalf("unexpected reset/more: %+v", got)
	}
	if s := summary(got); s != "invoice:1:upsert=750 client:9:upsert invoice:2:delete invoice:4:delete" {
		t.Fatalf("changes = %s", s)
	}
	// The other person sees only theirs.
	if s := summary(readFeed(t, db, "8", same.Cursor, 0)); s != "invoice:3:upsert=0" {
		t.Fatalf("person 8 = %s", s)
	}
	// Asked again from the new cursor: nothing.
	if again := readFeed(t, db, "7", got.Cursor, 0); len(again.Changes) != 0 || again.Reset {
		t.Fatalf("after the cursor: %+v", again)
	}

	// Deleting a parent cascades to its lines: the invoice is a deletion.
	mustExec(t, db, `DELETE FROM invoices WHERE id = 1`)
	if s := summary(readFeed(t, db, "7", got.Cursor, 0)); s != "invoice:1:delete" {
		t.Fatalf("cascade = %s", s)
	}

	// A record moving to another owner: the old owner sees it go.
	cur := readFeed(t, db, "8", got.Cursor, 0).Cursor
	cur7 := readFeed(t, db, "7", got.Cursor, 0).Cursor
	mustExec(t, db, `UPDATE invoices SET user_id = 7 WHERE id = 3`)
	if s := summary(readFeed(t, db, "8", cur, 0)); s != "invoice:3:delete" {
		t.Fatalf("old owner = %s", s)
	}
	if s := summary(readFeed(t, db, "7", cur7, 0)); s != "invoice:3:upsert=0" {
		t.Fatalf("new owner = %s", s)
	}
}

func TestChangeFeedPages(t *testing.T) {
	db, _ := feedDB(t)
	cur := readFeed(t, db, "7", "", 0).Cursor
	for i := 1; i <= 7; i++ {
		mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (?, 7, ?)`, i, fmt.Sprint("c", i))
	}
	mustExec(t, db, `UPDATE clients SET name = 'again' WHERE id = 1`) // listed once per page
	var all []string
	pages := 0
	for {
		c := readFeed(t, db, "7", cur, 3)
		pages++
		for _, ch := range c.Changes {
			all = append(all, ch.ID)
		}
		cur = c.Cursor
		if !c.More {
			break
		}
		if pages > 10 {
			t.Fatal("no end")
		}
	}
	if pages != 3 || strings.Join(all, ",") != "1,2,3,4,5,6,7,1" {
		t.Fatalf("pages %d, ids %v", pages, all)
	}
}

func TestChangeFeedResets(t *testing.T) {
	db, path := feedDB(t)
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (1, 7, 'a')`)
	cur := readFeed(t, db, "7", "", 0).Cursor
	for _, bad := range []string{"garbage", "v1.zzz.1.1", "v1." + strings.Split(cur, ".")[1] + ".99.1", "v1." + strings.Split(cur, ".")[1] + ".1.12345"} {
		if c := readFeed(t, db, "7", bad, 0); !c.Reset || len(c.Changes) != 0 || c.Cursor != cur {
			t.Errorf("%q: want a reset with the head cursor, got %+v", bad, c)
		}
	}

	// A restored database: a copy taken now, then more changes, then the
	// copy put back. The reader's cursor (after the later changes) is ahead
	// or names a row that is not the one it saw.
	backup := path + ".bak"
	mustExec(t, db, `VACUUM INTO ?`, backup)
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (2, 7, 'b')`)
	later := readFeed(t, db, "7", cur, 0).Cursor
	db.Close()
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
	db2 := openFeedDB(t, path)
	if c := readFeed(t, db2, "7", later, 0); !c.Reset {
		t.Fatalf("a cursor ahead of a restored journal must reset: %+v", c)
	}
	mustExec(t, db2, `INSERT INTO clients(id, user_id, name) VALUES (3, 7, 'c')`) // reuses the seq the reader saw
	if c := readFeed(t, db2, "7", later, 0); !c.Reset {
		t.Fatalf("a reused seq must reset: %+v", c)
	}
	if c := readFeed(t, db2, "7", cur, 0); c.Reset || summary(c) != "client:3:upsert" {
		t.Fatalf("a cursor from before the backup still reads: %+v", summary(c))
	}
}

func TestChangeFeedPrune(t *testing.T) {
	db, _ := feedDB(t)
	cur := readFeed(t, db, "7", "", 0).Cursor
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (1, 7, 'a')`)
	mid := readFeed(t, db, "7", cur, 0).Cursor
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (2, 7, 'b')`)
	head := readFeed(t, db, "7", mid, 0).Cursor
	if err := testFeed.Prune(context.Background(), db, time.Now().Add(400*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM pocket_changes`).Scan(&n)
	if n != 1 {
		t.Fatalf("prune kept %d rows, want the newest only", n)
	}
	if c := readFeed(t, db, "7", cur, 0); !c.Reset {
		t.Fatal("a cursor from before the pruned rows must reset")
	}
	if c := readFeed(t, db, "7", mid, 0); !c.Reset {
		t.Fatal("a cursor on a pruned row must reset")
	}
	if c := readFeed(t, db, "7", head, 0); c.Reset || len(c.Changes) != 0 {
		t.Fatalf("the head cursor survives pruning: %+v", c)
	}
}

func TestChangeFeedInstallTwiceAndRebuiltTable(t *testing.T) {
	db, _ := feedDB(t)
	ctx := context.Background()
	if err := testFeed.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	cur := readFeed(t, db, "7", "", 0).Cursor
	// A migration rebuilds clients: its triggers are gone until Install.
	mustExec(t, db, `CREATE TABLE clients_new (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, name TEXT)`)
	mustExec(t, db, `DROP TABLE clients`)
	mustExec(t, db, `ALTER TABLE clients_new RENAME TO clients`)
	if err := testFeed.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (5, 7, 'x')`)
	if s := summary(readFeed(t, db, "7", cur, 0)); s != "client:5:upsert" {
		t.Fatalf("after reinstall = %s", s)
	}
	// A source dropped from the feed loses its triggers.
	small := &ChangeFeed{Sources: testFeed.Sources[:1]}
	if err := small.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'pocket_changes_%'`).Scan(&n)
	if n != 3 {
		t.Fatalf("%d triggers, want 3", n)
	}
}

func TestChangeFeedLinkAllows(t *testing.T) {
	req := func(m, p string) *http.Request { return httptest.NewRequest(m, p, nil) }
	ex := []string{ScopeMoveExport}
	if !testFeed.LinkAllows(ex, req("GET", ChangesPath)) {
		t.Error("move:export must reach the feed")
	}
	if testFeed.LinkAllows([]string{ScopeMoveImport, "notes:read"}, req("GET", ChangesPath)) {
		t.Error("other scopes must not")
	}
	if testFeed.LinkAllows(ex, req("POST", ChangesPath)) || testFeed.LinkAllows(ex, req("GET", ChangesPath+"/x")) {
		t.Error("only GET on the path")
	}
	var none *ChangeFeed
	if none.LinkAllows(ex, req("GET", ChangesPath)) {
		t.Error("an app without a feed")
	}
}

func TestChangeFeedErrorIsGeneric(t *testing.T) {
	db, _ := feedDB(t)
	rd := feedReader(db)
	rd.Load = func(*http.Request, string, []string) (map[string]any, error) {
		return nil, fmt.Errorf("secret detail")
	}
	cur := readFeed(t, db, "7", "", 0).Cursor
	mustExec(t, db, `INSERT INTO clients(id, user_id, name) VALUES (1, 7, 'a')`)
	req := httptest.NewRequest("GET", ChangesPath+"?since="+cur, nil)
	req.Header.Set("X-User", "7")
	rec := httptest.NewRecorder()
	testFeed.Handler(db, rd).ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Body)
	if rec.Code != 500 || strings.Contains(string(b), "secret") {
		t.Fatalf("%d %s", rec.Code, b)
	}
}

// A fan-out source: renaming or deleting a calendar names every event in it,
// even the ones the delete cascades away. Only the listed columns count.
func TestChangeFeedFanOutAndFull(t *testing.T) {
	db := openFeedDB(t, filepath.Join(t.TempDir(), "cal.db"))
	for _, s := range []string{
		`CREATE TABLE calendars (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, name TEXT, ctag TEXT)`,
		`CREATE TABLE events (id INTEGER PRIMARY KEY, calendar_id INTEGER NOT NULL REFERENCES calendars(id) ON DELETE CASCADE, title TEXT)`,
	} {
		mustExec(t, db, s)
	}
	feed := &ChangeFeed{Sources: []ChangeSource{
		{Kind: "event", Table: "events", ID: "{row}.id", Owner: "(SELECT user_id FROM calendars WHERE id = {row}.calendar_id)"},
		{Kind: "event", Table: "calendars", Columns: []string{"name", "user_id"},
			Rows: "SELECT {row}.user_id AS owner, e.id AS id FROM events e WHERE e.calendar_id = {row}.id"},
	}}
	if err := feed.Install(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	rd := ChangeReader{
		Owner: func(r *http.Request) (string, error) { return "7", nil },
		Load: func(r *http.Request, kind string, ids []string) (map[string]any, error) {
			out := map[string]any{}
			for _, id := range ids {
				var title, cal string
				if db.QueryRow(`SELECT e.title, c.name FROM events e JOIN calendars c ON c.id = e.calendar_id WHERE e.id = ? AND c.user_id = 7`, id).Scan(&title, &cal) == nil {
					out[id] = map[string]any{"title": title, "calendar": cal}
				}
			}
			return out, nil
		},
		IDs: func(r *http.Request, kind string) ([]string, error) {
			rows, err := db.Query(`SELECT e.id FROM events e JOIN calendars c ON c.id = e.calendar_id WHERE c.user_id = 7 ORDER BY e.id`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var ids []string
			for rows.Next() {
				var id string
				rows.Scan(&id)
				ids = append(ids, id)
			}
			return ids, nil
		},
	}
	read := func(q string) *Changes {
		t.Helper()
		c, err := feed.Read(httptest.NewRequest("GET", ChangesPath+"?"+q, nil), db, rd)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ids := func(c *Changes) string {
		var p []string
		for _, ch := range c.Changes {
			p = append(p, ch.ID+":"+ch.Op)
		}
		return strings.Join(p, " ")
	}
	mustExec(t, db, `INSERT INTO calendars VALUES (1, 7, 'Work', 'a'), (2, 7, 'Home', 'a')`)
	mustExec(t, db, `INSERT INTO events VALUES (10, 1, 'standup'), (11, 1, 'review'), (20, 2, 'dinner')`)

	full := read("full=1")
	if !full.Full || full.Reset || ids(full) != "10:upsert 11:upsert 20:upsert" {
		t.Fatalf("full = %+v", full)
	}
	cur := full.Cursor
	mustExec(t, db, `UPDATE calendars SET ctag = 'b'`) // not a listed column
	if c := read("since=" + cur); len(c.Changes) != 0 {
		t.Fatalf("a sync token is not a change: %s", ids(c))
	}
	mustExec(t, db, `UPDATE calendars SET name = 'Office' WHERE id = 1`)
	c := read("since=" + cur)
	if ids(c) != "10:upsert 11:upsert" || c.Changes[0].Record.(map[string]any)["calendar"] != "Office" {
		t.Fatalf("rename = %s", ids(c))
	}
	cur = c.Cursor
	mustExec(t, db, `DELETE FROM calendars WHERE id = 1`)
	if c := read("since=" + cur); ids(c) != "10:delete 11:delete" {
		t.Fatalf("cascade = %s", ids(c))
	}
	if c := read("full=1"); ids(c) != "20:upsert" {
		t.Fatalf("full after = %s", ids(c))
	}
}

// A migration that rebuilds a table another table's trigger names fails
// while the triggers are in; DropChangeTriggers before, Install after.
func TestChangeFeedTableRebuildMigration(t *testing.T) {
	db, _ := feedDB(t)
	ctx := context.Background()
	rebuild := []string{
		`CREATE TABLE invoices_new (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, number TEXT, deleted INTEGER NOT NULL DEFAULT 0, note TEXT)`,
		`INSERT INTO invoices_new (id, user_id, number, deleted) SELECT id, user_id, number, deleted FROM invoices`,
		`DROP TABLE invoices`,
		`ALTER TABLE invoices_new RENAME TO invoices`,
	}
	run := func() error {
		tx, _ := db.Begin()
		defer tx.Rollback()
		for _, s := range rebuild {
			if _, err := tx.Exec(s); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	if err := run(); err == nil {
		t.Log("note: this SQLite let the rebuild through with the triggers in")
	}
	if err := DropChangeTriggers(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("the rebuild without triggers: %v", err)
	}
	if err := testFeed.Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	cur := readFeed(t, db, "7", "", 0).Cursor
	mustExec(t, db, `INSERT INTO invoices(id, user_id, number) VALUES (5, 7, 'A-5')`)
	mustExec(t, db, `INSERT INTO lines(invoice_id, amount) VALUES (5, 10)`)
	if s := summary(readFeed(t, db, "7", cur, 0)); s != "invoice:5:upsert=10" {
		t.Fatalf("after the migration = %s", s)
	}
}
