# Only what changed (the change feed)

An app's full export ([Pocket Move](move.md)) carries everything, every time.
A reader that comes back every night, such as Pocket Insights, needs only
what changed since last time, deletions included. `sdk/changes.go` gives any
app that keeps its data in SQLite that feed in about fifty lines:

```
GET /api/v1/pocket/changes?since=<cursor>   only what changed since the cursor
GET /api/v1/pocket/changes?full=1           every record (a complete inventory) and a cursor
```

It is part of the export: the same link scope, `move:export`, reaches it, it
runs as the person the link acts for, and it carries only what the export
carries, in the export's own shape.

## How it works

- **A journal kept by SQLite.** `Install` creates `pocket_changes` and one
  trigger per listed table for inserts, updates and deletes. A trigger
  writes the record's kind, id and owner into the journal in the same
  transaction as the change, so no code path can miss it: the app's
  handlers, imports, sync jobs, migrations, a cascade.
- **The current state, through the app.** The feed reads the journal for the
  person, asks the app (`Load`) for those records as they are now, and lists
  the ones it no longer returns as deletions. A soft delete, a record
  moved to another person, a record the person no longer sees: all of them
  are deletions for that person.
- **A cursor the journal can vouch for.** A cursor names the last journal
  row the reader saw. A cursor the feed cannot vouch for gets `"reset": true`
  and the current head cursor. The reader then takes a full listing
  (`full=1`) or the export. That covers a missing cursor, one from another
  database, one older than the journal keeps (35 days by default), and the
  app's database restored from a backup (the row it names is gone or is
  another change).
- **Pages.** At most 5,000 journal rows per answer; `"more": true` means ask
  again at once with the new cursor.

## What an app writes

```go
var changeFeed = &core.ChangeFeed{Sources: []core.ChangeSource{
	{Kind: "transaction", Table: "transactions", ID: "{row}.id", Owner: "{row}.user_id"},
	{Kind: "category", Table: "categories", ID: "{row}.id", Owner: "{row}.user_id"},
	// a child row is a change of its parent
	{Kind: "invoice", Table: "invoice_items", ID: "{row}.invoice_id",
		Owner: "(SELECT user_id FROM invoices WHERE id = {row}.invoice_id)"},
	// one row that changes many records (a calendar renamed or deleted)
	{Kind: "event", Table: "calendars", Columns: []string{"name", "user_id"},
		Rows: "SELECT {row}.user_id AS owner, e.id AS id FROM events e WHERE e.calendar_id = {row}.id"},
}}
```

- `{row}` is the row in the trigger (`NEW`, or `OLD` for a delete). `Owner`
  must give the same text as `ChangeReader.Owner` gives for the person,
  usually the user id.
- A child whose parent is deleted by a cascade has no owner any more and is
  not journalled. Give the parent a `Rows` source that names its children:
  its delete trigger runs **before** the row goes, so they are still there.
- `Columns` limits the update trigger to those columns. Use it when a
  column changes all the time without changing the record (a sync token,
  "last seen").

Before the migrations, drop the triggers; after them, install them again:

```go
if err := core.DropChangeTriggers(ctx, db); err != nil { return err }
// … the app's migrations …
if err := changeFeed.Install(ctx, db); err != nil { return err }
```

A migration that rebuilds a table (create the new one, drop the old, rename)
fails while another table's trigger names it (`error in trigger …: no such
table`), and the rebuilt table loses its own triggers. Changes the
migrations make are not journalled; a reader's next full listing covers them.
`Install` also prunes the journal, so it stays small when nobody reads it.

The route, behind the normal auth, and the link check:

```go
r.Get(strings.TrimPrefix(core.ChangesPath, "/api/v1"), changeFeed.Handler(db, core.ChangeReader{
	Owner: func(r *http.Request) (string, error) { return strconv.FormatInt(userFrom(r.Context()).ID, 10), nil },
	Meta:  func(r *http.Request) (map[string]any, error) { return map[string]any{"app": "pocket-money", "version": Version, "schema_version": "1"}, nil },
	Load:  s.feedLoad, // kind, ids → id → the record exactly as the export writes it
	IDs:   s.feedIDs,  // kind → every id the export would include for the person
}))

func linkAllows(scopes []string, r *http.Request) bool {
	if portable.LinkAllows(scopes, r) || changeFeed.LinkAllows(scopes, r) { return true }
	…
}
```

- **Meta** is the export's top-level facts (format or app name, version,
  `schema_version`, home currency…), sent with every answer.
- **Load** returns the records among `ids` that exist and that the person
  sees, each exactly as the export writes it. Build it from the same code as
  the export, so the two cannot drift. An id it leaves out is a deletion.
- **IDs** lists every record of a kind that the export would include.
- Test it: the full listing must equal the export, element by element.

## The answer

```json
{"format": "pocket-changes/1", "since": "v1.…", "cursor": "v1.…",
 "reset": false, "full": false, "more": false,
 "meta": {"app": "pocket-money", "schema_version": "1"},
 "changes": [
   {"kind": "transaction", "id": "345", "op": "upsert", "record": {…as in the export…}},
   {"kind": "transaction", "id": "12", "op": "delete"}
 ]}
```

A reader keeps the cursor and the records it needs. With no cursor, a reset,
or now and then to be safe, it asks for `full=1`: everything is listed, and
whatever it holds that is not listed is gone.
