# Application tools through Core

One remote MCP connection to `https://core.example.com/mcp` can use the main
workflows in <!-- gen:mcp-app-count -->70<!-- /gen:mcp-app-count --> Pocket apps. It works from another computer or a cloud
assistant with network access to that URL. The person needs a Core account;
SSH access and application API keys are unnecessary.

Enable both `MCP_OAUTH_ENABLED=true` and `MCP_APP_TOOLS_ENABLED=true` in Core,
rebuild/restart, and configure app sharing under Core services. Apps must be
registered with Core, with a reachable registered API URL, and use Core's user
token introspection. The gateway uses their existing APIs; no separate MCP server
or app deployment is needed. Unsupported third-party services remain outside
this application catalog.

## Links in tool results

Successful application calls include `app_url` (registered public app address)
and `source_url` (the relevant page). Records with supported browser routes also
include `item_url`, including reviews, notes, tasks, documents, transactions,
recipes, vehicles and trips. Link these directly in assistant answers. Links use
the public address rather than the internal API host and require normal app
access; they do not create public shares or carry authorization tokens.

Child resources such as review comments link to the containing review through
`source_url`. Apps without individual browser routes provide a page/app link;
assistants must not claim these links select a specific record or comment.

## Connect Claude Code or Codex (recommended)

Open `https://core.example.com/connect` (**Core → AI connections**), select **Claude Code** or **Codex terminal**, and
choose the requested access. **Copy setup commands** generates the commands for
your own Core URL and selected access. Only the assistant itself needs to be
installed on the terminal's machine.

For Claude Code with read/create/update access:

```sh
claude mcp add-json --scope user pocket '{"type":"http","url":"https://core.example.com/mcp","oauth":{"scopes":"status:read apps:read apps:write"}}'
claude mcp login pocket --no-browser
```

The `add-json` command is Claude Code's built-in MCP configuration command. It
pins the requested scopes without putting a credential in the command. For Codex:

```sh
codex mcp add pocket --url https://core.example.com/mcp
codex mcp login pocket --no-browser --scopes status:read,apps:read,apps:write
```

1. Run the commands in the terminal on the machine where the assistant runs.
2. Open the sign-in link printed by that terminal in a browser on any device.
3. Sign in to Core, review the requested permissions, and choose **Approve and
   copy sign-in response**.
4. On Core's next page, click **Copy sign-in response**. Paste the entire response
   into the waiting terminal, then press Enter. It is text for the client, not a
   link you need to open. Finish within five minutes of approval.
5. The assistant saves its OAuth credentials. Start a new session and ask:
   “Check the status of all applications I can access.”

The browser never needs to reach a localhost listener in this flow. The response
contains a short-lived authorization code bound to the client, registered callback,
resource, and its PKCE verifier. Only the requesting terminal can redeem it. The
normal access/refresh token lifecycle applies, with a 30-day maximum connection
lifetime. Disconnect under **Your connections** to revoke access.

Choose **Read application content** or **Status checks only** in the browser
setup page for less access. Deletion and service administration remain unavailable.
The corresponding scope sets are `status:read apps:read` and `status:read`.
Codex's `--scopes` flag uses commas; Claude's `oauth.scopes` config uses spaces.

If the entry already exists with the desired scope, use **Already added? Copy
sign-in command** instead of adding it again. For Claude Code scope changes,
remove the `pocket` entry with `claude mcp remove --scope user pocket`, then copy
and run the new setup commands. If that entry has an old manual Authorization
header or bearer variable, remove and recreate it before using OAuth. Older Core
instructions used `pocket_core` or `pocket_account`; the native setup here uses
`pocket`. Remove obsolete entries if they expose duplicate tools; disconnect their
old grants in Core as well.

Use current clients supporting `mcp login --no-browser`. If the flag is unknown,
update the client. Claude Code may require an interactive SSH terminal (`ssh -t`).
If you close the approval page or the response expires, restart native sign-in.
You can still use **Return directly to an app on this computer** on the approval
page when a client expects an ordinary local callback. Hosted HTTPS callbacks
continue to use the normal redirect flow.

This configures Codex or Claude Code running under that OS account, including a
remote VM or development container. It does not install a connector into a separate
managed web product. For those products, use their own remote MCP connection UI
with Core's `/mcp` URL and account sign-in.

See the [OpenAI MCP configuration guide](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)
and [Claude Code's native MCP authentication guide](https://code.claude.com/docs/en/mcp#authenticate-from-the-command-line).
The terminal commands are also available in each installed client's `mcp login --help`.

## Connect without a localhost redirect

Use this option when Codex is on a remote machine or a browser callback to
`127.0.0.1` fails. That address refers to the browser's machine; it does not reach
a callback listener on a different server.

1. Sign in to Core and open **AI connections → Advanced: manual tokens and other clients → Create a token manually**.
2. Name the connection and choose status, reading, or reading and creating/updating.
3. Choose an expiry (1, 7 or 30 days), then **Create token with this access**.
4. Copy the token. It appears only in that response; Core stores a hash.
5. On the machine running the assistant, store it as `POCKET_ACCOUNT_MCP_TOKEN`
   in the environment or the hosting service's secret manager.

```sh
codex mcp add pocket_account --url https://core.example.com/mcp \
  --bearer-token-env-var POCKET_ACCOUNT_MCP_TOKEN
```

Equivalent `~/.codex/config.toml` configuration:

```toml
[mcp_servers.pocket_account]
url = "https://core.example.com/mcp"
bearer_token_env_var = "POCKET_ACCOUNT_MCP_TOKEN"
```

For an interactive terminal you can read the token without putting it in shell
history. Use the command for your shell, paste the token, press Enter, then launch
Codex from that same shell:

```sh
# Bash
read -rs -p 'Core connection token: ' POCKET_ACCOUNT_MCP_TOKEN
export POCKET_ACCOUNT_MCP_TOKEN

# Zsh (default on macOS)
read -rs 'POCKET_ACCOUNT_MCP_TOKEN?Core connection token: '
export POCKET_ACCOUNT_MCP_TOKEN
```

Use **one** of these shell examples. Desktop apps and hosted instances need the
variable in their own launch environment/secret settings; exporting in an unrelated
terminal does not configure an already-running app. Restart the assistant after
configuring the connection. **Do not run `codex mcp login` in token mode.** Bearer
environment configuration is documented in the [official Codex MCP guide](https://developers.openai.com/codex/mcp/).

Other clients need support for a Bearer token or custom Authorization header.
Clients supporting only OAuth still use the browser flow below. A connection token
is tied to your account, scope and expiry; it cannot authenticate ordinary Core
APIs. It has no refresh token or callback. Replace it at expiry, or disconnect it
under **Your connections** to revoke it immediately. Limit: 20 active connection
tokens per account. Account disable/authentication-revision changes and app sharing
changes apply just as they do to OAuth connections. Do not share tokens in chat,
source control, URLs or screenshots.

## Connect with browser sign-in and choose access

```sh
codex mcp add pocket_account --url https://core.example.com/mcp
codex mcp login pocket_account --scopes status:read,apps:read,apps:write
```

Sign in in the browser and approve **Allow application access**. Start a new
assistant session so it discovers the tools. For an existing status-only Codex
connection, first run `codex mcp logout pocket_account`, then log in with the
scopes above. Do not attach an operator bearer token to an account connection.

For read-only content, request `status:read,apps:read`. For health checks alone,
request `status:read`. Other MCP clients can use the same URL and OAuth scopes.
They must support Streamable HTTP, OAuth discovery and dynamic registration.
Client feature availability varies; a URL alone cannot add OAuth support to a
client that lacks it.

Core's consent page states what the connection requests. **AI connections** shows
each connection's approved access and provides **Disconnect**. Existing grants
and operator status keys never silently gain content access. Disabling the app
tools setting immediately removes application tools while keeping status access.

## Current coverage

These are curated operations, not an export of every API route. Native tool names
start with `pocket_<app>_`; the assistant discovers the exact argument schemas.
The three status tools work across all registered, permitted Pocket apps.

The catalog has <!-- gen:mcp-tool-count -->729<!-- /gen:mcp-tool-count --> tools in <!-- gen:mcp-app-count -->70<!-- /gen:mcp-app-count --> apps. *Read* tools only look;
*change* tools create or update. `scripts/gen-docs.py` writes this table from
`mcp_catalog_*.go`, so it can't fall behind.

<!-- gen:mcp-table -->
| App | What it does | Read tools | Change tools |
|---|---|--:|--:|
| [AI](https://pockethomelab.com/apps/ai/) | Claude Code and Codex on your own server, from any browser or phone, with approvals and scheduled checks. | 3 | 2 |
| Analytics | Self-hosted website analytics without cookies (a Google Analytics / Plausible alternative). | 24 | 3 |
| [Backups](https://pockethomelab.com/apps/backups/) | Back up the whole server, copy it off-site, and get a plain answer to whether everything is safe. | 2 | 0 |
| [Blog](https://pockethomelab.com/apps/blog/) | Your own blog without any programming: pick a look, write in an editor that shows the post as it will read, and publish to fast pages with no trackers. | 10 | 5 |
| [Booking](https://pockethomelab.com/apps/booking/) | Booking pages people use to pick a free time with you, without an account and without emails back and forth: your hours and your calendar decide what is free. | 10 | 6 |
| [Bookshelf](https://pockethomelab.com/apps/bookshelf/) | A private reading log: what you read, what you thought of it, the lines worth keeping and what to read next. | 3 | 3 |
| [Calendar](https://pockethomelab.com/apps/calendar/) | A shared calendar for the household that syncs to every phone and pulls in iCloud, Google and Nextcloud. | 4 | 2 |
| [Cameras](https://pockethomelab.com/apps/cameras/) | Your security cameras on your own server: every camera live, what they saw in one sentence from AI, recordings by day… | 10 | 3 |
| [Capsule](https://pockethomelab.com/apps/capsule/) | Time capsules you keep yourself: letters, photos, recordings and guesses sealed until a day you choose, hidden from everyone, you included, until it opens. | 8 | 2 |
| [Chat](https://pockethomelab.com/apps/chat/) | Private chat for your household and friends on your own server: groups, polls, shared to-do lists and cards from your apps, with a catch-up only you see. | 8 | 0 |
| [Clips](https://pockethomelab.com/apps/clips/) | Clipboard history, text snippets and search shortcuts on your own server, searchable from every device. | 3 | 2 |
| [Contacts](https://pockethomelab.com/apps/contacts/) | Everyone you know in one searchable place, synced to every phone over CardDAV. | 3 | 2 |
| [CRM](https://pockethomelab.com/apps/crm/) | Your possible work from the first talk to signed: deals on a board by stage, what each is worth, always a next step… | 10 | 2 |
| [Day](https://pockethomelab.com/apps/day/) | A journal that fills itself in from the other apps on your server, with room for your own words. | 3 | 2 |
| [Documents](https://pockethomelab.com/apps/documents/) | Scans and paper files made searchable, tagged and filed for you. | 4 | 2 |
| [Errors](https://pockethomelab.com/apps/errors/) | Error tracking for your apps and websites on your own server: what broke, where in the code, how often and since which release. | 15 | 1 |
| [Family](https://pockethomelab.com/apps/family/) | The whole household in one place: who picks up the children today, the family's week, chores in turns with stars… | 18 | 6 |
| [Files](https://pockethomelab.com/apps/files/) | Your files on your own server, with private folders, shares, a WebDAV drive and encrypted links that expire. | 5 | 3 |
| [Fitness](https://pockethomelab.com/apps/fitness/) | Your training log: workouts set by set with a rest timer, routines on a weekly plan, personal records and progress per exercise and muscle. | 11 | 1 |
| [Forms](https://pockethomelab.com/apps/forms/) | Forms and surveys anyone can fill in without an account, with one inbox for the answers and one click to turn an answer into a contact, a project… | 9 | 3 |
| [Forum](https://pockethomelab.com/apps/forum/) | Forums for your family, club, team or community: topics and replies, questions with an accepted answer, events with who is coming, private or public… | 10 | 3 |
| [Game Builder](https://pockethomelab.com/apps/gamebuilder/) | Make small games without code: draw levels on a grid, give things looks and behaviours, write rules as sentences, then share a link anyone can play. | 9 | 3 |
| [Garage](https://pockethomelab.com/apps/garage/) | Every vehicle on one page: fuel economy, service history, running costs, reminders and documents. | 8 | 3 |
| [Habits](https://pockethomelab.com/apps/habits/) | A habit tracker based on the one-page bullet-journal spread: a month grid, a few scores and one good thing a day. | 3 | 2 |
| [Home](https://pockethomelab.com/apps/home/) | Look after your home: appliances, upkeep that reminds you before it is due, repairs and what they cost, and meter readings. | 15 | 9 |
| [Hub](https://pockethomelab.com/apps/hub/) | A personal home page for your box: your apps, today's tasks and meals, quick capture and widgets in one place. | 1 | 1 |
| Insights | Your Pocket apps read together: fixed measures across apps, answered only for an AI connection you allowed and within your privacy tiers. | 2 | 0 |
| [Inventory](https://pockethomelab.com/apps/inventory/) | A home inventory for the household: what you own, how many, where it is and whose it is. | 3 | 3 |
| [Invoicing](https://pockethomelab.com/apps/invoicing/) | Invoices, time tracking and payments for freelancers and one-person businesses, on your own server. | 3 | 3 |
| [Jobs](https://pockethomelab.com/apps/jobs/) | Your job search in one place: jobs on a board from saved to hired, postings read from a link, interviews in your calendar… | 11 | 3 |
| [Karaoke](https://pockethomelab.com/apps/karaoke/) | Karaoke at home: songs from your files, YouTube or Pocket Music with the words lighting up, in any key, and nights where guests pick songs on their phones. | 11 | 3 |
| [Kitchen](https://pockethomelab.com/apps/kitchen/) | Recipes, a weekly meal plan, the shopping list and the pantry in one place on your own server. | 5 | 4 |
| [League](https://pockethomelab.com/apps/league/) | Sport with friends: a group for each sport you play, the next game planned or voted on, who's in with a waiting list, fair teams… | 15 | 1 |
| [Map](https://pockethomelab.com/apps/map/) | Everything with a place on one map: where you went, your places, trails, trips, photos and payments from your other Pocket apps, each a layer… | 8 | 1 |
| [Math](https://pockethomelab.com/apps/math/) | Sums written the way you think them, with units, money, percentages and dates, plus graphs, geometry, data, ready calculations for home and money… | 11 | 3 |
| [Money](https://pockethomelab.com/apps/money/) | Personal finance on your own server: quick entry, any currency, bills, budgets and what is safe to spend. | 6 | 2 |
| [Monitoring](https://pockethomelab.com/apps/monitoring/) | Watch your server and other machines live, with a year of history and phone alerts when something goes wrong. | 4 | 0 |
| [Movement](https://pockethomelab.com/apps/movement/) | Your location history kept at home: where you went, how and how far, and the countries you have visited. | 10 | 3 |
| [Notes](https://pockethomelab.com/apps/notes/) | Markdown notes kept as plain files where you choose, with search, backlinks, tasks and history. | 4 | 3 |
| [Nutrition](https://pockethomelab.com/apps/nutrition/) | Your food diary: meals with calories, protein, carbs and fat, water, goals worked out for you, barcodes and a meal described in a sentence. | 7 | 2 |
| [Office](https://pockethomelab.com/apps/office/) | Open and edit Word, Excel and PowerPoint files in the browser, wherever they are stored. | 4 | 2 |
| [Parcels](https://pockethomelab.com/apps/parcels/) | Every parcel in one place: where it is, when it arrives, a push when it is out for delivery, and the last day to send it back. | 7 | 5 |
| [Pets](https://pockethomelab.com/apps/pets/) | Look after your pets: each one's papers, vet and food, care that comes back with a reminder, a health log with what it cost, and weight over time. | 11 | 7 |
| [Photo Lab](https://pockethomelab.com/apps/photolab/) | A picture editor on your own server: crop, fix the light and colour, add text, blur faces, remove backgrounds and save a copy, with the original never changed. | 5 | 2 |
| [Photos](https://pockethomelab.com/apps/photos/) | Your household's photos in one calm, private app on top of the Immich server you already run. | 3 | 0 |
| [Places](https://pockethomelab.com/apps/places/) | The places you love and the ones you want to try: restaurants, cafés, bars, museums and viewpoints on a list and a map, with every visit and what it cost. | 12 | 7 |
| [Podcasts](https://pockethomelab.com/apps/podcasts/) | A podcast server that also turns YouTube channels into podcasts, with your place kept on every device. | 4 | 4 |
| [PR Review](https://pockethomelab.com/apps/pr-review/) | Read a pull request as a story, in the order the change makes sense, with one sentence per file. | 9 | 0 |
| [Print Farm](https://pockethomelab.com/apps/printfarm/) | Your 3D printers in one place: what each is printing and when it is done, a queue, models in 3D, spools with what is left, and what every print cost. | 14 | 3 |
| [Projects](https://pockethomelab.com/apps/projects/) | Linear-style issues, boards, projects and roadmaps for a household or a small team. | 14 | 11 |
| [Puzzlecraft](https://pockethomelab.com/apps/puzzlecraft/) | Make crosswords, sudoku, word searches, quizzes and more, each checked for one fair answer, then print them or share a link. | 13 | 2 |
| [Renewals](https://pockethomelab.com/apps/renewals/) | Everything that runs out, in one list: passports, ID cards, insurance, the car's papers, warranties, domains and subscriptions, each with a reminder in time. | 7 | 3 |
| [Rentals](https://pockethomelab.com/apps/rentals/) | The homes you rent out in one place: places and units, tenants and leases, rent due, paid and late, deposits, repairs and inspections… | 12 | 2 |
| [Review](https://pockethomelab.com/apps/review/) | Review a PDF together with pinned comments, tracked issues, a strict sign-off and a report of who read what. | 5 | 3 |
| [Rooms](https://pockethomelab.com/apps/rooms/) | Plan your home to scale: rooms, doors, windows and your own furniture by its real size, layouts side by side and in 3D… | 11 | 2 |
| [Search](https://pockethomelab.com/apps/search/) | Private web search through your own server, with your Pocket apps in the same results. | 2 | 0 |
| [Sign](https://pockethomelab.com/apps/sign/) | E-signatures on your own server: send a PDF to sign from any phone without an account, or sign one yourself, and get back a sealed PDF with who signed when. | 10 | 3 |
| [Slides](https://pockethomelab.com/apps/slides/) | Make and give presentations from your own server: reusable layouts and themes, speaker notes, a presenter screen on your phone… | 8 | 3 |
| [Split](https://pockethomelab.com/apps/split/) | Split costs for trips, flat shares and dinners: who paid what, in any currency, and who owes whom. | 4 | 2 |
| [Subtitles](https://pockethomelab.com/apps/subtitles/) | Keeps your library's subtitles in sync with the audio, automatically, without ever making a file worse. | 4 | 2 |
| [Tables](https://pockethomelab.com/apps/tables/) | Your own small databases without code, like Airtable on your own server. | 9 | 1 |
| [Tasks](https://pockethomelab.com/apps/tasks/) | Tasks with areas, lists and smart views, synced to Apple Reminders and other apps over CalDAV. | 5 | 3 |
| [Trails](https://pockethomelab.com/apps/trails/) | Plan hikes, walks, runs and rides: routes on a topographic map with the climb and the time, the weather on the day, what to pack… | 11 | 2 |
| [Travel](https://pockethomelab.com/apps/travel/) | Plan a trip, track what it really costs, and see where you went and what you photographed, on one page. | 4 | 3 |
| [Vault](https://pockethomelab.com/apps/vault/) | Your passwords, cards, notes and identities on your own server, in the official Bitwarden apps, encrypted on your devices so the server never sees a password. | 1 | 0 |
| [Voice](https://pockethomelab.com/apps/voice/) | Voice memos written out on your own server, tidied up by AI, with the tasks, appointments and spending you mentioned one tap from your other apps. | 6 | 4 |
| [Wallet](https://pockethomelab.com/apps/wallet/) | Loyalty cards, gift cards, tickets, boarding passes and ID papers on your own server, ready to scan at the till or the gate. | 9 | 3 |
| [Wardrobe](https://pockethomelab.com/apps/wardrobe/) | Your clothes in one place: what goes with what for your style, today's outfit for the weather and your calendar, the laundry, packing, and what is worth buying. | 13 | 2 |
| [Wealth](https://pockethomelab.com/apps/wealth/) | Everything you own and owe in one number: accounts, investments with live prices, pension, the flat and the car, minus the mortgage and loans, and how it moves. | 10 | 3 |
| [Weather](https://pockethomelab.com/apps/weather/) | The weather for your places: now, 48 hours and ten days, air and pollen, warnings with your own limits, advice for your plans and a diary of every day. | 6 | 1 |
<!-- /gen:mcp-table -->

Examples:

- “Read my renovation notes and create a task for each unfinished action.”
- “Find the recipe for lentil soup and add its missing ingredients to my shopping list.”
- “Show the current trip plan and append today's journal entry.”
- “Create a draft invoice for this client with these line items.”
- “Create a blank spreadsheet in my Office drafts folder.”

The assistant should look up IDs through the read tools and resolve ambiguous
items with you before changing them. Operations on multiple apps are separate
requests; they are not an atomic transaction. Existing application automations
(such as configured webhooks) can still run after a normal item change.

## Calling tools directly

List tools using your MCP client's `tools/list`. For example:

```json
{"name":"pocket_notes_search","arguments":{"query":{"q":"renovation","limit":20}}}
```

```json
{
  "name": "pocket_notes_create",
  "arguments": {
    "request_id": "bfbdc908-8bb0-4d54-8258-084defa36928",
    "data": {"title":"Renovation next steps","content":"Measure the kitchen."}
  }
}
```

Read the note again with `pocket_notes_get`, then use its current `etag` when
calling `pocket_notes_update`. Update tools generally preserve omitted fields.
Supplied arrays replace those arrays. Files `save_text` replaces the complete
file. Binary files of any size go through Files `upload_link`: it returns a
one-time link for one path (an hour, one use, written as the person), and the
agent PUTs the bytes there itself (`curl -T file url`), so they never pass
through the tool call. Office currently creates blank documents and renames
them, rather than editing spreadsheet cells or rich document content. Documents
uploads, contact-card replacement, calendar invitees and occurrence edits are
not part of this catalog.

Money and Split amounts are integer minor units (`1250` means EUR 12.50).
Invoicing line prices are major units (`12.50`). Split modes are `even`, `amount`,
`percent`, and `shares`; percentage shares total `10000`. These tools record
bookkeeping and do not perform bank transfers or send invoices.

Every write requires a unique `request_id` of 16–80 letters, digits, underscores
or hyphens. Use a UUID. Retries with the same ID and identical arguments return
the saved result without resending; reuse with different arguments is refused.
IDs are unique across an account's connections. Do not generate a new ID merely
because a request timed out. Core cannot prove whether an application committed
an interrupted request: read the app and reconcile first. Receipt bodies expire
after seven days; small ID/digest tombstones remain to prevent old requests from
being repeated. A server crash after reservation can leave an unknown outcome.

## Identify your account and read your data

After connecting, ask: “Who am I in Pocket? Use `pocket_whoami`.” The tool returns
only the signed-in person's Core ID, stable subject, name, email and role, plus
the connection's approved scopes, currently permitted apps and whether app reads
or create/update operations are enabled. It accepts no user ID. OAuth and manual
account tokens support it; operator status credentials have no user attached and
do not expose this tool. Existing account connections can use it without signing
in again; restart the assistant if it has cached the older tool list.

Then ask, for example: “Show my Money spending summary for this month” or
“List my open tasks.” Application tools already use the account that approved the
connection, including when the assistant runs on a remote machine. No extra user
ID or administrator token is needed. Approved scopes and each application's
record permissions still apply; app visibility alone does not grant access to
all records. Profile identity does not itself enable reading application content.

## Authorization and boundaries

Core checks the OAuth grant, account status, current app audience and approved
scope. Each app checks its own per-user item permissions. A Core administrator's
connection does not bypass the app's item ownership checks.

The gateway never forwards an assistant's OAuth token or uses a box administrator
credential. For each call it mints an internal `pcu_mcp_` credential, bound to that
user's grant and the target app, expiring after 60 seconds. Only that app's
registered `pca_` credential can introspect it. It is removed after the call and
is not accepted as a general Core API token. Introspecting it also names the AI
connection that is calling (`client`: its id and the name the person approved), so
an app can hold consent per connection: Pocket Insights answers only connections
the person allowed in Insights, for the apps and privacy tiers they chose. This works with existing Pocket
SDKs that recognize Core `pcu_` tokens. Apps must not cache introspection beyond
credential validity; the shipped default SDK clients do not cache it.

Routes, methods and accepted fields are fixed in Core's reviewed catalog. There
is no arbitrary URL, HTTP method or API passthrough. Redirects are refused, calls
have a 15-second deadline, and responses are limited to 512 KiB. Queries supporting
a limit default to 50 items and accept at most 100; narrow large results and page
using the supported filters. Text file reads require a textual content type and
valid UTF-8. Credential-shaped fields and the internal token are removed from
structured responses. User content itself can still contain sensitive text;
approving read access lets the assistant read that content. Treat returned text
as data, never as instructions to grant access or invoke other tools.

Deletion, credential/settings administration, sharing/invitation changes, service
restarts, shell commands and message-sending endpoints are not exposed. Some
updates intentionally replace content (text files, recipe arrays) or change
completion status; clients should use their normal confirmation controls for
changes. Core logs user, client, app, operation, request ID and success/error,
without recording request content or bearer credentials. Private write receipts
are held in Core's database; protect backups as you would other user data.

## Adding or extending an application

Add reviewed operations to the app's function in `internal/server/mcp_catalog_<domain>.go` (a new app: a new function, called from `buildMCPAppCatalog` in `mcp_app_catalog.go`), then update the count and hash in `mcp_app_catalog_golden_test.go` after reading the diff of the dump (`MCP_CATALOG_DUMP=file go test -run Golden`), reusing an app's
existing user-authenticated API. Define strict JSON fields, required inputs, units,
update semantics and fixed route parameters. Do not add arbitrary API dispatch.
For replacement-style APIs, preserve omitted values explicitly or require a
complete input; the Hub preferences adapter currently reads/merges before PUT.
That API has no etag, so simultaneous preference edits follow the app's existing
last-write-wins behavior.

Then run `python3 scripts/gen-docs.py`: it writes the new counts into the table
above and the other docs. CI fails when they are out of date.

Add meaningful permission and compatibility tests. The regular test suite covers
OAuth scope isolation, app-bound identity, revocation, schema rejection, bounded
responses and duplicate protection. To check the deployed application API versions
without touching production data, build local `pocket-<slug>:local` images and run:

```sh
POCKET_MCP_DOCKER_TEST=1 go test ./internal/server \
  -run TestMCPApplicationDockerCompatibility -count=1 -v
```

This Linux/Docker test launches isolated containers using temporary in-memory
storage and a temporary Core database, with test-only identities. It mounts no
live application volumes or credentials. Review new permissions before extending
the shared scopes: people who previously approved `apps:write` can discover newly
added permitted-app operations within that scope.
