# Attach from Pocket

Any Pocket app can let a person attach a file they already keep in another app — a PDF in Files, a scan in Documents, a photo in Photos — **by reference**: the app stores the item's address (`pocket://files/file/12`), a title and a web address. Nothing is uploaded twice.

## The app that attaches

It loads `/pocket-ask.js` (every app does, for Ask). Then:

```tsx
import { AttachFromPocket, type PocketPick } from '../pocket-ui/AttachFromPocket'   // sync-sdk.py --ui AttachFromPocket.tsx
<AttachFromPocket multiple accept={['image/*', 'application/pdf']} onPick={(items: PocketPick[]) => save(items)} />
// or: const items = await window.pocketApp.pick({ accept, multiple })
```

Core's picker opens over the page (an iframe of `CORE/pick`, signed in to Core) and resolves to `[{uri, app, app_name, kind, id, title, mime, size, url}]`, or `[]` when closed. The button hides itself when Core isn't there. Store `uri` and show `title` with a link to `url`; hand the uri to `SetRefs` too and the file shows the attaching item under its "Linked from".

No link switch is needed: it is the person choosing, in Core, from their own things.

## The app that offers files

```go
var capabilities = core.Capabilities{…, Attach: &core.Attachable{What: "Your files", Kinds: []string{"file"}}}

r.Get("/pocket/attach", core.AttachHandler(s.pocketAttach))       // inside the authed /api/v1 group
r.Get("/pocket/attach/{id}/thumb", s.pocketAttachThumb)          // optional small picture (image/*)

func (s *Server) pocketAttach(r *http.Request, q core.AttachQuery) (*core.AttachResults, error)
// q.Q words ("" = newest first), q.Kind, q.Accept (use q.Accepts(mime)), q.Limit (≤60), q.Cursor (your Next)
```

`capabilities.LinkAllows` opens exactly those two GET routes for the `pocket:attach` scope. Items: `{id, kind, title, sub, mime, size, date, url, thumb}`; ids are letters, digits, `. _ : -`.

Core reads the app with a **pick token**: a `pcx_` token that lives two minutes, reaches only that app with only `pocket:attach`, introspects as acting app `core`, and exists only in Core's memory.
