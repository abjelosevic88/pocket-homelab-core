# Cross-app links ("Linked from")

Every item in a Pocket app has one address:

```
pocket://<app>/<kind>/<id>        pocket://notes/note/12   pocket://tasks/task/7
```

An app tells Core what one of its items points to; Core keeps that per person and answers the other way round: what points to this item. Any app can then show a **Linked from** list under an item without knowing anything about the apps that link to it. A note that mentions a task, an expense pasted into a trip, a document linked from a home repair: they connect by themselves.

## Declare your kinds

```go
core.Manifest{
    Slug: "notes", …,
    Entities: []core.Entity{{Kind: "note", Name: "Note", Path: "/note/{id}"}},
}
```

`Path` opens one item in the app (`{id}` is path-escaped; a query works too: `"/?task={id}"`). `Also` lists up to four other web addresses that open the same item, so pasted ones count too: `Also: []string{"/list/{_}?task={id}"}` (`{_}` = any one path part or query value; query keys in any order, other keys ignored). With it Core can:

- turn `pocket://notes/note/12` into `https://notes…/note/12` (also `/go/notes/note/12` on Core redirects there),
- turn a pasted web address of a note back into `pocket://notes/note/12`, so links people paste between apps count.

## Say what an item points to

After saving an item, hand Core the addresses found in it. `core.FindLinks(text)` picks `pocket://` and web addresses out of text; give them as they are — Core keeps only those that are items in a Pocket app.

```go
uri := core.URI("notes", "note", strconv.FormatInt(n.ID, 10))
go s.core.SetRefs(context.WithoutCancel(ctx), user.Email, core.RefFrom{URI: uri, Title: n.Title}, core.FindLinks(n.Body))
// deleted:
go s.core.DropRefs(context.WithoutCancel(ctx), user.Email, uri)
```

`SetRefs` replaces what the item pointed to before (an empty list removes it all). `from.uri` must be one of the calling app's own addresses. Failures only make "Linked from" lag; call it best effort. On first start with Core, an app may walk its items once to fill the index.

## Show "Linked from"

```go
r.Get("/pocket/backlinks", s.core.BacklinksHandler("notes", func(r *http.Request) string { return userFrom(r).Email }))
```

```tsx
import { LinkedFrom } from '../pocket-ui/LinkedFrom'   // sync-sdk.py --ui LinkedFrom.tsx
<LinkedFrom kind="note" id={note.id} />
```

It renders nothing until something links here, and nothing without Core.

## Core API

| | |
|---|---|
| `PUT /api/v1/refs` (app) | `{"user", "from": {"uri", "title", "url"?}, "to": [addresses]}` → `{"to": [kept pocket:// addresses]}` |
| `DELETE /api/v1/refs?user=&uri=` (app) | forget an item: what it pointed to and what pointed to it |
| `GET /api/v1/refs/backlinks?user=&uri=` (app) | what points to one of the app's own items: `[{uri, app, app_name, icon, kind, kind_name, title, url, updated_at}]` |
| `GET /api/v1/me/refs?uri=` (person) | both directions for any item (`linked_from`, `links_to`) |
| `GET /go/{app}/{kind}/{id}` | redirect to the item in its app (registered apps only) |

Everything is per person: an app only ever sees one person's links, only asks about its own items, and at most 200 links per item / 100 backlinks per answer.
