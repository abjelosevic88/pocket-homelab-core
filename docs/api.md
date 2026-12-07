# API

Base path `/api/v1`. JSON in and out. Authenticate with the session cookie (browser), `Authorization: Bearer <token>` or `X-API-Key: <token>`; see [configuration.md](configuration.md#tokens-at-a-glance) for the token kinds. Errors are `{"error": "…"}`.

Who may call what: **anyone authenticated** = users, apps and devices; **user** = a person (session, `pcu_`, `pco_`) or a device acting for its owner; **admin** = a user with the admin role; **app** = a registered app's `pca_` token. The registry (`/apps`, `/resolve`), the service list and the bus (`/events`, `/webhooks`) are **admin or app** only; a household member sees their own devices, profile and credentials.

## MCP status endpoint

`POST /mcp` is a separate Streamable HTTP MCP endpoint, outside `/api/v1`, using
dedicated bearer credentials. It exposes `pocket_core_status`, `pocket_list_apps`
and `pocket_app_status`. Household sessions and ordinary API tokens do not grant
MCP access directly. Enable `MCP_OAUTH_ENABLED=true` for account login, consent,
and per-user service visibility. Alternatively configure named clients with `MCP_CLIENTS_FILE` or a single credential
with `MCP_TOKEN_HASH` and `MCP_APPS`. With all modes disabled, it returns 404.
`GET /api/v1/me/ai-connections` lists the signed-in person's grants;
`DELETE /api/v1/me/ai-connections/{id}` disconnects one. These management endpoints
require a browser session; deletion additionally requires Core's exact Origin.
See [MCP setup, tools and examples](mcp.md).

## Auth & account
| Method | Path | Who | Notes |
|---|---|---|---|
| GET | `/auth/status` | – | `needs_setup`, `auth_mode`, `authenticated`, `user`, `version`, `title`, `box_name` |
| POST | `/auth/setup` · `/auth/login` · `/auth/logout` | – | `{email, password, name, box_name}` for setup |
| POST | `/auth/logout-everywhere` | user | Ends every sign-in the caller has: bumps `auth_revision` (the apps' sessions, AI connections and every `pco_`/`pcr_` token and pending code end with it) and deletes Core's browser sessions. Paired devices and personal tokens stay. `{ok, auth_revision}` |
| POST | `/users/{id}/logout-everywhere` | admin | The same for another person |
| GET/PUT | `/auth/me` | anyone | the calling principal (`kind`, `user`, `app`, `device`); PUT `{name, password, current_password}` |
| POST | `/auth/device/web-session` | device | a paired device (`pcd_`) opens a Core web session for its owner → `{cookie, session, secure, expires_at, domain, base_url}`; a native app puts the cookie in its web views so Pocket apps open signed in (no login page, no passkey in a web view). Other callers get `403` |
| POST | `/auth/introspect` | app, admin | `{token}` → `{active, kind, scope, user, device, app}`; when an app asks about a person outside the audience of the service mirroring it, `{active: false, reason: "not_in_audience"}`; a `pco_` sign-in token is active only to the app it was issued to, any other app gets `{active: false, reason: "other_app"}` |
| GET/POST/DELETE | `/tokens`, `/tokens/{id}` | user | personal access tokens; POST returns `{token, secret}` once |
| GET/POST/PUT/DELETE | `/users`, `/users/{id}` | admin | `{email, name, password, role, disabled}`; creating a person runs every connector set to *create accounts for new people* in the background |

## Registry
| Method | Path | Who | Notes |
|---|---|---|---|
| POST | `/apps/register` | enrollment key, registration key or app token | the [manifest](manifest.md); keys never take over an enrolled slug (`409`), see [spec](spec.md) §2 |
| GET | `/apps` | admin, app | |
| GET | `/apps/{slug}` | admin, app | `{app, webhooks, oidc_client}` |
| GET | `/resolve?slug=` | admin, app | `{url, public_url, status, version}`; without `slug` a map of every app |
| GET | `/people` | admin, app | `[{email, name}]` of every active account, for share pickers (nothing else about anyone) |
| PUT/DELETE | `/apps/{slug}` | admin | edit descriptive fields / remove (cascades to service, webhooks, OIDC client) |
| POST | `/apps/{slug}/rotate` · `/apps/{slug}/check` | admin | new token (shown once) / health check now |
| GET/POST | `/apps/self/addons/{name}` | app token | an add-on Core declared for the app: `POST {"enable": bool}` → `202 {addon, state, message}`, `GET` → where it stands; see [installer](installer.md#add-ons-on-demand) |
| GET | `/apps/{slug}/addons` | admin | the app's declared add-ons and their state |

## App links

See [links](links.md): `POST /links/token` and `GET /links/status` (app), `GET /links` · `PUT /links/{id}` and `GET /link-rules` · `PUT /link-rules/{id}` (admin; a rule is one scope in [every app that offers it](links.md#every-app)), `GET /me/links` · `PUT /me/links/{id}` (person). For a `pcx_` token, `/auth/introspect` answers `{active, kind: "delegated", scope, audience, user, app}` only to the target app. `GET /homelab?user=&since=` (app): Core's own server-wide numbers for an admin, see [homelab](homelab.md).

## Services & catalog
| Method | Path | Who | Notes |
|---|---|---|---|
| GET | `/catalog` | – | every service type with its env prefix and fields |
| GET | `/services` · `/services/{id}` | admin, app | secrets masked as `••••••••`; a masked value sent back in a PUT means "keep" |
| POST/PUT/DELETE | `/services`, `/services/{id}` | admin | `{type, name, url, public_url, fields:{API_KEY:…}, enabled, notes, audience: all\|admins\|users, audience_users:[ids]}`; services that mirror a registered app cannot be deleted or re-typed. For a registered app the audience is enforced, not just hidden: `/oidc/authorize` answers `access_denied` and introspection reports the token inactive for anyone outside it |
| GET | `/me/services` | user | the services in the caller's profile as launcher links: `{id, type, name, group, url, open_url, icon, pocket}`; `open_url` is the app's `…/auth/oidc/start` (derived from its registered callback) so a click lands signed in, else `url`; their URL override if set, else the public URL; no credentials |
| GET | `/me/choices` | user | where the caller's profile has one of two apps for the same place in Pocket Homelab (Money: Pocket Money / Firefly III, Music: Pocket Music / Navidrome, Watch: Pocket Watch / Jellyfin, Audiobooks: Pocket Audiobooks / Audiobookshelf, Podcasts, Documents, Notes, Garage): `{slot, title, env_key, options, available, choice, effective, explicit}`; `choice` "" = automatic (the Pocket app) |
| PUT | `/me/choices/{slot}` | user | `{"provider": "firefly"}` or `""` for automatic; the profile then carries `env_key` (e.g. `MONEY_BACKEND=firefly`) while both apps are shared with the person, and devices switch on their next refresh |
| GET | `/users/{id}/credentials` | owner, admin | every service with that person's overrides (masked); members do not see box-wide values |
| PUT/DELETE | `/users/{id}/credentials/{sid}` | owner, admin | `{url?, fields?}` per-person override merged over the service in that person's profile |
| POST | `/services/{id}/test` | admin | plain reachability of `url` |

## Connectors
Core acting on a third-party service: accounts, sign-in, events. See [connectors.md](connectors.md). All **admin** only; members and apps get `403 admin only`, like the other admin service endpoints.

| Method | Path | Who | Notes |
|---|---|---|---|
| GET | `/connectors` | admin | every connector Core has: `{type, name, capabilities:{provision, sso, events}, service_id?, connector?}` |
| GET | `/services/{id}/connector` | admin | `{enabled, provision_on_create, sso_enabled, events_enabled, poll_interval_s, last_poll_at, last_error, type, capabilities, configured, redirects, issuer, oidc_client, polling, push?}`; 404 when the service type has no connector. `push` (connectors whose events arrive by push) = `{per_user, triggers:[{trigger, name}], url, checked_at, received, published, dropped, last_received_at, people:[{user_id, email, name, state: ok\|missing\|needs_key\|error\|off, detail, workflows:[{trigger, name, remote_workflow_id, state, error}], received, published, dropped, last_drop, last_received_at}]}` |
| PUT | `/services/{id}/connector` | admin | any of `{enabled, provision_on_create, sso_enabled, events_enabled, poll_interval_s}`. Flipping `sso_enabled` configures the app immediately and answers `502 {error}` (switch unchanged) when the app refused; turning it on needs `enabled`. Turning events on (`enabled` and `events_enabled` both true) creates the push subscriptions in the app right away and starts a new baseline for the periodic check; turning either off deletes them. Problems are reported in `last_error` (`events: …`) and per person in `push.people` |
| POST | `/services/{id}/connector/test` | admin | read-only check → `{ok, info:{version, admin, users, permissions, detail}, ms}` or `{ok:false, error}` |
| POST | `/services/{id}/connector/poll` | admin | check now: poll (`immich.user_created`) and, with events on, re-create any push subscription deleted in the app → `{ok, events, baseline}` / `{ok:false, error}`; `409` while a poll runs; needs `enabled` |
| POST | `/services/{id}/connector/hooks/recreate` | admin | delete and create every push subscription again (new hook secrets) → `{ok, error?, connector}`; needs events on |
| POST | `/services/{id}/connector/provision` | admin | `{user_id}` or `{all:true}` → `{results:[{user_id, email, status: ok\|linked\|error\|skipped, remote_id, error, note, credential: connector\|own\|none}]}`; needs `enabled` |
| GET | `/services/{id}/connector/accounts` | admin | everyone in the audience (and anyone with an account row): `{user_id, email, name, in_audience, status: ok\|linked\|error\|"", remote_id, error, credential: connector\|own\|""}` |
| GET | `/services/{id}/connector/remote-accounts` | admin | connectors that link by hand (`capabilities.link`, Jellyfin): the app's accounts `[{id, name, admin, disabled}]` |
| PUT | `/services/{id}/connector/accounts/{user_id}` | admin | `{remote_id}` links the person to that account by hand (`manual: true`, status `linked`, the connector's non-secret fields such as `USER_ID` saved as their credential unless they set their own); `{remote_id: ""}` unlinks. `409` when the account is linked to someone else |
| GET | `/users/{id}/connectors` | admin | that person's status in every connected service |

`GET /users/{id}/credentials` items carry `source: user|connector` for overrides that are set.

### Push deliveries (public)

| Method | Path | Who | Notes |
|---|---|---|---|
| POST | `/connectors/hooks/{hookID}` | the app, with header `X-Pocket-Hook: <secret>` | where a connected app (Immich workflow webhook step) delivers one thing that happened. No session or token: the random hook id plus its secret (stored hashed, compared in constant time) authenticate. Unknown hook or wrong/missing secret → `404` and nothing is recorded. Body up to 256 KiB (`413` above), at most 1200 deliveries per hook per minute (`429`). `202 {published: bool, dropped: "<reason>"}` once read — also for deliveries that are dropped (owner not a Core person in the audience, duplicate, …); `400` for a body the connector cannot read |

## Events
See [events.md](events.md). `POST /events`, `GET /events`, `/events/{id}`, `/events/topics`, `/events/stream`; `GET/POST /webhooks`, `PUT/DELETE /webhooks/{id}`, `POST /webhooks/{id}/test`, `GET /webhooks/{id}/deliveries` (admin, or the app that owns the webhook).

## Pairing & devices
| Method | Path | Who | Notes |
|---|---|---|---|
| POST | `/pair` | user | `{user_id?}` (admin may pair for someone else) → `{code, url, qr_png, qr_svg, expires_at, ttl_s}` |
| GET | `/pair/{code}` | owner/admin | `{claimed, device}` for the UI to poll |
| GET | `/pair/{code}/qr.png` · `.svg` | – | the QR image |
| POST | `/pair/claim` | – | `{code, name, platform}` → the [profile](pairing.md) with `token` |
| GET | `/pair/profile?format=env` | user/device | the profile again (device tokens get their `pcd_` filled in; users get a preview) |
| GET | `/devices` · DELETE `/devices/{id}` | user (own) / admin (all) | each device carries `push: {enabled, sound, last_sent_at, last_error}` once it registered for notifications; revoking a device removes its registration |

## Notifications (Pocket Hub, Pocket Core app)
See [push.md](push.md). Registrations with the topic `org.bjelke.pocketcore` (the Pocket Core app) get
Core's admin alerts instead of the apps' messages ([push.md](push.md#the-pocket-core-app)).

| Method | Path | Who | Notes |
|---|---|---|---|
| PUT | `/devices/me/push` | device (`pcd_` only) | `{token, environment, topic, public_key, enabled?, sound?}`: APNs token in hex (64–200) with `development` or `production`, or (Android) the Firebase registration token with `fcm`; a topic from `PUSH_TOPICS`, the install's X25519 public key (standard base64, 32 bytes); `enabled`/`sound` default true; `kinds` (Pocket Core app: which admin alerts, any of `app_down`, `app_up`, `job_failed`, `job_done`, `updates`, `box_offline`; left out = keep the earlier choice, else the defaults: all but `job_done`; unknown kind `400`) → `{registered: true, enabled, sound, kinds, relay: "ready" \| "no_relay" \| "no_apple_key" \| "no_google_key"}`. Replaces the device's earlier registration; the same APNs token on another device row is dropped |
| GET | `/devices/me/push` | device | `{registered, enabled, sound, relay, last_sent_at, last_error, kinds, admin, offline_watch: "on" \| "starting" \| "off" \| "no_relay" \| "relay_too_old"}` (+ `environment`, `topic`, `updated_at` when registered) |
| DELETE | `/devices/me/push` | device | `{registered: false}` |
| POST | `/devices/me/push/test` | device | seals "Notifications work" for this device (Pocket Core app: "Notifications from <box> work.", opening the box) → `{status: "sent" \| "failed" \| "gone", reason}`; `404` when not registered |
| PUT | `/devices/me/battery` | device (`pcd_` only) | `{batteries: [{key, name, kind, level, charging, measured_at}]}` replaces all of this device's battery entries → `{saved: N}`. `key` per battery (`self` = the device itself; empty = `self`, repeats dropped), `kind` one of `iphone`, `ipad`, `mac`, `watch`, `other` (anything else = `other`), `level` clamped to 0–100, `measured_at` RFC 3339 (missing, unreadable or in the future = now); at most 16 entries, `key` 64 and `name` 80 characters. Revoking the device removes them |
| GET | `/devices/batteries` | device or the person (session, `pcu_`) | `{batteries: [{device_id, device_name, platform, key, name, kind, level, charging, measured_at}]}`: every device of the caller's person, readings older than 7 days left out. Apps `403` |
| POST | `/push/notify` | app (`pca_`) or admin | `{email \| user_id, title, body, url, source, id, sound, thread}` → `{devices, sent, failed, gone, reason}` across the person's enabled registrations (not the Pocket Core app's). `devices: 0` is not an error. An app may only notify people in its audience (`403 {reason: "not_in_audience"}`); unknown person `404`; no title and no body, or a non-http(s) `url`, `400`. Nothing sent because the relay was unreachable → `502`, over the relay's limit → `503` (same body; retry later). Device tokens are refused (`403`) |

## Box
| Method | Path | Who | Notes |
|---|---|---|---|
| GET | `/overview` | anyone | the home page in one call |
| GET | `/system` | anyone | version, uptime, counts, config summary; admins also get `host`: `{cpus, memory: {total_bytes, available_bytes, swap_total_bytes, swap_free_bytes}, load: [1m, 5m, 15m], disks: [{name: data\|apps, path, total_bytes, free_bytes}], apps: [{slug, memory_bytes}], temperatures: [{group: cpu\|drive\|gpu\|board, name, detail, main, celsius, high, critical}]}` (temperatures from the host's `/sys` hwmon sensors, thermal zones for a CPU hwmon doesn't show (Raspberry Pi); `main` = the reading that stands for that part (a CPU's package, a drive's composite), `high`/`critical` = the sensor's own marks when it has them; memory and load from the host's `/proc`, so the whole machine even when Core runs in a container; `apps` disk and per-app memory from the installer agent, kept 15 s; any part it can't read is left out) |
| POST | `/apps/{slug}/restart` | admin | restarts the app through the installer agent → `202` job `{id, kind: "restart", …}`, followed at `GET /installer/jobs/{id}` (done once the app answers Core again; no "app down" event meanwhile). `403` for `core`, `404` without an agent, `409` when the app runs as a program (Pocket AI) or something else is being done to it |
| GET | `/apps/{slug}/logs?lines=200` | admin | its recent log, oldest first → `{slug, source, lines: [...], truncated}`; `lines` 1–2000 (default 200), at most 1 MB (newest kept). `core` is Core's own log since it last started (kept in memory) |
| GET/PUT | `/settings` | admin | `{title, box_name, registration_key}` |
| POST | `/settings/registration-key` | admin | rotate |
| GET | `/enrollment-keys` | admin | unused, unexpired one-time keys `[{id, slug, prefix, replace, purpose, created_at, expires_at}]` |
| POST | `/enrollment-keys` | admin | `{slug, hours?}` (default 24, at most 168) → `201 {key, enrollment_key}`; the plain `pcenr_` key is shown once. For a slug already enrolled `replace` is true: using it re-keys that app |
| DELETE | `/enrollment-keys/{id}` | admin | withdraw |
| GET | `/backup` | admin | SQLite copy |
| GET | `/fleet` | admin | App health: `apps: [{slug, name, status, last_error, checked_at, health_ms, version, latest, behind, sdk, sdk_old, outbox: {pending, retrying, actions_pending, actions_retrying}, hooks_failed, hooks_retrying, issues: [plain words]}]` worst first, `need_a_look`, `behind`, `sdk_old`, `sdk_current`, `core: {version, uptime_s, listeners, health_interval_s, deliveries, db: {in_use, waits_total, wait_ms_total, wait_ms_avg, recent_waits, recent_wait_ms_avg}}`. `outbox` is what the app's own `/healthz` reported (`core_outbox`); `latest` comes from the cached app catalog; `hooks_failed` = webhook deliveries to the app that gave up in the last 24 h. Health checks run once per `HEALTH_INTERVAL`, each app in its own fixed slot of the interval (from its slug, at most 4 at a time; the first pass after start checks everyone quickly). `/metrics` adds `pocket_core_db_waits_total` and `pocket_core_db_wait_seconds_total` (time spent waiting for Core's one database connection). |
| GET | `/healthz` · `/readyz` · `/metrics` | – | liveness, readiness, Prometheus |

## OpenID Connect
Outside `/api/v1`: `/.well-known/openid-configuration`, `/oidc/authorize`, `/oidc/token`, `/oidc/userinfo`, `/oidc/jwks`, `/oidc/logout`. Clients: `GET/POST /api/v1/oidc/clients`, `PUT/DELETE /api/v1/oidc/clients/{id}` (admin; PUT `{rotate_secret:true}` mints a new secret). A client a connector made carries `service_id`; that service's audience is enforced at `/oidc/authorize` and `/oidc/token`. See [oidc.md](oidc.md).

## Homepage widget

```yaml
- Pocket Core:
    icon: https://core.example.com/favicon.svg
    href: https://core.example.com
    widget:
      type: customapi
      url: https://core.example.com/api/v1/overview
      headers: { Authorization: "Bearer pcu_…" }
      mappings:
        - { field: apps_up, label: Apps up }
        - { field: services_enabled, label: Services }
        - { field: listeners, label: Listeners }
```

### Sign-in methods (admin)

| Route | |
| --- | --- |
| `GET /api/v1/signin` | `{enabled, issuer, client_id, has_secret, name, auto_create, password_login, callback_url, source: settings\|env\|none, auth_mode}` |
| `PUT /api/v1/signin` | same fields plus `client_secret` (empty keeps the stored one); refuses a dead issuer and any lock-out |
| `POST /api/v1/signin/test` | `{issuer}` → the provider's discovery `issuer` and `authorization_endpoint` |
| `DELETE /api/v1/signin` | forget the settings; `SSO_*` / `PASSWORD_LOGIN` apply again |
