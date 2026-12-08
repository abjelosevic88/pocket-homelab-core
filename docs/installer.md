# Installing, updating and removing apps

An admin can install any released Pocket app with one button (**Apps → Install app**), move an
installed one to its newest release (**Update** in the same list) and take any app off the server
again (**Apps → an app → Remove app**).

The quickest way to get all of this on a fresh Linux machine is the one-command install, which sets
up Core, the installer agent, and Caddy and Tailscale for when they are switched on, in containers:

```sh
curl -fsSL https://pockethomelab.com/install.sh | sh
```

Create your account on the page it prints, and the **setup** (`/welcome`) asks three things, as on a
Pocket Box:

1. **Secure address** — Pocket's free address (`<random>.box.pockethomelab.net` from
   [Pocket Names](https://github.com/abjelosevic88/pocket-homelab-names), pointed at this machine's
   home-network address, with a Let's Encrypt certificate), your own domain on Cloudflare ("Sign in with
   Cloudflare" or an API token; `pocket.yourdomain` and `*.pocket.yourdomain` are kept pointed here), or
   only this network's addresses (`http://<this machine>:<port>`, no padlock). Settings → System
   changes it later.
2. **Your apps** — Pocket Box's bundles (`bundles.json` in pocket-homelab-box: Essentials, Office,
   Media…) and every other app one by one. Core installs them one after the other; the queue survives
   a restart of Core (choosing an address restarts it).
3. **Away from home** (optional) — Tailscale: Connect gives Tailscale's sign-in link; a machine that
   already runs Tailscale is left alone.

The same choices as flags, for scripts (a new install): `--address pocket|plain`,
`--cloudflare-token T --cloudflare-domain example.com [--cloudflare-name pocket]`,
`--bundle essentials,media`, `--apps notes,money`, `--admin-email you@example.com` (the apps make it
their admin; to install before anyone has an account, the script asks Core for a one-time key per app,
`pocket-core enrollment-key <slug>`, as the Install button does: the shared registration key never leaves
Core, and an app whose first try at registering fails still gets in on a later try) and `--tailscale-key tskey-auth-…`.

How the address switch works: the installer agent serves the same address API as the Pocket Box's
address service on a second socket (`INSTALLER_ADDRESS_SOCKET`, Core's `BOX_ADDRESS`), plus
`/v1/tailscale`. Once the name's certificate is there it writes `caddy/Caddyfile` and `caddy/tls`
(every app at `https://<app>.<name>`, one wildcard certificate) and starts Caddy (compose profile
`proxy`), sets `BASE_URL`, `SECURE_COOKIES`, `INSTALLER_PUBLIC_URL`, `COMPOSE_PROFILES` and
`POCKET_ADDRESS` in `.env` and starts Core again, then moves every installed app's compose file to its
new address and starts it again (it registers with Core under it). Going back to this network's
addresses undoes it and gives a Pocket name back. Its state is in `~/pocket/address` (secrets in
`private/`, 0700); it renews the certificate 30 days before it ends. Caddy needs ports 80 and 443.

**On a VPS (tailnet mode).** When the machine has no home-network address (or with `--tailnet`),
Pocket joins your tailnet as a device of its own: the script prints Tailscale's sign-in link (or
uses `--tailscale-key`), waits for you to approve it, then gets Pocket's free address pointing at
that device's tailnet address. Caddy runs inside Pocket's Tailscale container (`network_mode:
service:tailscale`), so it takes none of the machine's ports and sits fine next to a web server that
already runs there; until there is a name it also serves Core and each app on their own port over
plain http on the tailnet address. A `pocket-private` firewall rule (Docker's `DOCKER-USER` chain)
keeps the ports Pocket's containers publish off the internet. `.env` keeps it as `POCKET_TAILNET=1`.

With your own domain elsewhere, and ports 80/443 open to this machine:
`sh -s -- --domain example.com --email you@example.com` (Caddy gets a certificate per app over HTTP).

The script lives in [`deploy/install.sh`](../deploy/install.sh) (`--help` lists its options); the
rest of this page explains the parts. Core stays unprivileged: the Docker work
is done by the **installer agent**, `pocket-core installer`, which runs on the Docker host as the user
who owns the app folders and answers Core on a unix socket.

## The app catalog

The list of installable apps is **one signed file**, not a crawl of GitHub:
`https://github.com/abjelosevic88/pocket-homelab-core/releases/download/catalog/apps.json`
(also at `https://pockethomelab.com/apps.json`). Per app it carries the newest version, the release
image **pinned by digest**, the platforms the image is built for (`linux/amd64`, `linux/arm64`, …),
what the stack asks of the host (Docker socket, host network, devices, host folders, extra
containers — shown as chips before Install), the name, category, icon and web page, and the
`docker-compose.yml` + `.env.example` of that release.

- **Signed.** The file is an envelope `{"format":"pocket-apps/1","key_id","signature","catalog"}`;
  the ed25519 signature covers the exact bytes of `catalog`. The agent trusts the official key built
  into Core (`internal/appstore`) plus any in `INSTALLER_CATALOG_KEYS`; anything else is refused,
  and a catalog that fails the check is never used. If the download fails, the last good copy holds.
- **Built by CI.** `.github/workflows/catalog.yml` runs every 30 minutes: `pocket-core catalog build`
  reads each `pocket-homelab-*` repo's newest `vX.Y.Z` tag and compose file, asks ghcr.io for the
  tag's digest and platforms, merges the website's names/categories/icons, signs with the
  `CATALOG_SIGNING_KEY` secret and uploads `apps.json` to the `catalog` release (only when a release
  changed). An app whose newest tag has no image yet keeps its previous entry until CI has built it.
- **By hand:** `pocket-core catalog verify [url|file]` checks a catalog and lists it;
  `pocket-core catalog keygen <id>` makes a key pair for your own catalog (serve it anywhere, point
  `INSTALLER_CATALOG_URL` at it, add the public half to `INSTALLER_CATALOG_KEYS`).
- `INSTALLER_CATALOG_URL=github` switches back to reading the repos straight from GitHub (the
  pre-0.31 behaviour: newest tag via git's ref advertisement, files from raw.githubusercontent.com,
  repo list cached 15 min; no digests, platforms or requirements).

## What Install does

1. Finds the app in the catalog and checks its image exists for this machine's platform.
2. Writes `INSTALLER_APPS_DIR/<container_name>/` from that compose file:
   - the image pinned to the release and its digest (`:0.4.5@sha256:…`), `build:` dropped;
   - every published port moved to a free host port from `INSTALLER_PORTS`;
   - `BASE_URL` (from `INSTALLER_PUBLIC_URL`), `TZ`, `SECURE_COOKIES`, `ADMIN_*`, and Core's
     `CORE_URL` / `CORE_REGISTRATION_KEY` / `CORE_APP_URL`; `host.docker.internal:host-gateway`;
     `/usr/share/zoneinfo` mounted read-only;
   - the app's own service hardened: `cap_drop: [ALL]` and `security_opt: [no-new-privileges:true]`
     (Pocket images run as a non-root user and need no Linux capabilities). A service whose compose file
     asks for something itself (`cap_add`, `privileged`, its own `cap_drop`/`security_opt`, `user: 0`,
     like Pocket Monitoring's drive health or Pocket Network's ping) is left exactly as written; helper
     services (guacd, Gotenberg…) too;
   - `.env` (mode 600) with the admin's email, a random `ADMIN_PASSWORD`, a one-time enrollment key for
     this app's slug (never the shared registration key; it is spent on the first registration) and a
     fresh random value for every secret-looking variable the stack reads (the samples' defaults are
     public);
   - relative bind-mount folders created first, so Docker doesn't make them root-owned.
3. `docker compose pull` + `up -d` with a clean environment (the agent's own variables never reach
   compose), then waits for `/healthz`. If anything fails, it stops the stack and moves the folder to
   the archive as `…-failed`, so the server is left as it was.
4. With `INSTALLER_CADDYFILE` (and a `{slug}` address): appends a site for the public host (`import` of `INSTALLER_CADDY_IMPORTS`,
   `reverse_proxy` with `flush_interval -1`), writes the file **in place** (Caddy's container mounts the
   single file, so a new inode would go unseen), validates, reloads, and restores the old file if Caddy
   refuses. If the container still serves a stale copy it is restarted once. A backup
   `Caddyfile.bak-installer-<slug>-<time>` is kept.
5. Core waits for the app's first start: registering creates its service entry (paired phones get it),
   its *Sign in with Pocket Core* client and its app links (approved on first registration).

## Install options

A few apps ask a question before Install; Core declares them per slug in
`internal/installer/options.go` (`OptionsFor`). Pocket Photos asks **Where your photos live**
(`LIBRARY_DRIVER`, default `native`):

| Choice | Value | Compose profiles |
|---|---|---|
| Pocket library (built in, no extra containers) | `native` | none |
| Immich, installed with Photos | `immich-bundled` | `immich` |
| Immich I already run | `immich-external` | none |

The catalog (`GET /api/v1/installer`) lists an app's questions as `options: [{key, label, help, default,
choices: [{value, label, text, facts, profiles}]}]`; Install shows them as cards before it starts and
sends `POST /api/v1/installer/install {slug, options: {"LIBRARY_DRIVER": "immich-bundled"}}`, which reaches
the agent as `POST /v1/install {…, "options": {…}}`. Values are checked against the choices (400
otherwise; a missing answer takes the default). Each answer is written to the app's `.env`
(`LIBRARY_DRIVER=…`) and `COMPOSE_PROFILES` is set from the chosen choice's profiles, replacing what the
release's sample `.env` says. Without `options` an install does exactly what it always did (the sample
`.env` decides: Photos then starts its bundled Immich). A restore (`restore_from`) ignores options: the
app keeps the settings it had.

## Add-ons on demand

An app may ask Core to switch on (or off) an optional part of its stack that Core declared for it
(`AddonsFor` in `options.go`): Pocket Photos' `immich` add-on is the compose profile `immich` plus
`IMMICH_URL=http://immich-server:2283` and `IMMICH_BUNDLED=auto` in `.env` when switched on. The app
asks with its own token (SDK `RequestAddon` / `AddonStatus`):

- `POST /api/v1/apps/self/addons/{name} {"enable": true|false}` → `202 {"addon", "state", "message"}`
- `GET /api/v1/apps/self/addons/{name}` → `200 {"addon", "state", "message"}`

`state` is `installing`, `removing`, `ready`, `absent` or `failed`. An add-on Core doesn't declare for the
calling app answers `404` with `addon` set (a Core without these routes answers a plain 404, which the
SDK returns as `ErrAddonsUnsupported`). Refusals (no agent, installs switched off, another job for the
app) carry the same shape with `state: failed`. Admins see the add-ons that are on in the app's page
(`GET /api/v1/apps/{slug}/addons`).

Core passes it to the agent as `POST /v1/addon {"slug", "addon", "enable", "profile", "env", "url"}` /
`GET /v1/addon?slug=&addon=[&profile=&url=]` (a Pocket Box's agent answers the same shape). The agent finds
the app's folder like Restart does, edits its `.env` (`COMPOSE_PROFILES` plus the add-on's lines, every
other line kept) and, as a job of its own (one at a time with installs), runs `docker compose pull` +
`up -d` with a clean environment, which recreates the app with the new `.env` (a restart wouldn't), then
waits for the app's `/healthz`. Switching off drops the profile, removes the profile's containers
(`--profile <p> rm --stop --force <services>`; compose doesn't count them as orphans) and runs
`up -d --remove-orphans`; the `.env` lines stay and **volumes and folders are never deleted**. The last
answer per add-on is kept in the app's folder (`.pocket-addons.json`); `GET` reports a switch on its
way, a failure of the last 15 minutes, else what the folder shows (the profile in `.env` and its
containers running), so it says something sensible after Core or the agent restarted.

## Bringing back a removed app's data

Remove never deletes data: the app's folder goes to the archive whole. When you install that app
again, the list offers **Bring back your data from <date>** (on by default) for the newest archived
folder (`<folder>-<YYYYMMDD-HHMMSS>`, failed installs excluded). With it, Install:

- copies the archived data folders the new release uses (its relative bind mounts, e.g. `./data`)
  into the new folder; **the archive stays as it is**;
- keeps the archived secrets (values from the old `.env` and literal values in the old compose
  file) for every variable the new `.env` sets, because apps encrypt stored passwords and tokens
  with them; Core's registration key is always the current one;
- leaves out the app's old Core token (`core.token`, `core.token.oidc.json`): Core deleted it on
  removal and apps never re-enroll on their own when it is refused, so the new install registers
  afresh (new sign-in client, app links approved again).

Untick it to start empty. Agent API: `POST /v1/install` with `"restore_from": "<archived folder name>"`;
the catalog lists the newest archive per app as `archive: {name, saved_at}`.

## Addresses: a domain, or just ports

`INSTALLER_PUBLIC_URL` is a template:

- `https://{slug}.example.com` — each app gets its own name; with `INSTALLER_CADDYFILE` the agent
  adds the HTTPS site for it.
- `http://192.168.1.20:{port}` — **no domain needed**: each app is opened on its own host port on
  this machine (`{port}` is the free port it got). Nothing is added to a proxy, and cookies are not
  marked Secure (plain http). Use the machine's Tailscale name instead of the LAN address to reach
  the apps from anywhere on your tailnet.

## What Update does

The list marks installed apps whose registered version is older than the catalog's. **Update**:

1. finds the app's container and compose project like Remove does, and its `image:` line for the
   release image;
2. refuses apps that follow a moving tag (`latest`, `edge` — something else keeps those current),
   are built from source on this server (`build:`), or run the image more than once;
3. downloads the new image while the old version still runs;
4. **backs up the data**: stops the app and copies its data folders (the stack's relative bind
   mounts, e.g. `./data`) to `INSTALLER_ARCHIVE_DIR/updates/<container>/<time>-<old version>/`,
   with the compose file. Host folders mounted by absolute path (media, documents) are not copied;
   named volumes are reported, not copied. It refuses to start without room for the copy. The
   newest 3 backups per app are kept;
5. rewrites **only the image line** to `:<new version>@<digest>` (comments and everything else
   stay) and starts the app; the new version migrates its database on start;
6. waits for `/healthz`. If the new version does not come up, it stops it, moves the data it left
   to `…-<new version>-failed` (kept for reading), copies the backup back, restores the old line
   and starts the old version, so the old version never meets a database it doesn't know;
7. Core waits for the app to register with its new version (health checks are paused meanwhile).

### On a Pocket Box, and on your own NixOS

A Pocket Box's installer (`modules/installer.py` in pocket-homelab-box) updates an app by building its
newest release from the box's release flake into a Nix profile of the app's own
(`/nix/var/nix/profiles/pocket-apps/<slug>`) while the app keeps running. Then it stops the app, copies
`/var/lib/pocket-<slug>` aside, starts the newer of the profile and the system's build, waits for
`/healthz`, and on failure puts the earlier build and the data back.

The same installer runs Pocket on someone's own NixOS (`nixosModules.pocket`; its `/v1/status` has
`source: "nixos"`). Apps Core installs there live in those profiles too, so `nixos-rebuild` never
undoes an install or an update. Apps listed in the machine's own configuration are not Core's: the
catalog marks them `managed: "nix"` with `managed_note` saying what to do instead, Core shows them
as "In your NixOS config" (or "Add in NixOS" for apps that need services only a rebuild sets up), and
the installer refuses Update and Remove for them (403).

## Apps that update themselves (Pocket AI)

Some apps run as a program on the machine, not in a container: Pocket AI starts Claude Code and Codex
as you, with your files and logins. Their repos have no `docker-compose.yml`; each release carries one
archive per platform instead (`<program>_<tag>_<os>_<arch>.tar.gz`). The catalog lists them under
`binaries` (a separate list, so older Cores never offer them for a docker install): version, program
name and, per `os/arch`, the file's address, SHA-256 and size.

Core reads that list itself (the official catalog, or `INSTALLER_CATALOG_URL` /
`INSTALLER_CATALOG_KEYS` when set in Core's own environment) and shows these apps on the Apps page.
Not installed: **Get it** opens the download page; set it up once by hand. Installed: the app asks
Core about once a minute, with its own app token:

- `GET /api/v1/apps/self/update?os=&arch=&version=&managed=` → `{latest, program, file, apply, target}`.
  `managed` says why this copy cannot replace itself (a Pocket Box builds it into the system, a
  development build, no write access, not run by systemd/launchd); Core shows that instead of Update.
- `POST /api/v1/apps/self/update {state: downloading|installed|failed, message}` reports progress.

**Update** (or the nightly pass) marks the update as asked for; on its next check the app downloads the
file, checks the SHA-256, runs the new program once (`--version`), keeps the old one as
`<program>.bak-<version>`, moves the new one in place and restarts once no agent is working. The job on
the Apps page follows its reports and ends when the app registers again with the new version. An app
too old to ask (Pocket AI before 0.104.0) shows "update it by hand once".

## Automatic updates and notifications

Settings → Box → **Install and remove apps** (admins):

- **Update apps automatically** (off by default): once a night at the **Update time** (this server's
  clock, 04:00 by default) Core reads the catalog and runs Update for every app the installer can update,
  one after the other: same backup, rollback and checks as the button. Apps that follow a moving tag or
  are built from source are never touched. It runs inside Core in the background; no page needs to be open.
- **Notify me about app updates** (on by default): one notification for each update, each failed
  update (the app is back on its old version with its data) and each new version that was not applied
  (automatic updates off, or an app that has to be updated by hand), once per version, collected into
  one message per night. The same notices go on the event bus as `core.app.updated`,
  `core.app.update_failed` and `core.apps.updates_available` (source `core`, admins and Pocket Flows).
- **Send notifications to**: an ntfy topic URL (`https://ntfy.sh/my-topic`; Title/Priority/Tags
  headers) or an Apprise API URL (`…/notify/<key>`); `user:password@` becomes Basic auth. Empty = the
  server's `NOTIFY_URL`. On a box with Pocket Alerts: `http://host.docker.internal:8096/alerts`.
  **Send test** sends one now.
- **Check now** runs the nightly pass immediately (`POST /api/v1/installer/check-updates`).

### Inside each app

Every app's shared script (`sdk/ask-widget.js`, served by the app as `/pocket-ask.js`) asks Core
`GET /api/v1/update-notice/{slug}` with the person's Core cookie (at most once an hour per app, cached in
the page's localStorage). Admins hear `{shown: true, update: {name, current, latest, can_update, note},
path}` when the catalog has a newer release; everyone else hears `{shown: false, reason}` (`signed_out`,
`not_admin`, `up_to_date`). The app then shows a small card bottom-left: "Pocket Notes 0.21.0 is
available · You have 0.20.2 · **Update** / Later". Update opens the app's page in Core
(`/apps/{slug}?update=1`), whose **Update now** runs the same update as the catalog's button; apps Core
can't update say how instead (the installer's note). Later hides the card for that version for 3 days.
Apps that show their own version can listen for `pocket-update-available` (detail = the update or
null) or read `window.pocketUpdate`; `pocket-update-refresh` asks Core again now.

## What Remove does

1. Finds the app's container by the port Core reaches it on (or `pocket-<slug>`), and its compose
   project from Docker's labels. It refuses when the project also runs another app, when another
   project was started from the same folder, or when the folder is outside `INSTALLER_APPS_DIR` —
   those are removed by hand.
2. `docker compose down --remove-orphans`, then moves the whole folder, data included, to
   `INSTALLER_ARCHIVE_DIR/<folder>-<time>`. Nothing is deleted. Images stay.
3. Removes the public host from the Caddyfile (a site that also serves other hosts only loses that
   address), with a backup.
4. Reports files in `INSTALLER_LEFTOVER_FILES` that still mention the app (dashboards, tunnels…).
5. Core unregisters the app: service entry, sign-in client, webhooks, app links. Health checks are
   paused for it meanwhile, so no "app down" event fires.

Pocket Core itself (and anything in `INSTALLER_PROTECTED`) is never removed. An app the agent can't
find (one that runs outside Docker) can still be removed from Core only.

## Switching it off

- **Settings → Box → Install and remove apps** (admins): off hides *Install app*, and *Remove app* goes back
  to only unregistering the app from Core. Stored in Core's settings (`installs_off`).
- **`INSTALLER_ENABLED=false`** in Core's environment: off for good on that Core; the switch shows greyed out.
- No `INSTALLER_SOCKET` (or no agent running): the feature doesn't exist there at all.

## Setup

### In containers (what install.sh writes)

The agent ships as its own image, `ghcr.io/abjelosevic88/pocket-homelab-core-installer:<version>`
(Core's binary plus the docker CLI and compose plugin). It runs next to Core with the Docker socket,
host networking (to see free ports and check new apps on 127.0.0.1) and the apps folder mounted at
the **same path** inside and out. It runs as root (the socket is root-equivalent anyway) so it can
hand each new app's data folders to the uid the Pocket images run as (`INSTALLER_APP_OWNER`,
1000:1000) and the folder, compose file, `.env` and its socket to you (`INSTALLER_FILES_OWNER`,
the uid Core's container runs as). Run as a normal user, it leaves everything owned by that user,
which only works when that user is uid 1000.

```yaml
  installer:
    image: ghcr.io/abjelosevic88/pocket-homelab-core-installer:${POCKET_VERSION}
    network_mode: host
    environment:
      INSTALLER_SOCKET: /run/pocket-installer/installer.sock
      INSTALLER_TOKEN: ${INSTALLER_TOKEN}
      INSTALLER_PUBLIC_URL: http://192.168.1.20:{port}
      INSTALLER_APPS_DIR: /home/you/pocket/apps
      INSTALLER_FILES_OWNER: ${PUID}:${PGID}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /home/you/pocket:/home/you/pocket
      - ./installer:/run/pocket-installer
```

### On the host (systemd)

```sh
# on the Docker host, as the user owning the app folders
install -m 755 pocket-core ~/pocket-core/bin/pocket-core
openssl rand -hex 32   # → INSTALLER_TOKEN, the same value in Core's environment
```

A systemd user unit:

```ini
[Service]
ExecStart=%h/pocket-core/bin/pocket-core installer
Environment=PATH=/usr/local/bin:/usr/bin:/bin
Environment=INSTALLER_SOCKET=%h/pocket-core/installer/installer.sock
Environment=INSTALLER_PUBLIC_URL=https://{slug}.example.com
Environment=INSTALLER_CADDYFILE=%h/caddy/Caddyfile
Environment=INSTALLER_CADDY_IMPORTS=tls_cf
EnvironmentFile=%h/pocket-core/installer.env   # INSTALLER_TOKEN=…
Restart=on-failure
```

Core's compose file mounts the socket's folder and gets the same token:

```yaml
    environment:
      INSTALLER_SOCKET: /run/pocket-installer/installer.sock
      INSTALLER_TOKEN: ${INSTALLER_TOKEN}
    volumes:
      - ./installer:/run/pocket-installer
```

The socket is mode 600, so Core's container user must have the agent's uid (1000 in the image).
`pocket-core installer -h` lists every setting.

## API

| Core (admins) | Agent | |
|---|---|---|
| `GET /api/v1/installer[?refresh=1]` | `GET /v1/status`, `GET /v1/catalog` | releases + which are registered here |
| `POST /api/v1/installer/install {slug, options?}` | `POST /v1/install` | starts a job |
| `POST /api/v1/apps/{slug}/upgrade` | `POST /v1/update` | starts a job: move to the catalog's newest release |
| `POST /api/v1/apps/{slug}/uninstall` | `POST /v1/uninstall` | starts a job |
| `POST /api/v1/apps/{slug}/restart` | `POST /v1/restart {slug, url}` | starts a job: `docker compose restart` of the app's own project (else `docker restart` of its container), then waits for `/healthz` |
| `GET /api/v1/apps/{slug}/logs?lines=N` | `GET /v1/logs?slug&url&lines` | `{source, lines, truncated}`: `docker compose logs --timestamps --tail N` (≤ 2000 lines, 1 MB) |
| `GET /api/v1/system` (`host`) | `GET /v1/resources` | the apps folder's disk and memory per app (`docker stats --no-stream`, kept 10 s) |
| `POST /api/v1/apps/self/addons/{name}` (the app's token) | `POST /v1/addon` | starts a job: switch an add-on on/off (see Add-ons on demand) |
| `GET /api/v1/apps/self/addons/{name}`, `GET /api/v1/apps/{slug}/addons` | `GET /v1/addon` | where an add-on stands |
| `GET /api/v1/installer/jobs/{id}` | `GET /v1/jobs/{id}` | `state` running/done/failed, `log`, `result` (dir, archive, port, warnings), `open_url` |

One install, update or removal runs at a time (409 otherwise); a restart runs next to them, but never
two jobs for the same app. Restart and logs refuse (409) an app no container runs (Pocket AI runs as a
program: restart it and read its log on the machine). A Pocket Box's installer does the same with
`systemctl restart pocket-<slug>` and `journalctl -u pocket-<slug>`. `GET /api/v1/auth/status` carries `installer: true` for
admins when an agent is configured. Jobs live in memory for a day.

Testing: `go test ./internal/installer/ ./internal/appstore/` covers the compose rewrite, Caddyfile
edits, catalog building/signing/verification and the update rewrite;
`POCKET_INSTALLER_DOCKER_TEST=1 env -i PATH=$PATH HOME=$HOME go test -run TestDockerEndToEnd ./internal/installer/`
installs and removes a real release image behind a throwaway Caddy, against a fake GitHub and Core.
`scripts/smoke/run.sh [slug…]` is the end-to-end check of what people get: a throwaway Docker-in-Docker
host runs the published `install.sh`, then installs every catalog app through Core's API, checks it
registers, removes it, and writes `results.json` (all 53 passed on 2026-11-04).
