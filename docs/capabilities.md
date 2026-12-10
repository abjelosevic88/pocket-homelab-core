# Capabilities

Some Pocket apps bring the others together: Pocket Search finds things in every app, Pocket Day writes down what happened in each, Pocket Hub shows a widget per app and keeps a quick line where it belongs. Until 0.49 each of them carried a hand-written table of every other app (its routes, its answer's shape, its scope), so a new app meant a change in three or four other repositories.

A capability turns that around. The app says in its manifest what it can do, answers on one fixed route in one shape, and the apps that ask find it on their own.

| Capability | Manifest | Route (in the app) | Scope | Asked by |
|---|---|---|---|---|
| Search | `search` | `GET /api/v1/pocket/search?q=&limit=` | `pocket:search` | Pocket Search |
| Day | `day` | `GET /api/v1/pocket/day/{YYYY-MM-DD}[?tz=]` | `pocket:day` | Pocket Day |
| Widget | `widget` | `GET /api/v1/pocket/widget` | `pocket:widget` | Pocket Hub |
| Capture | `capture` | `POST /api/v1/pocket/capture` | `pocket:capture` | Pocket Hub |
| Attach | `attach` | `GET /api/v1/pocket/attach` (+ `/{id}/thumb`) | `pocket:attach` | Core's "Attach from Pocket" picker ([attach.md](attach.md)) |
| Waiting | `waiting` | `GET /api/v1/pocket/waiting[?limit=]` | `pocket:waiting` | Pocket Hub's "Needs you" list |
| Decide | `waiting` (a kind with `actions`) | `POST /api/v1/pocket/waiting` | `pocket:decide` | Pocket Hub's "Needs you" list |

Everything stays per person: the route runs as the person the caller acts for, and returns only what is theirs. Nothing here is a second API: each scope opens exactly its one route with its one method, and the reading ones change nothing.

## The app that offers

```go
// one value, used for the manifest, the routes and linkAllows
var capabilities = core.Capabilities{
    Search:  &core.Searchable{What: "Your notes, by title and text", Kinds: []string{"note"}, Bangs: []string{"notes"}},
    Day:     &core.DayFeed{Label: "Notes", One: "note", Many: "notes", What: "The notes you wrote or changed that day"},
    Widget:  &core.Widget{Title: "Recent notes", What: "The notes you touched last"},
    Capture: &core.QuickCapture{Kinds: []core.CaptureKind{{Kind: "note", Label: "Note", What: "A new note in Quick Notes", Fields: []string{"title"}}}},
}

// manifest
core.Manifest{Slug: "notes", …, Category: "Everyday", Capabilities: capabilities}

// routes, inside the group that already has the app's auth (/api/v1)
r.Get("/pocket/search", core.SearchHandler(s.pocketSearch))
r.Get("/pocket/day/{date}", core.DayHandler(s.pocketDay))
r.Get("/pocket/widget", core.WidgetHandler(s.pocketWidget))
r.Post("/pocket/capture", capabilities.Capture.CaptureHandler(s.pocketCapture))

// linkAllows
if capabilities.LinkAllows(scopes, r) { return true }
```

`Register` adds the four offers (`pocket:search`…) with the same name and description in every app, so a person reads the same sentence whichever app it is about. The handlers do the dull part: they trim and cap the query and the limit, check the date, the capture's kind, request id and dates, drop items without a title, cut long lines, and answer `500 {"error": "the app could not answer"}` without the error's text. The app's function only fetches:

```go
func (s *Server) pocketSearch(r *http.Request, q string, limit int) ([]core.SearchItem, error)
func (s *Server) pocketDay(r *http.Request, date string, tz *time.Location) (*core.Day, error)   // nil = nothing that day
func (s *Server) pocketWidget(r *http.Request) (*core.WidgetData, error)                         // nil = nothing to show
func (s *Server) pocketCapture(r *http.Request, in core.CaptureInput) (*core.CaptureResult, error)
```

### Shapes

```jsonc
// GET /api/v1/pocket/search?q=bread&limit=8
{ "items": [ { "id": "12", "title": "Bread recipe", "snippet": "…flour, water, salt…", "kind": "note",
               "date": "2026-11-20T08:12:00Z", "url": "/note/12", "link": "", "score": 3.2 } ] }

// GET /api/v1/pocket/day/2026-11-27?tz=Europe/Sarajevo
{ "date": "2026-11-27", "summary": "3 notes written",
  "items": [ { "id": "12", "time": "09:30", "end": "", "title": "Bread recipe", "sub": "Recipes", "kind": "written",
               "minutes": 0, "done": false, "amount": 0, "currency": "", "qty": 0, "url": "/note/12", "image": "", "note": "" } ],
  "metrics": [ { "label": "Words", "value": "412" } ] }

// GET /api/v1/pocket/widget
{ "line": "2 due today, 1 late", "metrics": [ { "label": "Due", "value": "2" } ],
  "items": [ { "id": "7", "title": "Call the plumber", "detail": "today", "done": false, "url": "/task/7" } ], "url": "/today" }

// POST /api/v1/pocket/capture
{ "request_id": "2f1c…(16–80 of A-Z a-z 0-9 _ -)", "kind": "note", "title": "", "text": "Milk, eggs", "due": "", "date": "" }
→ 201 { "id": "44", "title": "Milk, eggs", "url": "/note/44" }      // 400 {"error": "…"} for something the person can fix
```

- `url` and `image` are a path in the app (`/note/12`) or an absolute URL; the SDK's callers make them absolute.
- `time` and `end` are local wall-clock `HH:MM`; an item without one happened "sometime that day". `amount` is minor units of `currency`.
- Search: `score` orders matches inside the app (higher first); `0` everywhere = the order given. An empty `q` answers `{"items": []}` without calling the app's function.
- Day: `summary` empty and no items = nothing happened; the reader shows nothing for the app that day.
- Capture adds one new item. The same `request_id` again must answer the same and add nothing (the app's own mechanism, or the SDK's `NewOperation` / `Replay` / `Save`). Return `fmt.Errorf("%w: the list is full", core.ErrCapture)` for a refusal the person can act on.
- Limits: 50 search items, 200 day items, 8 widget rows and 4 metrics, lines cut at 300 (200 in a widget) characters; 50 waiting items, their text cut at 2,000.

## Waiting and Decide

Most apps collect things that wait for the person: a voice memo nobody sorted, a task still in the inbox, a visit without a rating, an insurance that ran out. Each app shows its own pile, and a pile nobody opens only grows. With this capability the app says what waits and what can be done about one item, so one list (Pocket Hub's "Needs you") can go through all of them, one item and one tap at a time.

```go
var capabilities = core.Capabilities{
    Waiting: &core.WaitingList{What: "Voice memos you have not sorted yet", Kinds: []core.WaitingKind{
        {Kind: "memo", One: "voice memo", Many: "voice memos", Actions: []core.WaitingAction{
            {Action: "archive", Label: "Archive", What: "Keeps the memo and takes it out of the inbox", Style: "primary"},
            {Action: "delete", Label: "Delete", What: "Moves the memo to the bin", Style: "danger"},
        }},
    }},
}

r.Get("/pocket/waiting", capabilities.Waiting.WaitingHandler(s.pocketWaiting))
r.Post("/pocket/waiting", capabilities.Waiting.DecideHandler(s.pocketDecide))

func (s *Server) pocketWaiting(r *http.Request, limit int) (*core.WaitingData, error)                  // nil = nothing waits
func (s *Server) pocketDecide(r *http.Request, in core.DecideInput) (*core.DecideResult, error)
```

```jsonc
// GET /api/v1/pocket/waiting?limit=20
{ "total": 27, "url": "/inbox",
  "items": [ { "id": "31", "kind": "memo", "title": "Call the plumber about the boiler", "detail": "2 min, Tuesday",
               "text": "…the memo's words, up to 2,000 characters…", "since": "2026-12-08T17:02:00Z", "url": "/memo/31",
               "actions": ["archive", "delete"] } ],
  "kinds": [ { "kind": "memo", "one": "voice memo", "many": "voice memos",
               "actions": [ { "action": "archive", "label": "Archive", "what": "…", "style": "primary", "input": "" } ] } ] }

// POST /api/v1/pocket/waiting
{ "request_id": "2f1c…(16–80 of A-Z a-z 0-9 _ -)", "id": "31", "kind": "memo", "action": "archive", "value": "" }
→ 200 { "line": "Archived", "waiting": false, "url": "/memo/31" }
→ 404 { "error": "this no longer waits" }        // decided elsewhere, deleted, or not this person's
→ 400 { "error": "…" }                            // something the person can fix
```

- **What counts as waiting** is the app's call, and it should be the same pile the app shows as its own inbox or "needs attention": things only the person can settle. Not everything that is open (every task), not what the app can settle itself, and nothing that merely is new.
- `total` counts the whole pile; `items` is the first `limit` of it (20 unless asked, at most 50), the one to decide first on top.
- `kinds` is the manifest's `waiting.kinds`; the handler adds it to every answer, so the reader needs no second call.
- An item's `actions` narrows its kind's actions to the ones that fit it, in the order to show; left out, all of them fit. A kind without actions is only shown (and the app offers no `pocket:decide`).
- An action's `input` asks for one value with it: `rating` (1 to 5), `date` (`YYYY-MM-DD`) or `text` (a line, at most 2,000 characters). The handler checks the value before the app sees it. `style` is `primary` for the usual choice and `danger` for one that deletes.
- **A decision is one of the app's own actions on one of the person's own waiting items**, done exactly as the app's own button does it (the same checks, the same events, the same undo where the app has one). The route must not be a way to change anything else: an id that is not theirs or no longer waits answers `core.ErrNotWaiting` (404), never another person's item.
- The same `request_id` again must answer the same and not act twice (`NewOperation` / `Replay` / `Save`, or an action that is the same done twice, like archiving).
- `waiting: true` in the answer says the item is still on the list after the decision (it was only changed); otherwise the reader takes it off.
- Keep `danger` actions to ones the person can take back in the app (a bin, an archive). A delete for good does not belong on a list that is gone through quickly.

The app that asks declares `core.UseEvery(core.ScopeWaiting, …)` and `core.UseEvery(core.ScopeDecide, …)` and uses `WaitingIn` and `DecideIn`; an item that no longer waits comes back as a `*sdk.CapabilityError` with `Status` 404.

## The app that asks

It declares the scope once, for every app:

```go
Uses: []core.Use{core.UseEvery(core.ScopeSearch, "Find your things in every app that can be searched")}
```

and then:

```go
apps, err := s.core.Capable(ctx, user.Email, core.ScopeSearch)   // who offers it, and how the link stands for this person
for _, a := range apps {
    // a.App, a.Name, a.Icon (absolute), a.PublicURL, a.Category, a.On, a.State, a.Detail, a.Search.Bangs…
    if !a.On { continue }
    items, err := s.core.SearchIn(ctx, user.Email, a.App, q, 8)  // also DayIn, WidgetIn, CaptureIn
}
```

`Capable` leaves out apps that are not registered or no longer offer the scope. `SearchIn` and the others take a fresh link token for the one scope (`ActAs`), call the route and return the typed answer; a link that is off comes back as `*sdk.LinkError`, an app that refuses or fails as `*sdk.CapabilityError`.

A person signed in to the app can call the same routes with their own session or token: Pocket Hub, which acts with the person's own Core token rather than a link, reads the manifest's `widget` and `capture` from `GET /api/v1/apps` and calls the routes as the person.

## "Every app" in Core

`uses` with `"app": "*"` is a **rule** rather than a link: "this scope, in every app that offers it" ([links](links.md#every-app)). Core keeps an ordinary link to each app that offers the scope, makes one when an app that offers it registers, and hides it when the app stops offering it. So:

- the admin has **one switch** per rule on the Links page (the acting app's card, on top), which also decides how a newly installed app starts;
- every link under it still has its own switch for the box and for each person, as any link;
- installing an app that offers a capability needs no visit to the Links page when the rule is on.

A rule in the manifest an app enrolls with is approved, like its links; one added by a later update starts off until an admin switches it on.

## What a new app no longer needs

- **In Core:** nothing. An app Core has never heard of registers with its name, icon, `category` and env prefix from its manifest (the catalog entry and the bundled icon are only for apps and services that are not installed yet).
- **In Search, Day, Hub:** nothing, once the app declares the capability. The hand-written adapters in those apps stay for apps that predate the contract:
  - Search and Hub read an app through the contract as soon as it offers it (and its link is on), and fall back to their own adapter otherwise.
  - Day keeps its hand-written source for the apps that have one (their cards show more than the common shape can, and old days are stored in that shape); apps without one become sources through the contract.
