export interface User { id: number; email: string; name: string; role: 'admin' | 'member'; disabled: boolean; created_at: string; updated_at: string }
export interface Principal { kind: 'user' | 'app' | 'device'; user?: User | null; app?: App | null; device?: Device | null; scope?: string }
export interface AuthStatus { needs_setup: boolean; auth_mode: string; authenticated: boolean; user: User | null; version: string; title: string; box_name: string; family_name?: string; sso?: boolean; sso_name?: string; password_login?: boolean; cookie_warning?: string; box_system?: boolean; box_address?: boolean; box_downloads?: boolean; box_wizard?: boolean; setup_wizard?: boolean; box_remote?: boolean; installer?: boolean; installer_agent?: boolean; installer_locked?: boolean }
export interface Settings { title: string; box_name: string; family_name: string; registration_key: string; setup_complete: boolean; installs_off?: boolean; auto_update?: boolean; auto_update_hour?: number; notify_updates?: boolean; notify_url?: string; ai_connection_days?: number }
export interface App {
  id: number; slug: string; name: string; app_name: string; custom_name: string; description: string; icon: string; version: string; url: string; public_url: string
  health_path: string; env_prefix: string; manifest: Record<string, unknown>; token_prefix: string
  status: 'ok' | 'down' | 'unknown'; last_seen_at?: string; last_check_at?: string; last_error: string; created_at: string; updated_at: string
  open_url?: string
}
export interface CatalogField { key: string; label: string; secret: boolean; help?: string }
export interface CatalogEntry { type: string; name: string; prefix: string; group: string; url_key: string; pocket: boolean; fields: CatalogField[]; audience?: 'admins' }
export interface Service {
  id: number; type: string; name: string; url: string; public_url: string; fields: Record<string, string>; app_id?: number
  enabled: boolean; notes: string; created_at: string; updated_at: string; catalog: CatalogEntry
  audience: 'all' | 'admins' | 'users'; audience_users: number[]
}
export interface Credential { service: Service; url: string; fields: Record<string, string>; set: boolean; source?: 'user' | 'connector'; visible: boolean }
export interface AppChoice { slot: string; title: string; env_key: string; options: { value: string; name: string; type: string }[]; available: Record<string, boolean>; choice: string; effective: string; explicit: boolean }
export interface DevicePush { enabled: boolean; sound: boolean; last_sent_at?: string; last_error?: string }
export interface Device { id: number; user_id: number; name: string; platform: string; token_prefix: string; last_seen_at?: string; last_ip: string; created_at: string; can_manage?: boolean; push?: DevicePush }
export interface Event { id: number; topic: string; source: string; subject: string; payload: unknown; created_at: string }
export interface Topic { topic: string; count: number; last: string }
export interface Webhook { id: number; app_id?: number; name: string; url: string; topics: string; has_secret: boolean; enabled: boolean; created_at: string }
export interface Delivery { id: number; webhook_id: number; event_id: number; status: string; attempts: number; next_at: string; last_code: number; last_error: string; delivered_at?: string; created_at: string }
export interface OIDCClient { id: number; client_id: string; has_secret: boolean; name: string; redirect_uris: string[]; app_id?: number; created_at: string }
export interface APIToken { id: number; user_id: number; name: string; prefix: string; last_used_at?: string; created_at: string; expires_at?: string; can_manage: boolean }
export interface Pairing { code: string; expires_at: string; url: string; qr_png: string; qr_svg: string; core_url: string; ttl_s: number; can_manage?: boolean }
export interface Overview {
  box_name: string; version: string; apps: App[]; apps_up: number; services_total: number; services_enabled: number
  devices: Device[]; recent_events: Event[]; deliveries: Record<string, number>; listeners: number; member?: boolean
}
export interface MyService { id: number; type: string; name: string; group: string; url: string; open_url: string; icon: string; pocket: boolean }
export interface SystemInfo { version: string; go: string; os: string; uptime_s: number; started_at: string; base_url: string; issuer: string; auth_mode: string; data_dir: string; counts: Record<string, number>; listeners: number; box_name: string; health_interval_s: number; event_retention_h: number }
export interface ConnectorCaps { provision: boolean; sso: boolean; events: boolean; link?: boolean }
export interface ConnectorView {
  service_id: number; enabled: boolean; provision_on_create: boolean; sso_enabled: boolean; events_enabled: boolean; poll_interval_s: number
  last_poll_at?: string; last_error: string; type: string; service_name: string; capabilities: ConnectorCaps; configured: boolean
  redirects: string[]; issuer: string; oidc_client: OIDCClient | null; polling: boolean
  push?: ConnectorPush
  /** Switching a service link off: "replaces" the connector-made key, "cannot", or "" (no keys to replace). */
  key_rotation: KeyRotation
}
export type KeyRotation = '' | 'replaces' | 'cannot'
export interface KeyReplacement { email: string; name: string; replaced_at: string; error: string; note: string }
export type HookState = 'ok' | 'missing' | 'needs_key' | 'error' | 'off'
export interface HookPerson {
  user_id: number; email: string; name: string; state: HookState; detail?: string
  workflows: { trigger: string; name: string; remote_workflow_id: string; state: string; error?: string }[]
  received: number; published: number; dropped: number; last_drop?: string; last_received_at?: string
}
export interface ConnectorPush {
  per_user: boolean; triggers: { trigger: string; name: string }[]; url: string; checked_at?: string
  received: number; published: number; dropped: number; last_received_at?: string; people: HookPerson[]
}
export interface ConnectorListItem { type: string; name: string; capabilities: ConnectorCaps; service_id?: number; connector?: ConnectorView }
export type ConnectorStatus = '' | 'ok' | 'linked' | 'error'
export interface ConnectorAccount {
  user_id: number; email: string; name: string; role: string; disabled: boolean; in_audience: boolean
  status: ConnectorStatus; remote_id: string; error: string; updated_at?: string; credential: '' | 'connector' | 'own'; manual?: boolean
  key_replaced_at?: string; key_error?: string; key_note?: string
}
export interface RemoteAccount { id: string; name: string; admin: boolean; disabled: boolean }
export interface UserConnector {
  service_id: number; service_name: string; type: string; enabled: boolean; in_audience: boolean
  status: ConnectorStatus; remote_id: string; error: string; updated_at?: string; credential: '' | 'connector' | 'own'
}
export interface ProvisionResult { user_id: number; email: string; status: ConnectorStatus | 'skipped'; remote_id?: string; error?: string; note?: string; credential: string }
export interface ConnectorTest { ok: boolean; error?: string; ms: number; info?: { version: string; admin: boolean; users: number; permissions?: string[]; detail?: string } }

export interface AppLink {
  id: number
  app_slug: string
  app_name: string
  target_slug: string
  target_name: string
  target_registered: boolean
  target_kind?: 'service'
  modes?: { core: number; direct: number; off: number }
  mode_people?: { email: string; name: string; mode: 'core' | 'direct' | 'off'; updated_at: string }[]
  my_mode?: 'core' | 'direct' | 'off'
  target_type?: string
  offered: boolean
  admin_only?: boolean // only admins of the box get it (homelab:admin-read)
  scope: string
  scope_name: string
  scope_description: string
  reason: string
  enabled: boolean
  state: 'on' | 'off_admin' | 'off_person' | 'target_missing' | 'not_offered' | 'not_in_audience' | 'admin_only'
  detail: string
  uses: number
  last_used_at?: string
  opt_outs?: number
  on_for_me?: boolean
  key_rotation?: KeyRotation
  key_replacements?: KeyReplacement[]
  /** The "every app" rule that made the link; 0 or absent = the app named the target itself. */
  rule_id?: number
}
/** An app asking for one scope in every app that offers it: one switch for all of them, apps installed later included. */
export interface LinkRule {
  id: number
  app_slug: string
  app_name: string
  scope: string
  scope_name: string
  scope_description: string
  reason: string
  enabled: boolean
  links: number
  links_on: number
}
/** The Pocket Box itself, from its agent (Settings → System, the setup wizard). */
export interface BoxSystem {
  hostname: string; domain: string; timezone: string; password_set: boolean; wizard_done: boolean
  network: { addresses: { interface: string; address: string }[]; wifi: { available: boolean; connected: string } }
  tailscale: { state: string; auth_url?: string; name?: string; addresses?: string[]; tailnet?: string }
  encryption: { encrypted: boolean; tpm: boolean; recovery_key: boolean }
  updates?: BoxUpdates
}
export interface BoxRelease { version?: string; rev?: string; variant?: string }
export interface BoxUpdates {
  release: BoxRelease; auto: boolean; running: boolean; restart_needed: boolean
  last: { result?: string; message?: string; checked_at?: string; available?: BoxRelease; previous?: BoxRelease; failing?: string[]; detail?: string }
}
export interface WifiNetwork { ssid: string; signal: number; secure: boolean; active: boolean }

/** How the Pocket Box gets its padlock (the box address service, BOX_ADDRESS). */
export type BoxAddressMode = 'pocket' | 'cloudflare' | 'own-ca' | 'plain' | 'off'
export interface BoxAddress {
  mode: BoxAddressMode | null
  chosen: boolean
  can_choose: boolean
  domain: string
  status: { state?: string; message?: string; at?: number }
  problem?: { state: string; message: string; at: number } | null
  cloudflare: { zone: string; sub: string; domain: string; kind: 'oauth' | 'token' } | null
  options: { oauth: boolean; token_link: string }
  /** Off a Pocket Box (install.sh): the choices there are, and Core's address without a name. */
  modes?: BoxAddressMode[]
  plain_url?: string
}
/** Tailscale through the installer agent (install.sh). */
/** route: this machine's home address offered to the tailnet ("192.168.1.20/32"), so the name (which
 *  points at it) works away from home; route_on once it is approved in Tailscale's admin console. */
export interface RemoteStatus { state: 'off' | 'host' | 'starting' | 'needs-login' | 'running'; name?: string; ips?: string[]; auth_url?: string; managed: boolean; route?: string; route_on?: boolean }
export interface CloudflareZone { id: string; name: string }

/** Downloads on the Pocket Box (the box downloads service, BOX_DOWNLOADS): the Usenet provider,
 *  indexers and subtitles behind Pocket Watch, Requests and Subtitles. */
export type DownloadsStatus = 'ok' | 'error' | 'untested'
export interface UsenetPreset { id: string; name: string; host: string; port: number; ssl: boolean }
/** An indexer preset: Usenet (API key) or a torrent site (public: nothing to type in; private: `needs`). */
export interface IndexerPreset { id: string; name: string; url?: string; signup?: string; kind?: 'usenet' | 'torrent'; public?: boolean; needs?: string[] }
/** Torrents through qBittorrent: off until the owner switches them on; an optional WireGuard VPN carries all of it. */
export interface DownloadsTorrents {
  enabled: boolean; status: 'ok' | 'error' | 'off'; message: string
  seeding: { ratio: number; days: number }
  vpn: { configured: boolean; status: 'up' | 'down' | 'none'; message: string; endpoint: string }
}
export interface BoxDownloads {
  installed: boolean
  ready: boolean
  services: { type: string; ready: boolean }[]
  usenet: { configured: boolean; host: string; port: number; ssl: boolean; username: string; connections: number; status: DownloadsStatus; message: string }
  indexers: { id: number; name: string; preset?: string; kind?: 'usenet' | 'torrent'; public?: boolean; status: DownloadsStatus; message: string }[]
  subtitles: { installed: boolean; languages: string[]; opensubtitles: { configured: boolean; username: string } }
  /** Missing from a box without qBittorrent. */
  torrents?: DownloadsTorrents
  presets: { providers: UsenetPreset[]; indexers: IndexerPreset[] }
}
