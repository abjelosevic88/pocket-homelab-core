# Server-wide reads for admins (`homelab:admin-read`)

Most links act for **one person in their own data**. A few analyses (Pocket Insights' homelab views: a release scorecard, upkeep against use per app) need the **box's** own numbers instead: outages, errors, alerts, backups, deployments and how much each app is used. Those are not any person's data, and only an admin may see them.

They go through one link scope, **`homelab:admin-read`**, that is **admin-only**:

- Core issues a `pcx_` token for it only when the person is an admin of Core. For anyone else the link's state is `admin_only` (token refused, introspection inactive), whatever the switches say. A person demoted from admin loses it at the next introspection.
- The scope name is reserved: Core treats it as admin-only even if an app forgets to mark its offer. Any other offer can be made admin-only with `"admin": true` in the manifest (`sdk.Offer.Admin`).
- It is a new scope for the acting app, so it starts **off** until an admin switches it on (Links page). Each admin can still switch it off for themselves.
- The target app checks too: it serves the route only when the introspection's `user.role` is `admin`.

## The route an app serves

```
GET /api/v1/pocket/homelab?since=YYYY-MM-DD     (default 90 days back, at most 400)
Authorization: Bearer pcx_…                       (scope homelab:admin-read, user.role admin)
```

The scope reaches **only this route**; the app's other scopes (`move:export`, `pocket:records`, `errors:read`, …) never reach it. A non-admin gets `403 {"error": "admins only"}`.

```json
{
  "schema_version": "1",
  "app": "errors",
  "complete": true,
  "since": "2026-09-03",
  "until": "2026-12-02",
  "generated_at": "2026-12-02T11:00:00Z",
  "metrics": {"error_events": "Error events received", "issues_new": "New issues"},
  "days": [
    {"day": "2026-12-01", "target": "money", "name": "pocket-money", "metric": "error_events", "value": 12}
  ],
  "events": [
    {"at": "2026-12-01T10:12:00Z", "target": "money", "name": "pocket-money", "kind": "issue_new", "value": 1, "detail": "new issue", "url": "https://errors.example/issues/12"}
  ]
}
```

- `days`: one row per (day, target, metric) with a non-zero value, days in UTC. `metrics` names every metric the app can send, even one with no rows yet.
- `target`: the Pocket app slug the row is about when the app knows it (a project named after an app, a container `pocket-money`, a check on `money.example.org`), `box` for the host itself, `""` when unknown. `name` is the app's own label for the thing (check, project, container, backup source) so the reader can map it.
- `events`: dated happenings worth showing on a timeline (an outage with its minutes, a new issue, an alert, a failed backup). At most 2,000, newest first.
- `complete`: false when the app cut the answer short (row cap, a source it could not read); the reader then keeps its previous answer.

**What never goes out:** log lines, stack traces, message or alert bodies, anything a person typed, people's names or e-mail addresses, file paths and contents. `name` is a machine label; `detail` is a short summary the app writes itself ("down 14 min", "critical").

### Metrics by app

| App | Metrics (per day and target) | Events |
|---|---|---|
| Monitoring | `checked_min` minutes an uptime check measured, `down_min` minutes it was down | `outage` (value = minutes) |
| Errors | `error_events`, `issues_new`, `issues_returned`, `log_errors` (error lines in container logs) | `issue_new` |
| Alerts | `alerts`, `alerts_critical` | `alert` (detail = severity) |
| Backups | `backup_runs`, `backup_failed`, `backup_bytes`, `backup_seconds` | `backup_failed` |
| Core | `sessions` (sign-ins and session refreshes), `people` (different people), `link_calls` (other apps reaching it for someone), `events_published` | `deploy` (name = version, detail = "from X") |

## Core's own part

Core is a target too, named `core` (it is not a registered app): an app declares `{"app": "core", "scopes": ["homelab:admin-read"]}` and reads

```
GET /api/v1/homelab?user=<admin email>&since=YYYY-MM-DD      (the app's pca_ token)
```

with the same answer, plus `apps`: every registered app with `slug`, `name`, `version`, `url`, `public_url` and `status`, so a reader can map the other apps' `name`s to slugs. SDK: `core.Homelab(ctx, email, since)`.

- **Deployments** come from `app_versions`: Core notes an app's version each time it registers with a different one (and Pocket Core's own version at start). The first rows are back-filled from `core.app.registered` and `core.app.updated` events.
- **Use** comes from `usage_days`: per day and app, the sign-ins and session refreshes (OIDC access tokens issued to `pocket-<slug>`), the different people among them, the link tokens issued with that app as the target, and the events it published. Back-filled at migration from what Core still held. Kept 400 days. Only counts leave Core.
