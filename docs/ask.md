# Pocket Ask

Every Pocket application serves the shared launcher at `/pocket-ask.js`. **Ask**
opens a desktop side panel or a phone bottom sheet. The target button beside it
lets the person choose a row, card or other item without leaving the application.
Inside Hub app tabs, the active application supplies the launcher so the entry
point is not duplicated.
Selected text, item title and a same-origin item link are preview context; the
agent uses Core tools to fetch current data and resolves ambiguous items before
changing them. The source remains pinned while a conversation is open. **Use
current item** starts a separate conversation after navigating elsewhere.

**Who sees it:** apps show Ask and the ⌖ target only to someone who can use Ask —
signed in to Core, Core's app tools on, Pocket AI shared with them, Ask enabled — and
who hasn't switched it off in Core → Settings → Profile → Ask AI → *Show the Ask AI
button* (on by default). That section also says why Ask isn't available and has
**Enable Ask** when that's all that's missing. The switch can always be changed, also while Ask is off; on a new install Ask is off until `MCP_OAUTH_ENABLED=true` and `MCP_APP_TOOLS_ENABLED=true` are set in Core's `.env`. The launcher asks Core
(`GET /api/v1/ask/button` → `{shown, reason}`, credentialed, answered with CORS only to
any page, since other sites never carry the Lax session cookie) on load and when the tab comes back, and remembers the last
answer per app. Profile uses `GET/PUT /api/v1/me/ask-button`. Apps built before Core
0.57.0 carry an older launcher that always shows Ask; updating the app fixes that.

The panel is served by Core at `/ask`, using the person's Core browser session.
A first-use Enable action establishes a revocable 30-day Pocket Ask connection.
Core must enable `MCP_OAUTH_ENABLED` and `MCP_APP_TOOLS_ENABLED`, and Pocket AI must
be registered and shared with that person. The launcher discovers the public
Core address from the registered OIDC issuer. Applications and Core should share
a site so browser cookie restrictions allow the embedded session. Sign-in opens
Core in a separate tab if needed. Disconnect under Core → AI connections.

Questions become ordinary, private Pocket AI threads with `source=ask`, a source
link, immutable restrictions and saved item context. Recent conversations for the
same item appear in the panel; Open in Pocket AI continues the same conversation.
Sonnet is the default; a new conversation can select Haiku or Opus. Ask is available
to authenticated members without granting permission to run coding agents.

## How access and changes work

Core delegates only to the registered AI API URL, refuses redirects, checks the
source against an accessible registered application and requires the exact Core
Origin on browser mutations. It never returns MCP credentials to the panel.
Pocket AI encrypts the per-user credential with its existing data-directory key.
Core's gateway continues to enforce current app access, item permissions,
revocation, schemas, response limits and write request IDs.

Each live Ask session gets a private loopback MCP endpoint. Its random capability
is in a mode-0600 temporary configuration, removed when the process exits; Core's
credential is never given to the CLI. The server classifies tools from Core's
catalog. Every write pauses for a one-use approval of the exact captured arguments
before dispatch. Decline, disconnect, stop and expiry send no unapproved write.
Retries retain Core's existing idempotency protections. An uncertain outcome is
reported rather than automatically replayed with a new request ID.

Claude uses `--restricted --tools "" --strict-mcp-config`, disabled hooks and
commands, an explicit system prompt, and an isolated per-user configuration.
Authentication uses a link to the server's existing Claude credentials. The
installed Claude must support these switches. There are no built-in shell, file,
web or agent tools. Ask permissions cannot be changed or forked into a coding
thread, including from the normal Pocket AI UI. Private Ask logs are included in
their owner's Today and On this server views.

## Application coverage

Core's reviewed catalog has tools for <!-- gen:mcp-app-count -->70<!-- /gen:mcp-app-count --> apps:
<!-- gen:mcp-app-list -->AI, Analytics, Backups, Blog, Booking, Bookshelf, Calendar, Cameras, Capsule, Chat, Clips, Contacts, CRM, Day, Documents, Errors, Family, Files, Fitness, Forms, Forum, Game Builder, Garage, Habits, Home, Hub, Insights, Inventory, Invoicing, Jobs, Karaoke, Kitchen, League, Map, Math, Money, Monitoring, Movement, Notes, Nutrition, Office, Parcels, Pets, Photo Lab, Photos, Places, Podcasts, PR Review, Print Farm, Projects, Puzzlecraft, Renewals, Rentals, Review, Rooms, Search, Sign, Slides, Split, Subtitles, Tables, Tasks, Trails, Travel, Vault, Voice, Wallet, Wardrobe, Wealth and Weather<!-- /gen:mcp-app-list -->.
[docs/mcp-apps.md](mcp-apps.md#current-coverage) counts them per app. Monitoring
adds accessible server summaries, snapshots and alerts. Backups adds the box's backup
health and which apps no backup covers. Pocket AI adds a bounded
reader for the person's own conversations. Core's app/status tools cover registry
and service health. The shared launcher comes with the Core SDK, so every Pocket
app that carries the SDK serves it.

The catalog deliberately covers supported application actions, not every HTTP
route. Deletion, sharing changes, credential administration, service restarts,
message delivery and arbitrary HTTP requests are not tools. File reads follow
format support: Documents supplies OCR text, Files supplies UTF-8 text, and Office
extracts bounded text from DOCX/XLSX/PPTX/OpenDocument/text files. Binary formats, formatting and live spreadsheet calculations are not interpreted
by those file tools. Photos can explicitly attach an image preview as described below.

## Ask about a photo

In Photos, open an image from your Immich library or a cloud source and choose
**Ask AI** (the sparkle button on phones). The panel shows the selected preview
and an editable question: “Describe this photo and explain any visible text.”
You can replace it, or choose a description, text-reading or caption suggestion.
Nothing is sent to the AI service until you press **Ask**. Follow-up questions
continue the same private conversation; **Open in Pocket AI** opens that thread.

Photos reads the preview with your existing Photos session and prepares a JPEG
up to 1,600 pixels on its longest side. Only that preview, its title/source/date
context and your question are attached. The original photo stays unchanged.
Cloud originals do not need importing first. Videos are not attached.

Core validates the photo (JPEG/PNG, at most 2 MB), checks the Photos and AI app
access for your Core account, and uploads it to Pocket AI using a short-lived
credential for that person. The existing AI image attachment path sends the
pixels to the selected model; this is not just a filename or a private URL the
model cannot open. Photo content can therefore reach the AI provider used by
Pocket AI. Failed previews show an error instead of silently sending text alone.
No remote image URL, cloud password or Photos session is forwarded to the model.

## Extending and checking

`internal/server/mcp_catalog_*.go` define the reviewed tools, one file per domain (`mcp_app_catalog.go` holds the builder and their order); `sdk/ask-widget.js`
defines the reusable launcher; `internal/server/ask.html` is the responsive panel.
Run `scripts/sync-sdk.py` after SDK changes; it includes embedded assets and updates
checksums for every app. An application can open Ask programmatically with:

```js
window.dispatchEvent(new CustomEvent('pocket-ask', {
  detail: { element: document.querySelector('[data-pocket-ask]') }
}))
```

The element can contain a title, a same-origin item link and readable text.
No authorization decision relies on that DOM text.

Tests cover browser-session/origin requirements, source validation, app-bound
identity, revocation, per-person thread access, approval/denial, and rejection of
mode escalation. Office tests cover text, spreadsheet strings, invalid archives,
unsupported formats and decompression limits. The live browser verification
checks a real read, a declined write, an approved write, saved-thread continuity,
mobile overflow and the actual restricted CLI tool list.

## Answer rendering

The panel renders assistant Markdown with Marked and sanitizes it with DOMPurify.
Tables scroll within the answer; headers, lists, tasks, quotations and code blocks
use the current light/dark theme. User input stays literal. Raw HTML is displayed
as text and Markdown images become links without loading remote images.

`npm run build` in `web` builds both the main application and the standalone
`ask-markdown.js` asset embedded in the Go binary. Run `npm run test:ask` for the
browser regression suite (install Chromium with `npx playwright install chromium`
first, or set `POCKET_ASK_CDP` to an existing Chromium debugging endpoint). Tests
cover formatting, unsafe content, incomplete streamed replies, stable polling and
320/390/460-pixel layouts in both themes.

## Direct app access in ordinary Pocket AI threads

After a person enables their Pocket Ask connection, normal Claude and Codex
threads also receive the per-user proxy when starting or resuming a process.
Claude receives a private MCP configuration; Codex receives a transient
`mcp_servers.pocket` thread configuration override. Global CLI configuration and
the user's model, reasoning effort and coding mode stay unchanged. Disconnected
users keep coding access and get guidance to reconnect for app-data questions.

These sessions use the same write approval gate as Ask. Switching a coding
thread to full access never approves a pending Pocket write, and session-wide
approval is rejected for Pocket operations. Agents receive instructions to use
app tools directly for data tasks instead of discovering files, credentials or
database locations. Coding tasks still use their usual development tools.

`pocket_money_summary` exposes Money's existing report overview in one call:
totals, categories, comparison period and top expenses. The response specifies
the date range, home currency and integer minor-unit amounts. Notes tools explain
that `category` is the folder path returned by `pocket_notes_folders`.

## Inside Pocket Hub

Pocket Hub (the native app for the Mac, iPhone and iPad) shows Pocket apps in web views
and puts `window.pocketHub` in each app's page, on the app's own address only. The same
`/pocket-ask.js` gives every Pocket app `window.pocketApp`:

```js
// What needs the person: the hub's Activity panel, its sidebar badge and the Dock.
// Does nothing outside the hub (apart from an installed web app's badge).
window.pocketApp?.report({
  count: 3,                       // the badge
  status: '1 syncing',            // what's busy, or null
  items: [{ id: 'ATH-12', title: 'Fix the login', detail: 'Assigned to you',
            state: 'needs-you',   // needs-you | working | failed | unread | done | info
            url: location.origin + '/issue/ATH-12', at: '2026-11-18T09:00:00Z' }],
  open: id => navigate(`/issue/${id}`), // show one without a reload
})

// The app's own ways, when the shared ones don't fit (a router basename, workspaces).
window.pocketApp?.handle({
  navigate: url => true,          // show this page in place; false lets the hub load it
  toggleSidebar: () => true,      // the hub's App Sidebar shortcut; false if there's none
})
```

Without `handle`, a link from another app follows React Router's history (every Pocket
app's router) and the sidebar shortcut presses the `Hide the sidebar` / `Show the sidebar`
button. `pocket-app-ready` is dispatched on `window` once `pocketApp` is there.

The web Hub (hub.bjelke.org in a browser) shows apps in frames instead, so there the
script talks to it with `postMessage` (Hub `docs/widgets.md`, "Live events"):

```js
// The badge on the app's icon and tab in the web Hub too: report({ count }) also posts
// the number to the parent frame; the Hub accepts it only from that tab's frame.
window.pocketApp?.report({ count: 3 })

// One of this app's events happened for the person (the Hub sends no payload).
// A cue to refresh from your own API, never data: any page that frames you could send it.
const stop = window.pocketApp?.onEvent(ev => reload())   // ev = { id, topic, subject, created_at }
stop?.()
```

`scripts/sync-sdk.py --app <name>` copies the SDK snapshot (this script included) into
just those apps.
