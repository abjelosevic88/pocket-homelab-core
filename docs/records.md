# Listed fields only (pocket:records)

An app's full export ([Pocket Move](move.md), scope `move:export`) carries
everything: file contents, message bodies, notes. A reader that only
analyses, such as Pocket Insights, must never receive those. Filtering what
arrives does not help: once the export is sent, it has crossed the link. So
the filter sits in the app, before anything is sent.

```
GET /api/v1/pocket/records        scope pocket:records (GET only, this route only)
```

The app lists, for each kind of record, the fields it lets out. `sdk/records.go`
sends every record of the person, cut down to exactly those fields. Anything
not listed never leaves the app, whatever the app's own structs carry:

- an object, or a list of objects, is sent only through the fields listed
  under it (`folder.name`, `attachments[].mime`); listing `folder` alone
  sends nothing of it;
- a string longer than 4 KB (`MaxRecordString`) is left out, and counted in
  `meta.cut`: a title or a name is never that long, a body is;
- `Meta` carries only plain values (text, numbers, true/false).

The scope is its own. A person who switches on `pocket:records` for a reader
lets out the listed fields and nothing else; the export stays closed to it.

## What an app writes

```go
var records = &core.Records{
	Schema: "1", // the contract version: raise it when a listed field changes meaning or shape
	Meta: func(r *http.Request) (map[string]any, error) {
		return map[string]any{"app": "pocket-notes", "version": Version}, nil
	},
	Kinds: []core.RecordKind{{
		Kind:   "note",
		Fields: []string{"id", "title", "folder", "tags[]", "created_at", "updated_at", "words", "attachments[].mime", "attachments[].size"},
		List: func(r *http.Request) (map[string]any, error) { … id → the note, as the person sees it … },
	}},
}
```

- Mount `records.Handler()` at `core.RecordsPath` behind the normal auth (it
  runs as the person the request acts for).
- In `linkAllows`, let `records.LinkAllows(scopes, r)` through.
- Add `records.Offer()` to the manifest's `Offers`, so Core can show the link.
- **Contract test** in the app's CI: list the demo or test data through the
  handler and check `meta.schema_version`, that every listed field is present
  in at least one record (`core.RecordPaths`), and that nothing the app keeps
  private (a body, a file, a note) appears in the answer.

## The answer

The change feed's shape ([changes.md](changes.md)), always a full listing:
every record of the person is an upsert, so whatever a reader holds that is
not listed is gone.

```json
{"format": "pocket-records/1", "full": true, "complete": true, "filtered": true,
 "cursor": "", "reset": false, "more": false,
 "meta": {"app": "pocket-notes", "schema_version": "1", "count": 2, "cut": 0,
          "fields": {"note": ["id", "title", "…"]}},
 "changes": [{"kind": "note", "id": "12", "op": "upsert", "record": {"id": 12, "title": "…"}}]}
```

A reader refuses a `schema_version` it does not know rather than misreading
it, and checks `filtered` before it keeps anything.
