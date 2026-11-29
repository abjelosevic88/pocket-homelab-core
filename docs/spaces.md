# Spaces (sharing with people)

Everything in Pocket is private to its owner. Spaces are how an owner shares one item with other people — the same way in every app, so nobody reinvents "share with my partner" per app.

| Share value | Who sees it |
|---|---|
| `""` | only the owner (the default) |
| `"household"` | everyone with an account on this box |
| `"space:<n>"` | the people in a space: a partner ("Us two"), the kids, a book club |

People make spaces themselves in Core → Settings → **Spaces** (a partner space is exactly two people; any member may rename it; whoever made it, or an admin, changes its members or deletes it; anyone may leave). The household is always there and not stored.

## In an app

Store the share value next to the item (a `share TEXT NOT NULL DEFAULT ''` column), and let others see it when Core says they are in it:

```go
visible := item.OwnerID == me.ID || s.core.InShare(ctx, item.Share, me.Email)
who := s.core.ShareMembers(ctx, ownerEmail, item.Share)   // for "Shared with Ana, Kid" and notifications
```

`Spaces(ctx, email)` is cached 30 s per person (the last answer is kept while Core is away); `ForgetSpaces()` drops it — call it on the `core.space.changed` event if the app follows the bus. `ValidShare` checks a value before saving it. Lists: load the person's spaces once (`Spaces`) and filter `owner = me OR share IN (my space ids)`.

Only the owner changes an item's share value; people in the space see it (and the app decides whether they may edit it — say so in its docs).

```go
r.Get("/pocket/spaces", s.core.SpacesHandler(func(r *http.Request) string { return userFrom(r).Email }))
```

```tsx
import { ShareSelect } from '../pocket-ui/ShareSelect'   // sync-sdk.py --ui ShareSelect.tsx
<ShareSelect value={item.share} onChange={share => save({ share })} />
```

`ShareSelect` shows nothing until the person is in a space with someone else; `useShareChoices()` gives the same choices to an app's own Select.

## Core API

| | |
|---|---|
| `GET /api/v1/spaces?user=` (app/admin) | the person's spaces, household first: `[{id, name, kind, members: [{email, name}]}]` |
| `GET/POST /api/v1/me/spaces`, `PUT/DELETE /api/v1/me/spaces/{n}`, `POST …/{n}/leave` (person) | the Spaces page |
| event `core.space.changed` | subject `space:<n>`, payload `{space, change: created|changed|left|deleted}` |
