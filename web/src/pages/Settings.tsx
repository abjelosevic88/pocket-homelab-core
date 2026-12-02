import { AskButton } from '../components/AskButton'
import React, { useEffect, useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { uptime, when } from '../lib/format'
import type { OIDCClient, Settings as S, SystemInfo } from '../lib/types'
import { useApp, type ThemeMode } from '../lib/app-context'
import { Confirm, Field, Loading, Modal, Secret, Segmented, SettingRow, Spinner, Switch, Tabs, errMsg, useAsync, useIsMobile, useToast } from '../components/ui'
import { Icon } from '../components/icons'
import { CredentialsModal, Tokens } from './Users'
import { Select } from '../components/Select'
import { MyLinks } from './Links'
import { MySpaces } from './Spaces'
import { SignInMethods } from './SignInMethods'
import { AddressPanel } from '../components/BoxAddress'
import { RemotePanel } from '../components/RemoteAccess'
import { DownloadsPanel, useBoxDownloads } from '../components/BoxDownloads'
import { BoxLoading, DiskPanel, NetworkPanel, PasswordPanel, TailscalePanel, TimezonePanel, UpdatesPanel, useBoxStatus } from '../components/BoxSystem'

type TabId = 'box' | 'system' | 'sso' | 'profile' | 'spaces' | 'links' | 'logins' | 'tokens' | 'about'

const TABS: { id: TabId; label: string; icon: string; sub: string; admin?: boolean; member?: boolean; box?: boolean }[] = [
  { id: 'box', label: 'Box', icon: 'server', sub: 'The box’s name and title, and the key Pocket apps use to join it.', admin: true },
  { id: 'system', label: 'System', icon: 'settings', sub: 'The Pocket Box itself: its secure address, downloads, updates, time zone, network, remote access, the console password and the disk.', admin: true, box: true },
  { id: 'sso', label: 'Single sign-on', icon: 'shield', sub: 'How people sign in to Core (passwords, PocketID…), and the services that sign people in with their Core account.', admin: true },
  { id: 'profile', label: 'Profile', icon: 'user', sub: 'Your name, password and how Core looks for you.' },
  { id: 'spaces', label: 'Spaces', icon: 'users', sub: 'The people you share things with, the same in every Pocket app.' },
  { id: 'links', label: 'Apps acting for me', icon: 'nodes', sub: 'Pocket apps that can do things in another app as you. Switching one off stops it at once, for you only.' },
  { id: 'logins', label: 'My logins', icon: 'key', sub: 'Your own login for each service. Pocket apps only ever use these — the household’s shared key stays in Core.' },
  { id: 'tokens', label: 'API tokens', icon: 'code', sub: 'Personal tokens for scripts, Raycast and Homepage widgets.' },
  { id: 'about', label: 'About', icon: 'info', sub: 'Version, the server and its numbers.' },
]

export default function Settings() {
  const { tab: raw } = useParams()
  const { user, status } = useApp()
  const navigate = useNavigate()
  const mobile = useIsMobile()
  const admin = user?.role === 'admin'
  const tabs = TABS.filter(t => (!t.admin || admin) && (!t.member || !admin) && (!t.box || status?.box_system || status?.box_address))
  const tab: TabId = tabs.find(t => t.id === raw)?.id || tabs[0].id
  const current = tabs.find(t => t.id === tab)!
  const go = (id: TabId) => navigate(`/settings/${id}`, { replace: true })

  useEffect(() => { document.querySelector('.set-content')?.scrollTo({ top: 0 }) }, [tab])
  useEffect(() => {
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape' && !document.querySelector('.modal-backdrop, .menu, .sel-pop')) navigate('/') }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [navigate])

  return (
    <div className="set-page">
      <header className="set-header">
        <button type="button" className="btn ghost icon-only" aria-label="Back to Pocket Core" title="Back (esc)" onClick={() => navigate('/')}><Icon name="chevron-left" size={18} /></button>
        <img src="/favicon.svg" alt="" width={24} height={24} className="set-logo" />
        <h1>Settings</h1>
        <span style={{ flex: 1 }} />
        <AskButton />
      </header>
      {mobile && <div className="set-tabs-mobile"><Tabs tabs={tabs.map(t => ({ id: t.id, label: t.label, icon: t.icon }))} value={tab} onChange={go} /></div>}
      <div className="set-body">
        {!mobile && (
          <nav className="set-nav" aria-label="Settings sections">
            {tabs.map(t => (
              <button key={t.id} type="button" className={`set-nav-item ${t.id === tab ? 'active' : ''}`} aria-current={t.id === tab ? 'page' : undefined} onClick={() => go(t.id)}>
                <Icon name={t.icon} size={16} />{t.label}
              </button>
            ))}
          </nav>
        )}
        <main className="set-content">
          <div className="set-inner" key={tab}>
            <div className="set-title">
              <h2>{current.label}</h2>
              <p>{current.id === 'system' && !status?.box_system ? 'How phones and computers reach Pocket with a padlock, and from away from home.' : current.sub}</p>
            </div>
            {tab === 'box' && <Box />}
            {tab === 'system' && (status?.box_system ? <BoxSystemSettings /> : <InstallSystemSettings />)}
            {tab === 'sso' && <OIDCClients />}
            {tab === 'profile' && <Profile />}
            {tab === 'spaces' && <MySpaces />}
            {tab === 'links' && <MyLinks />}
            {tab === 'logins' && user && <MyCredentials />}
            {tab === 'tokens' && <Tokens />}
            {tab === 'about' && <About />}
          </div>
        </main>
      </div>
    </div>
  )
}

/** A settings card: title, explanation, actions on the right — Pocket Calendar's section. */
function Section({ title, sub, icon, actions, children, id }: { title: React.ReactNode; sub?: React.ReactNode; icon?: string; actions?: React.ReactNode; children?: React.ReactNode; id?: string }) {
  return (
    <section className="set-section" id={id}>
      <div className="set-section-head">
        {icon && <span className="set-app-ico"><Icon name={icon} size={17} /></span>}
        <div className="grow"><h3>{title}</h3>{sub && <p>{sub}</p>}</div>
        {actions && <div className="row">{actions}</div>}
      </div>
      {children && <div className="set-section-body">{children}</div>}
    </section>
  )
}

function Box() {
  const { refresh, status } = useApp()
  const { toast } = useToast()
  const { data: st, reload } = useAsync(() => api.get<S>(`${V1}/settings`), [])
  const [form, setForm] = useState<{ title?: string; box_name?: string; family_name?: string }>({})
  const [rot, setRot] = useState(false)
  if (!st) return <Loading />
  const save = async (e: React.FormEvent) => { e.preventDefault(); await api.put(`${V1}/settings`, form); await reload(); await refresh(); toast('Saved') }
  return (
    <div className="stack loose">
      <Section title="This box" icon="server">
        <form onSubmit={save}>
          <SettingRow title="Box name" help="Shown to paired devices and on the login page."><input defaultValue={st.box_name} onChange={e => setForm(f => ({ ...f, box_name: e.target.value }))} style={{ width: 240 }} /></SettingRow>
          <SettingRow title="App family name" help={<>Replaces “Pocket” in every app’s name, here and on paired phones: “Home” turns Pocket Notes into Home Notes and the sidebar heading into Home apps. A name set on an app’s Edit still wins. Empty = Pocket.</>}><input defaultValue={st.family_name} placeholder="Pocket" onChange={e => setForm(f => ({ ...f, family_name: e.target.value }))} style={{ width: 240 }} /></SettingRow>
          <SettingRow title="Title" help="The name in the sidebar and the browser tab."><input defaultValue={st.title} onChange={e => setForm(f => ({ ...f, title: e.target.value }))} style={{ width: 240 }} /></SettingRow>
          <div className="form-actions"><button className="btn primary">Save changes</button></div>
        </form>
      </Section>
      {status?.installer_agent && <Section title="Install and remove apps" icon="package"
        sub="Install app on the Apps page puts any released Pocket app on this server and connects it; Remove app takes one off again (its folder is archived). Switch it off where apps are set up by hand.">
        <SettingRow title="One-click Install and Remove"
          help={status.installer_locked ? <>Turned off on the server with <code>INSTALLER_ENABLED=false</code>; change it there.</> : st.installs_off ? 'Off: Apps shows no Install button, and Remove only unregisters an app from Core.' : 'On for admins.'}>
          <Switch on={!status.installer_locked && !st.installs_off} disabled={status.installer_locked} label="One-click Install and Remove"
            onChange={async on => { await api.put(`${V1}/settings`, { installs_off: !on }); await reload(); await refresh(); toast(on ? 'Install and Remove on' : 'Install and Remove off') }} />
        </SettingRow>
        {!status.installer_locked && !st.installs_off && <AppUpdates st={st} reload={reload} />}
      </Section>}
      <Section title="Shared registration key" icon="key" sub="Lets any app that is not on this box yet join it; it can never take over an app that is already enrolled. Prefer a one-time key per app (Apps → Register an app), and keep this one out of apps' settings. Rotating it does not affect apps already registered."
        actions={<button type="button" className="btn sm" onClick={() => setRot(true)}><Icon name="refresh" size={14} />Rotate</button>}>
        <Secret value={st.registration_key} />
        <p className="muted small mt-s">An app registers with <code>CORE_URL={window.location.origin}</code> and <code>CORE_REGISTRATION_KEY</code>; once enrolled it uses its own token and needs no key.</p>
      </Section>
      {rot && <Confirm title="Rotate registration key" message="Apps that have not registered yet will need the new key. Registered apps keep working." onConfirm={async () => { await api.post(`${V1}/settings/registration-key`); setRot(false); reload(); toast('Rotated') }} onCancel={() => setRot(false)} danger={false} confirmLabel="Rotate" />}
    </div>
  )
}

/** System off a Pocket Box (install.sh): the address and Tailscale, through the installer agent. */
function InstallSystemSettings() {
  const { status } = useApp()
  return (
    <div className="stack loose">
      <Section title="Secure address" icon="lock" sub="How phones and computers reach Pocket with a padlock: Pocket's free address or your own domain on Cloudflare. Or keep this network's addresses, without one."><AddressPanel /></Section>
      {status?.box_remote && <Section title="Away from home" icon="globe" sub="Reach Pocket from anywhere through Tailscale."><RemotePanel /></Section>}
    </div>
  )
}

function BoxSystemSettings() {
  const { st, err, reload } = useBoxStatus()
  const { status } = useApp()
  if (!st) return <BoxLoading err={err} />
  return (
    <div className="stack loose">
      {status?.box_address && <Section title="Secure address" icon="lock" sub="How phones and computers get a padlock for the box: Pocket's free address, your own domain on Cloudflare, or the box's own certificate."><AddressPanel /></Section>}
      {status?.box_downloads && <DownloadsSection />}
      <Section title="Updates" icon="refresh" sub="New releases install at night, and the box goes back by itself if an app does not start afterwards."><UpdatesPanel /></Section>
      <Section title="Time zone" icon="clock" sub="Reminders, schedules and “today” in every app follow it."><TimezonePanel current={st.timezone} onSaved={reload} /></Section>
      <Section title="Network" icon="wifi" sub={`The box answers at ${st.domain} on this network.`}><NetworkPanel st={st} onChanged={reload} /></Section>
      <Section title="Away from home" icon="globe" sub="Reach the box from anywhere through Tailscale."><TailscalePanel st={st} onChanged={reload} /></Section>
      <Section title="Console password" icon="terminal" sub="Repairs at the box's own screen and keyboard."><PasswordPanel st={st} onSaved={reload} /></Section>
      <Section title="Disk" icon="disk"><DiskPanel st={st} /></Section>
    </div>
  )
}

/** Downloads, only on a box with Pocket Watch, Requests or Subtitles. /settings/system#downloads
 *  (Pocket Requests' "Finish Downloads setup") scrolls here once it has loaded. */
function DownloadsSection() {
  const { dl, setDl, err } = useBoxDownloads()
  const shown = !!dl?.installed || (!dl && !!err)
  useEffect(() => {
    if (!shown || window.location.hash !== '#downloads') return
    // The panels above load too and push it down; follow it for a moment unless the owner scrolls.
    let stop = false
    const quit = () => { stop = true }
    const go = () => { if (!stop) document.getElementById('downloads')?.scrollIntoView({ block: 'start' }) }
    const ids = [0, 300, 900, 1800].map(ms => window.setTimeout(go, ms))
    window.addEventListener('wheel', quit, { once: true }); window.addEventListener('touchmove', quit, { once: true })
    return () => { ids.forEach(window.clearTimeout); window.removeEventListener('wheel', quit); window.removeEventListener('touchmove', quit) }
  }, [shown])
  if (!shown) return null
  return (
    <Section id="downloads" title="Downloads" icon="download" sub="So Pocket Requests and Pocket Watch can fetch films and shows. The box does the rest; it needs your Usenet provider or torrents switched on, and an indexer.">
      {dl ? <DownloadsPanel dl={dl} onChange={setDl} /> : <div className="callout danger"><Icon name="alert" size={15} /><span>{err}</span></div>}
    </Section>
  )
}

function Profile() {
  const { user, refresh, themeMode, setThemeMode } = useApp()
  const { toast } = useToast()
  const [me, setMe] = useState({ name: user?.name || '', password: '', current_password: '' })
  const saveMe = async (e: React.FormEvent) => { e.preventDefault(); await api.put(`${V1}/auth/me`, me); setMe(m => ({ ...m, password: '', current_password: '' })); await refresh(); toast('Profile saved') }
  return (
    <div className="stack loose">
      <form onSubmit={saveMe} className="stack loose">
        <Section title="You" icon="user">
          <SettingRow title="Name"><input value={me.name} onChange={e => setMe(m => ({ ...m, name: e.target.value }))} autoComplete="name" style={{ width: 240 }} /></SettingRow>
          <SettingRow title="Email" help="Admins change it under People."><span className="muted">{user?.email}</span></SettingRow>
          <SettingRow title="Role"><span className="badge">{user?.role}</span></SettingRow>
        </Section>
        <Section title="Password" icon="lock" sub="Leave both empty to keep the current one.">
          <div className="two-col tight">
            <Field label="Current password"><input type="password" value={me.current_password} onChange={e => setMe(m => ({ ...m, current_password: e.target.value }))} autoComplete="current-password" /></Field>
            <Field label="New password"><input type="password" value={me.password} onChange={e => setMe(m => ({ ...m, password: e.target.value }))} autoComplete="new-password" /></Field>
          </div>
        </Section>
        <div className="row"><button className="btn primary">Save profile</button></div>
      </form>
      <Section title="Appearance" icon="palette">
        <SettingRow title="Theme" help="System follows your device's light or dark setting.">
          <Segmented size="sm" value={themeMode} onChange={(m: ThemeMode) => setThemeMode(m)} options={[{ value: 'system', label: 'System' }, { value: 'light', label: 'Light' }, { value: 'dark', label: 'Dark' }]} />
        </SettingRow>
      </Section>
      <AskButtonSetting />
      <SignOutEverywhere />
    </div>
  )
}

type AskButtonState = { shown: boolean; available: boolean; reason: '' | 'ask_off' | 'no_ai' | 'not_enabled' | 'signed_out' }

const askWhy: Record<string, string> = {
  ask_off: 'Ask is switched off on this server, so the button is hidden in every app. An admin turns it on by setting MCP_OAUTH_ENABLED=true and MCP_APP_TOOLS_ENABLED=true in Core’s .env and restarting Core (Core needs an https address).',
  no_ai: 'Pocket AI isn’t installed or shared with you, so the button is hidden in every app.',
  not_enabled: 'You haven’t enabled Ask yet, so the button is hidden in every app.',
  signed_out: 'Sign in to Core to use Ask.',
}

/** Shows or hides Ask AI (and the ⌖ target beside it) in the header of every Pocket app, for this person.
 *  Apps show it only when Ask can be used: signed in, Pocket AI shared with you, Ask enabled.
 *  The switch is always the person's to change, also while Ask isn't available. */
function AskButtonSetting() {
  const { toast } = useToast()
  const [st, setSt] = useState<AskButtonState | null>(null)
  const [busy, setBusy] = useState(false)
  const load = () => api.get<AskButtonState>(`${V1}/me/ask-button`).then(setSt).catch(() => setSt({ shown: true, available: false, reason: 'ask_off' }))
  useEffect(() => { load() }, [])
  const change = async (on: boolean) => {
    if (!st) return
    setSt({ ...st, shown: on })
    try {
      setSt(await api.put<AskButtonState>(`${V1}/me/ask-button`, { shown: on }))
      window.dispatchEvent(new Event('pocket-ask-refresh'))
      toast(on ? 'Ask AI button shown in apps' : 'Ask AI button hidden in apps')
    } catch (e) { setSt({ ...st, shown: !on }); toast(errMsg(e), 'err') }
  }
  const enable = async () => {
    setBusy(true)
    try {
      await api.post(`${V1}/ask/connect`, { approved: true })
      await load()
      window.dispatchEvent(new Event('pocket-ask-refresh'))
      toast('Ask enabled')
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <Section title="Ask AI" icon="sparkles">
      {st && !st.available && (
        <SettingRow title="Ask isn’t available to you" help={st.reason === 'not_enabled'
          ? <>{askWhy.not_enabled} Enabling lets Ask read the Pocket apps you can open; every change needs your approval. It stays on while you use it (ends after 30 days unused) and can be disconnected in AI connections.</>
          : askWhy[st.reason] || ''}>
          {st.reason === 'not_enabled' && <button type="button" className="btn primary" disabled={busy} onClick={enable}>{busy ? <Spinner /> : 'Enable Ask'}</button>}
        </SettingRow>
      )}
      <SettingRow title="Show the Ask AI button" help={<>The Ask button and the target (⌖) beside it, in the header of every Pocket app. Off hides both for you, in every app; switch it back on here.{st && !st.available ? ' Your choice is kept; the button appears only once Ask works for you.' : ''}</>}>
        {st === null ? <Spinner /> : <Switch on={st.shown} label="Show the Ask AI button" onChange={change} />}
      </SettingRow>
    </Section>
  )
}

function SignOutEverywhere() {
  const { setUser } = useApp()
  const navigate = useNavigate()
  const [ask, setAsk] = useState(false)
  const go = async () => {
    setAsk(false)
    await api.post(`${V1}/auth/logout-everywhere`).catch(() => {})
    setUser(null)
    navigate('/login')
  }
  return (
    <Section title="Sign out everywhere" icon="log-out" sub="Ends every sign-in you have: Core in all browsers, every Pocket app and AI connections. Use it after losing a phone or signing in somewhere you shouldn't have. Paired devices and personal tokens stay; remove those under Devices and Tokens."
      actions={<button type="button" className="btn sm danger" onClick={() => setAsk(true)}>Sign out everywhere</button>}>
      {ask && <Confirm title="Sign out everywhere" message="You will be signed out here too, and every app asks you to sign in again." onConfirm={go} onCancel={() => setAsk(false)} confirmLabel="Sign out everywhere" />}
    </Section>
  )
}

function MyCredentials() {
  const { user } = useApp()
  const [open, setOpen] = useState(false)
  if (!user) return null
  return (
    <Section title="Service logins" icon="key" sub="Pocket apps reach a service (Navidrome, Immich, Jellyfin…) only with your own login from here — admins included. Your phone receives the household's credentials unless you set your own."
      actions={<button type="button" className="btn sm primary" onClick={() => setOpen(true)}><Icon name="edit" size={14} />Edit my logins</button>}>
      {open && <CredentialsModal user={user} onClose={() => setOpen(false)} />}
    </Section>
  )
}

function About() {
  const { user } = useApp()
  const admin = user?.role === 'admin'
  const { data: sys, error } = useAsync(() => api.get<SystemInfo>(`${V1}/system`), [])
  if (error) return <div className="callout danger"><Icon name="alert" size={15} /><span>{error}</span></div>
  if (!sys) return <Loading />
  const c = sys.counts || {}
  const tiles: [string, number | undefined, string][] = [['Apps', c.apps, 'grid'], ['Services', c.services, 'server'], ['Devices', c.devices, 'smartphone'], ['People', c.users, 'users']]
  const rows: [string, React.ReactNode][] = [
    ['Version', <span key="v"><code>{sys.version}</code> · {sys.go} · {sys.os}</span>],
    ['Uptime', `${uptime(sys.uptime_s)} (since ${when(sys.started_at)})`],
    ['Base URL', <code key="b">{sys.base_url}</code>],
    ['OIDC issuer', <span key="i"><code>{sys.issuer}</code><div className="muted small">{sys.issuer}/.well-known/openid-configuration</div></span>],
    ['Auth mode', sys.auth_mode],
    ['Data', <code key="d">{sys.data_dir}</code>],
    ['Health poll', `every ${sys.health_interval_s}s · events kept ${Math.round(sys.event_retention_h / 24)}d`],
    ['Rows', <span key="r" className="small">{Object.entries(c).map(([k, v]) => `${k} ${v}`).join(' · ')}</span>],
  ]
  return (
    <div className="stack loose">
      <div className="set-about-hero">
        <img src="/favicon.svg" alt="" width={48} height={48} />
        <div>
          <h3>{sys.box_name || 'Pocket Core'}</h3>
          <p className="muted small">The hub of the Pocket apps: the registry, the event bus, single sign-on, pairing, services and the links between apps.</p>
        </div>
      </div>
      <div className="set-stats">
        {tiles.map(([label, n, icon]) => (
          <div key={label} className="set-stat"><Icon name={icon} size={16} /><span className="set-stat-n tnum">{n ?? 0}</span><span className="set-stat-l">{label}</span></div>
        ))}
      </div>
      <Section title="This server" icon="hub">
        <dl className="set-dl">
          {rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
        </dl>
      </Section>
      <div className="row wrap">
        {admin && <a className="btn" href={`${V1}/backup`}><Icon name="download" size={15} />Download database backup</a>}
        <a className="btn" href="https://github.com/abjelosevic88/pocket-homelab-core/releases" target="_blank" rel="noreferrer"><Icon name="external" size={15} />Releases</a>
      </div>
    </div>
  )
}

function OIDCClients() {
  const { toast } = useToast()
  const [sp, setSp] = useSearchParams()
  const { data, reload } = useAsync(() => api.get<OIDCClient[]>(`${V1}/oidc/clients`), [])
  const [edit, setEdit] = useState<{ id?: number; client_id?: string; name: string; redirect_uris: string; public: boolean } | null>(null)
  const [secret, setSecret] = useState<{ id: string; secret: string } | null>(null)
  const [del, setDel] = useState<OIDCClient | null>(null)
  const issuer = window.location.origin
  useEffect(() => { if (sp.get('add')) { setEdit({ name: '', redirect_uris: '', public: false }); sp.delete('add'); setSp(sp, { replace: true }) } }, [sp, setSp])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!edit) return
    const body = { client_id: edit.client_id, name: edit.name, redirect_uris: edit.redirect_uris.split('\n').map(s => s.trim()).filter(Boolean), public: edit.public }
    const r = edit.id ? await api.put<{ client: OIDCClient; client_secret: string }>(`${V1}/oidc/clients/${edit.id}`, body) : await api.post<{ client: OIDCClient; client_secret: string }>(`${V1}/oidc/clients`, body)
    setEdit(null); reload()
    if (r.client_secret) setSecret({ id: r.client.client_id, secret: r.client_secret }); else toast('Saved')
  }
  const rotate = async (c: OIDCClient) => { const r = await api.put<{ client: OIDCClient; client_secret: string }>(`${V1}/oidc/clients/${c.id}`, { rotate_secret: true }); setSecret({ id: c.client_id, secret: r.client_secret }) }
  return (
    <div className="stack loose">
      <SignInMethods />
      <AIAssistants />
      <Section title="Clients" icon="shield" sub={<>Point Immich, Nextcloud, Paperless, Audiobookshelf, Kavita, Jellyfin (SSO plugin) or any Pocket app at <code>{issuer}</code> and everyone signs in with their Core account. Pocket apps that ask in their manifest get a client automatically.</>}
        actions={<button type="button" className="btn sm primary" onClick={() => setEdit({ name: '', redirect_uris: '', public: false })}><Icon name="plus" size={14} />Add client</button>}>
        {!data ? <Loading /> : data.length === 0 ? <p className="muted small">No clients yet.</p> : <div className="client-list">{data.map(c => (
          <div key={c.id} className="client-row">
            <div className="client-head">
              <div className="grow">
                <div className="client-name"><b>{c.name}</b>{c.app_id ? <span className="badge cat">app</span> : null}{!c.has_secret && <span className="badge">PKCE</span>}</div>
                <div className="mono small muted">{c.client_id}</div>
              </div>
              <div className="client-actions">{c.has_secret && <button type="button" className="btn sm" onClick={() => rotate(c)}>Secret</button>}<button type="button" className="btn sm" onClick={() => setEdit({ id: c.id, client_id: c.client_id, name: c.name, redirect_uris: c.redirect_uris.join('\n'), public: !c.has_secret })}>Edit</button><button type="button" className="btn sm ghost icon-only danger-text" onClick={() => setDel(c)} aria-label={`Delete ${c.name}`} title="Delete"><Icon name="trash" size={14} /></button></div>
            </div>
            <div className="client-redirects mono small">{c.redirect_uris.map(u => <div key={u}>{u}</div>)}</div>
          </div>))}</div>}
      </Section>
      <Section title="Discovery" icon="globe" sub="What a relying party asks for.">
        <dl className="set-dl">
          <div><dt>Issuer</dt><dd><code>{issuer}</code></dd></div>
          <div><dt>Discovery</dt><dd><code>{issuer}/.well-known/openid-configuration</code></dd></div>
          <div><dt>Scopes</dt><dd><code>openid profile email groups</code></dd></div>
        </dl>
      </Section>
      {edit && <Modal title={edit.id ? 'Edit client' : 'Add OIDC client'} onClose={() => setEdit(null)}>
        <form onSubmit={save} className="stack">
          <Field label="Name"><input required value={edit.name} onChange={e => setEdit(v => v && ({ ...v, name: e.target.value }))} placeholder="Immich" /></Field>
          <Field label="Client id" help="Optional; generated when empty"><input value={edit.client_id || ''} disabled={!!edit.id} onChange={e => setEdit(v => v && ({ ...v, client_id: e.target.value }))} /></Field>
          <Field label="Redirect URIs" help="One per line, exact match"><textarea required value={edit.redirect_uris} onChange={e => setEdit(v => v && ({ ...v, redirect_uris: e.target.value }))} placeholder={'https://photos.example.com/auth/login\napp.immich:///oauth-callback'} /></Field>
          {!edit.id && <Field label="Client type"><Select ariaLabel="Client type" value={edit.public ? 'public' : 'confidential'} onChange={v => setEdit(x => x && ({ ...x, public: v === 'public' }))} options={[{ value: 'confidential', label: 'Confidential', hint: 'client secret' }, { value: 'public', label: 'Public', hint: 'PKCE, no secret' }]} /></Field>}
          <div className="form-actions"><button type="button" className="btn" onClick={() => setEdit(null)}>Cancel</button><button className="btn primary">Save</button></div>
        </form></Modal>}
      {secret && <Modal title="Client credentials" onClose={() => setSecret(null)}>
        <div className="callout success mb">The secret is shown once. Configure the relying party with:</div>
        <dl className="kv"><dt>Issuer</dt><dd className="mono">{issuer}</dd><dt>Discovery</dt><dd className="mono">{issuer}/.well-known/openid-configuration</dd><dt>Client id</dt><dd className="mono">{secret.id}</dd><dt>Scopes</dt><dd className="mono">openid profile email groups</dd></dl>
        <div className="mt-sm"><Secret value={secret.secret} /></div>
        <div className="form-actions mt"><button type="button" className="btn primary" onClick={() => setSecret(null)}>Done</button></div></Modal>}
      {del && <Confirm title="Delete client" message={<>Delete <b>{del.name}</b>? Logins through it stop immediately.</>} onConfirm={async () => { await api.del(`${V1}/oidc/clients/${del.id}`); setDel(null); reload() }} onCancel={() => setDel(null)} confirmLabel="Delete" />}
    </div>
  )
}

const AI_DAYS = [{ value: '1', label: '1 day' }, { value: '7', label: '7 days' }, { value: '30', label: '30 days' }, { value: '90', label: '90 days' }, { value: '365', label: '1 year' }]

/** How long Claude Code, Codex and other assistants stay signed in on this Core. */
function AIAssistants() {
  const { toast } = useToast()
  const { data: st, reload } = useAsync(() => api.get<S>(`${V1}/settings`), [])
  const { data: ai } = useAsync(() => api.get<{ enabled: boolean }>(`${V1}/me/ai-connections`), [])
  if (!st || !ai?.enabled) return null
  const days = st.ai_connection_days ?? 30
  const set = async (v: string) => {
    try { await api.put(`${V1}/settings`, { ai_connection_days: Number(v) }); await reload(); toast('Saved') } catch (e) { toast(errMsg(e), 'err') }
  }
  return (
    <Section title="AI assistants" icon="sparkles" sub="Claude Code, Codex and other assistants people connect to their own account.">
      <SettingRow title="Stay connected for" help="Counted from the last use, so an assistant in use never has to sign in again. A shorter time also applies to the connections that exist.">
        <Select value={String(days)} options={AI_DAYS} ariaLabel="Stay connected for" onChange={set} />
      </SettingRow>
    </Section>
  )
}

const HOURS = Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: `${String(h).padStart(2, '0')}:00` }))

/** Nightly automatic updates and the notifications about them (runs in Core, in the background). */
function AppUpdates({ st, reload }: { st: S; reload: () => Promise<unknown> | void }) {
  const { toast } = useToast()
  const [url, setUrl] = useState(st.notify_url || '')
  const [busy, setBusy] = useState('')
  const hour = st.auto_update_hour ?? 4
  const put = async (body: Partial<S>, msg: string) => {
    try { await api.put(`${V1}/settings`, body); await reload(); toast(msg) } catch (e) { toast(errMsg(e), 'err') }
  }
  const test = async () => {
    setBusy('test')
    try {
      if (url !== (st.notify_url || '')) await api.put(`${V1}/settings`, { notify_url: url })
      const r = await api.post<{ to: string }>(`${V1}/settings/notify-test`)
      await reload(); toast(`Test sent to ${r.to}`)
    } catch (e) { toast(errMsg(e), 'err') }
    setBusy('')
  }
  const check = async () => {
    setBusy('check')
    try {
      const r = await api.post<{ running?: boolean; updated?: string[]; failed?: string[]; available?: string[] }>(`${V1}/installer/check-updates`)
      if (r.running) toast('Updating in the background; you get a notification for each app')
      else {
        const n = (r.updated?.length || 0) + (r.failed?.length || 0) + (r.available?.length || 0)
        toast(n === 0 ? 'Every app is up to date (or already announced)' : [r.updated?.length && `${r.updated.length} updated`, r.failed?.length && `${r.failed.length} failed`, r.available?.length && `${r.available.length} available`].filter(Boolean).join(', '))
      }
    } catch (e) { toast(errMsg(e), 'err') }
    setBusy('')
  }
  return (
    <>
      <SettingRow title="Update apps automatically"
        help={st.auto_update ? 'Apps installed from the catalog move to their newest release every night. Their data is backed up first, and an update that does not start goes back to the old version with its data. Apps built on this server or following latest are left alone.' : 'Off: new versions are only announced; press Update in Install app.'}>
        <Switch on={!!st.auto_update} label="Update apps automatically" onChange={on => put({ auto_update: on }, on ? 'Apps update automatically' : 'Automatic updates off')} />
      </SettingRow>
      <SettingRow title={st.auto_update ? 'Update time' : 'Check for new versions at'} help="Once a day, this server's time.">
        <Select value={String(hour)} options={HOURS} ariaLabel="Hour" onChange={v => put({ auto_update_hour: Number(v) }, `Runs at ${HOURS[Number(v)].label}`)} />
      </SettingRow>
      <SettingRow title="Notify me about app updates" help="One notification for each update, each failed update and each new version (once).">
        <Switch on={st.notify_updates !== false} label="Notify me about app updates" onChange={on => put({ notify_updates: on }, on ? 'Update notifications on' : 'Update notifications off')} />
      </SettingRow>
      {st.notify_updates !== false && <SettingRow stack title="Send notifications to"
        help={<>An ntfy topic, e.g. <code>https://ntfy.sh/my-topic</code> or Pocket Alerts’ <code>http://host.docker.internal:8096/alerts</code>, or an Apprise address ending in <code>/notify/&lt;key&gt;</code>. Empty = the server’s <code>NOTIFY_URL</code>.</>}>
        <div className="row wrap" style={{ gap: 8 }}>
          <input className="grow" value={url} onChange={e => setUrl(e.target.value)} placeholder="https://ntfy.sh/my-topic" style={{ minWidth: 240 }} />
          <button type="button" className="btn" disabled={url === (st.notify_url || '')} onClick={() => put({ notify_url: url }, 'Saved')}>Save</button>
          <button type="button" className="btn" disabled={!!busy} onClick={test}>{busy === 'test' ? <Spinner /> : <Icon name="bell" size={14} />}Send test</button>
        </div>
      </SettingRow>}
      <SettingRow title="Check for updates now" help={st.auto_update ? 'Runs the nightly pass now: updates what it can and announces the rest.' : 'Looks for new versions now and announces them.'}>
        <button type="button" className="btn" disabled={!!busy} onClick={check}>{busy === 'check' ? <Spinner /> : <Icon name="refresh" size={14} />}Check now</button>
      </SettingRow>
    </>
  )
}
