import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { ago, formatVersion, when } from '../lib/format'
import type { App, OIDCClient, Settings, Webhook } from '../lib/types'
import { useApp } from '../lib/app-context'
import { Card, Confirm, Dot, Empty, Field, Loading, Modal, PageHeader, Secret, useAsync, useToast } from '../components/ui'
import { Icon } from '../components/icons'
import { AppUpdateCallout, InstallModal, RemoveModal } from '../components/Installer'
import { InstallingCard, PauseBox, QueueBar, aboutLeft, summarize, useInstallProgress } from '../components/InstallProgress'

interface Arriving { state: 'downloading' | 'switching' | 'starting'; message: string; apps: string[]; running: number; total: number }

export default function Apps() {
  const { slug } = useParams()
  const { user, status } = useApp()
  const { data, loading, reload } = useAsync(() => api.get<App[]>(`${V1}/apps`), [])
  const [settings, setSettings] = useState<Settings | null>(null)
  const [installing, setInstalling] = useState(false)
  const [arriving, setArriving] = useState<Arriving | null>(null)
  const { progress, open: openProgress } = useInstallProgress()
  const queue = progress?.queue ? summarize(progress.queue) : null
  // The top bar's progress follows the queue; reload this list as each app comes up.
  useEffect(() => {
    window.addEventListener('pc:apps-changed', reload)
    return () => window.removeEventListener('pc:apps-changed', reload)
  }, []) // eslint-disable-line react-hooks/exhaustive-deps
  // The sidebar's app list loads on its own; tell it whenever this list reloads with something new (an install, a removal, Refresh).
  const shown = useRef('')
  useEffect(() => {
    if (!data) return
    const sig = data.map(a => `${a.slug}:${a.status}`).join(',')
    if (shown.current && sig !== shown.current) window.dispatchEvent(new CustomEvent('pc:apps-changed'))
    shown.current = sig
  }, [data])
  useEffect(() => { if (user?.role === 'admin') api.get<Settings>(`${V1}/settings`).then(setSettings).catch(() => {}) }, [user])
  // A Pocket Box still fetching apps (a Lite box's first boot): show how far, and list each app as it comes up.
  useEffect(() => {
    if (!status?.installer || slug) return
    let stop = false, timer: number | undefined, seen = -1
    const tick = async () => {
      try {
        const r = await api.get<{ status: { installing?: Arriving | null } }>(`${V1}/installer/status`)
        const now = r.status.installing || null
        if (stop) return
        setArriving(now)
        const n = now ? now.running : -1
        if (n !== seen) { if (seen !== -1 || !now) reload(); seen = n }
        if (now) timer = window.setTimeout(tick, 5000)
      } catch { /* the store's own errors show when it is opened */ }
    }
    tick()
    return () => { stop = true; window.clearTimeout(timer) }
  }, [status?.installer, slug]) // eslint-disable-line react-hooks/exhaustive-deps
  if (slug) return <AppDetail slug={slug} onChange={reload} />
  if (loading && !data) return <Loading />
  const apps = data || []
  const up = apps.filter(a => a.status === 'ok').length
  const down = apps.filter(a => a.status === 'down').length
  return (
    <>
      <PageHeader title="Apps" sub="Pocket apps that registered themselves with this box." actions={<>
        <button type="button" className="btn" onClick={reload}><Icon name="refresh" size={15} />Refresh</button>
        {status?.installer && <button type="button" className="btn primary" onClick={() => setInstalling(true)}><Icon name="download" size={15} />Install app</button>}
      </>} />
      {installing && <InstallModal onClose={() => setInstalling(false)} onInstalled={reload} />}
      {queue && !queue.finished && (
        <div className="callout info mb install-callout">
          <div className="grow">
            <b>Installing your apps: {queue.done} of {queue.total} ready.</b>{' '}
            {queue.current ? <>Now {queue.current.name} (app {queue.position} of {queue.total}){queue.left !== undefined ? `, ${aboutLeft(queue.left)}` : ''}. </> : null}
            {queue.failed > 0 && <>{queue.failed} didn't install. </>}
            They appear here as they start.
            <div className="mt-s"><QueueBar q={queue} /></div>
            {queue.pause && !queue.current && <div className="mt-s"><PauseBox q={queue} compact /></div>}
          </div>
          <button type="button" className="btn sm" onClick={openProgress}>Show all</button>
        </div>
      )}
      {arriving && (
        <div className="callout info mb">
          <div className="grow">
            <b>Installing {arriving.total === 1 ? 'an app' : `${arriving.total} apps`} on this box.</b> {arriving.message}. They appear here as they start.
            {arriving.state === 'starting' && arriving.total > 0 && <div className="arriving-bar mt-s" role="progressbar" aria-valuemin={0} aria-valuemax={arriving.total} aria-valuenow={arriving.running}><span style={{ width: `${Math.round(100 * arriving.running / arriving.total)}%` }} /></div>}
          </div>
        </div>
      )}
      {apps.length === 0 && !(queue && !queue.finished) ? <Card><Empty icon="grid" title="No apps registered">{status?.installer ? <>Press <b>Install app</b> to add one from the app catalog, or give</> : 'Give'} each Pocket app <span className="inline-code">CORE_URL</span> and a <span className="inline-code">CORE_REGISTRATION_KEY</span> from <b>Register an app</b> below; it registers on start and shows up here.</Empty></Card> : <>
        <div className="app-summary">
          <span className="pill">{apps.length} apps</span>
          <span className="pill ok">{up} up</span>
          {down > 0 && <span className="pill err">{down} down</span>}
          {apps.length - up - down > 0 && <span className="pill">{apps.length - up - down} unknown</span>}
        </div>
        <div className="app-tiles"><InstallingCard />{apps.map(a => <AppTile key={a.id} a={a} />)}</div>
      </>}
      {settings && <RegisterApp />}
    </>
  )
}

/** Register an app by hand: a one-time key for one slug, so the app's .env never holds a key that enrolls other apps. */
function RegisterApp() {
  const [slug, setSlug] = useState('')
  const [made, setMade] = useState<{ slug: string; key: string; replace: boolean } | null>(null)
  const [err, setErr] = useState('')
  const make = async (e: React.FormEvent) => {
    e.preventDefault(); setErr('')
    try {
      const r = await api.post<{ key: string; enrollment_key: { slug: string; replace: boolean } }>(`${V1}/enrollment-keys`, { slug: slug.trim().toLowerCase() })
      setMade({ slug: r.enrollment_key.slug, key: r.key, replace: r.enrollment_key.replace })
    } catch (x) { setErr(x instanceof Error ? x.message : String(x)) }
  }
  return (
    <details className="card register-app mt">
      <summary><b>Register an app</b><span className="muted small">A one-time key for any Pocket app built with the Go SDK</span></summary>
      <div className="card-body">
        <form className="row" onSubmit={make} style={{ gap: 8 }}>
          <input value={slug} onChange={e => setSlug(e.target.value)} placeholder="app slug, e.g. notes" aria-label="App slug" style={{ width: 220 }} />
          <button className="btn" disabled={!slug.trim()}>Make key</button>
        </form>
        {err && <p className="bad small mt-s">{err}</p>}
        {made && <>
          {made.replace && <div className="callout warn mt-s">{made.slug} is already enrolled: this key replaces it (new token and sign-in secret) when used.</div>}
          <pre className="mt-s">{`CORE_URL=${window.location.origin}\nCORE_REGISTRATION_KEY=${made.key}`}</pre>
        </>}
        <p className="muted small">The key works for that slug only, once, for 24 hours. The app's first registration returns its own token, which it stores and uses from then on. Full manifest format: <code>docs/manifest.md</code>.</p>
      </div>
    </details>
  )
}

function AppTile({ a }: { a: App }) {
  const navigate = useNavigate()
  const [iconOk, setIconOk] = useState(true)
  const pub = a.public_url || a.url
  const icon = a.icon ? (a.icon.startsWith('http') ? a.icon : pub.replace(/\/$/, '') + a.icon) : ''
  const state = a.status === 'ok' ? 'ok' : a.status === 'down' ? 'err' : ''
  return (
    <div className="app-tile" role="link" tabIndex={0} onClick={() => navigate(`/apps/${a.slug}`)} onKeyDown={e => { if (e.key === 'Enter') navigate(`/apps/${a.slug}`) }}>
      <div className="app-tile-head">
        <span className="app-tile-icon">{icon && iconOk ? <img src={icon} alt="" onError={() => setIconOk(false)} /> : a.name[0]}</span>
        <div className="grow">
          <div className="app-tile-name">{a.name}</div>
          <div className="app-tile-meta">{a.version ? formatVersion(a.version) : 'no version'}</div>
        </div>
        <span className={`pill ${state}`} title={a.status === 'down' ? a.last_error : when(a.last_seen_at)}>{a.status === 'ok' ? 'Up' : a.status === 'down' ? 'Down' : 'Unknown'}</span>
      </div>
      {a.description && <p className="app-tile-desc">{a.description}</p>}
      {a.status === 'down' && a.last_error && <p className="app-tile-err">{a.last_error}</p>}
      <div className="app-tile-foot">
        <span className="env" title={`${a.env_prefix}_URL\ninternal ${a.url}`}>{a.env_prefix}_*</span>
        <span className="muted small" title={when(a.last_seen_at)}>seen {ago(a.last_seen_at || a.last_check_at)}</span>
        <span className="grow" />
        {pub && <a className="btn sm" href={a.open_url || pub} target="_blank" rel="noreferrer" onClick={e => e.stopPropagation()}
          title={a.open_url && a.open_url !== pub.replace(/\/$/, '') ? 'Opens signed in with your Pocket Core account' : undefined}>Open<Icon name="external" size={13} /></a>}
      </div>
    </div>
  )
}

interface Detail { app: App; webhooks: Webhook[]; oidc_client: OIDCClient | null }

function AppDetail({ slug, onChange }: { slug: string; onChange: () => void }) {
  const { toast } = useToast()
  const navigate = useNavigate()
  const [sp] = useSearchParams()
  const { user, status } = useApp()
  const [removing, setRemoving] = useState(false)
  const admin = user?.role === 'admin'
  const { data, loading, error, reload } = useAsync(() => api.get<Detail>(`${V1}/apps/${slug}`), [slug])
  // Optional parts Core switched on for the app when it asked (Photos' bundled Immich).
  const { data: addons } = useAsync(() => admin ? api.get<{ addons: { addon: string; label: string; state: string; message: string }[] }>(`${V1}/apps/${slug}/addons`).catch(() => null) : Promise.resolve(null), [slug, admin])
  const [edit, setEdit] = useState(false)
  const [confirm, setConfirm] = useState<'delete' | 'rotate' | 'enroll' | null>(null)
  const [newToken, setNewToken] = useState('')
  const [enrollKey, setEnrollKey] = useState('')
  const [form, setForm] = useState<Partial<App>>({})
  if (loading && !data) return <Loading />
  if (error || !data) return <div className="callout danger">{error || 'Not found'}</div>
  const { app: a, webhooks, oidc_client: oc } = data
  const check = async () => { await api.post(`${V1}/apps/${slug}/check`); await reload(); toast('Checked') }
  const save = async (e: React.FormEvent) => { e.preventDefault(); await api.put(`${V1}/apps/${slug}`, form); setEdit(false); await reload(); onChange(); toast('Saved') }
  const rotate = async () => { const r = await api.post<{ token: string }>(`${V1}/apps/${slug}/rotate`); setNewToken(r.token); setConfirm(null) }
  const enroll = async () => { const r = await api.post<{ key: string }>(`${V1}/enrollment-keys`, { slug }); setEnrollKey(r.key); setConfirm(null) }
  const del = async () => { await api.del(`${V1}/apps/${slug}`); onChange(); navigate('/apps') }
  const man = a.manifest as { publishes?: string[]; subscribes?: { topics: string; url: string }[] }
  return (
    <>
      <PageHeader title={<span className="row"><Dot status={a.status} />{a.name}</span>} sub={<span>{a.slug} · {a.description || 'no description'}</span>}
        actions={<><Link className="btn" to="/apps"><Icon name="chevron-left" size={15} />Apps</Link><button type="button" className="btn" onClick={check}><Icon name="refresh" size={15} />Check now</button>{admin && <button type="button" className="btn" onClick={() => { setForm({ name: a.name, description: a.description, url: a.url, public_url: a.public_url, health_path: a.health_path, env_prefix: a.env_prefix, icon: a.icon }); setEdit(true) }}>Edit</button>}</>} />
      {admin && <AppUpdateCallout slug={slug} highlight={sp.get('update') === '1'} onUpdated={() => { reload(); onChange() }} />}
      <div className="two-col">
        <Card title="Registration">
          <dl className="kv">
            {a.custom_name && <><dt>App's own name</dt><dd>{a.app_name}</dd></>}
            <dt>Status</dt><dd>{a.status}{a.last_error && <span className="bad"> — {a.last_error}</span>}</dd>
            <dt>Version</dt><dd>{a.version || '—'}</dd>
            {addons?.addons.some(x => x.state && x.state !== 'absent') && <><dt>Add-ons</dt><dd>{addons.addons.filter(x => x.state && x.state !== 'absent').map(x => <span key={x.addon} title={x.message}>{x.label}{x.state === 'ready' ? ' (on)' : ` (${x.state})`}</span>).reduce<React.ReactNode[]>((acc, el, i) => i ? [...acc, ', ', el] : [el], [])}</dd></>}
            <dt>URL</dt><dd className="mono">{a.url}</dd>
            <dt>Public URL</dt><dd className="mono">{a.public_url || <span className="muted">same as URL</span>}</dd>
            <dt>Health</dt><dd className="mono">{a.health_path}</dd>
            <dt>Env prefix</dt><dd className="mono">{a.env_prefix}_URL · {a.env_prefix}_API_KEY</dd>
            <dt>Token</dt><dd className="mono">{a.token_prefix}…</dd>
            <dt>Last seen</dt><dd>{when(a.last_seen_at) || 'never'}</dd>
            <dt>Last check</dt><dd>{when(a.last_check_at) || 'never'}</dd>
            <dt>Registered</dt><dd>{when(a.created_at)}</dd>
          </dl>
          {admin && <div className="form-actions mt"><button type="button" className="btn" onClick={() => setConfirm('rotate')}>Rotate token</button><button type="button" className="btn" onClick={() => setConfirm('enroll')}>New enrollment key</button><button type="button" className="btn danger" onClick={() => status?.installer && a.slug !== 'core' ? setRemoving(true) : setConfirm('delete')}>Remove app</button></div>}
          {newToken && <div className="mt"><div className="callout success mb-sm">New app token. Put it in the app's token file (<code>core.token</code> in its data folder) and restart the app.</div><Secret value={newToken} /></div>}
          {enrollKey && <div className="mt"><div className="callout success mb-sm">One-time key for {a.name}, valid 24 hours. Set it as the app's <code>CORE_REGISTRATION_KEY</code>, delete its <code>core.token</code> and restart it: it enrolls again with a new token and sign-in secret. Remove the variable afterwards.</div><Secret value={enrollKey} /></div>}
        </Card>
        <div className="grid" style={{ gap: 16 }}>
          <Card title="Events">
            <div className="small"><b>Publishes:</b> {man.publishes?.length ? man.publishes.map(t => <span key={t} className="badge cat" style={{ marginRight: 4 }}>{t}</span>) : <span className="muted">not declared</span>}</div>
            <div className="small mt-sm"><b>Webhooks:</b></div>
            {webhooks.length === 0 ? <p className="muted small">none</p> : <table className="table compact"><tbody>{webhooks.map(w => <tr key={w.id}><td className="mono small">{w.topics}</td><td className="mono small">{w.url}</td><td>{w.enabled ? <span className="ok">on</span> : <span className="muted">off</span>}</td></tr>)}</tbody></table>}
            <p className="muted small mt-sm">Manage and test webhooks under <Link to="/events">Events</Link>.</p>
          </Card>
          <Card title="Single sign-on">
            {oc ? <dl className="kv"><dt>Client id</dt><dd className="mono">{oc.client_id}</dd><dt>Secret</dt><dd>{oc.has_secret ? 'set' : 'public client (PKCE)'}</dd><dt>Redirects</dt><dd className="mono">{oc.redirect_uris.join('\n')}</dd><dt>Issuer</dt><dd className="mono">{window.location.origin}</dd></dl>
              : <p className="muted small">This app did not ask for an OIDC client in its manifest. Add one under Settings → Single sign-on if it supports OpenID Connect.</p>}
          </Card>
        </div>
      </div>
      <Card title="Manifest" className="mt"><pre>{JSON.stringify(a.manifest, null, 2)}</pre></Card>
      {edit && <Modal title="Edit app" onClose={() => setEdit(false)}>
        <form onSubmit={save} className="grid" style={{ gap: 12 }}>
          <Field label="Name" help={`Shown everywhere in Pocket Core and on paired phones; empty = the app's own name (${a.app_name})`}><input value={form.name || ''} placeholder={a.app_name} onChange={e => setForm(f => ({ ...f, name: e.target.value }))} /></Field>
          <Field label="Description"><input value={form.description || ''} onChange={e => setForm(f => ({ ...f, description: e.target.value }))} /></Field>
          <Field label="URL" help="How Core and sibling apps reach it"><input value={form.url || ''} onChange={e => setForm(f => ({ ...f, url: e.target.value }))} /></Field>
          <Field label="Public URL" help="What paired phones open; empty = same as URL"><input value={form.public_url || ''} onChange={e => setForm(f => ({ ...f, public_url: e.target.value }))} /></Field>
          <div className="two-col tight"><Field label="Health path"><input value={form.health_path || ''} onChange={e => setForm(f => ({ ...f, health_path: e.target.value }))} /></Field><Field label="Env prefix"><input value={form.env_prefix || ''} onChange={e => setForm(f => ({ ...f, env_prefix: e.target.value }))} /></Field></div>
          <Field label="Icon" help="Absolute URL or a path under the app URL"><input value={form.icon || ''} onChange={e => setForm(f => ({ ...f, icon: e.target.value }))} /></Field>
          <div className="form-actions"><button type="button" className="btn" onClick={() => setEdit(false)}>Cancel</button><button className="btn primary">Save</button></div>
        </form>
      </Modal>}
      {removing && <RemoveModal app={a} onClose={() => setRemoving(false)} onRemoved={() => { onChange(); navigate('/apps') }} />}
      {confirm === 'delete' && <Confirm title="Remove app" message={<>Remove <b>{a.name}</b> from the registry? Its service entry, webhooks and SSO client go with it. The app itself keeps running and can register again.</>} onConfirm={del} onCancel={() => setConfirm(null)} />}
      {confirm === 'enroll' && <Confirm title="New enrollment key" message={<>Make a one-time key that lets <b>{a.name}</b> enroll again, for an app that lost its token. Whoever uses it becomes {a.name} here: a new app token and sign-in secret, and the old ones stop working. Only give it to this app.</>} onConfirm={enroll} onCancel={() => setConfirm(null)} danger={false} confirmLabel="Make key" />}
      {confirm === 'rotate' && <Confirm title="Rotate app token" message="The current token stops working immediately. You will need to give the app the new one." onConfirm={rotate} onCancel={() => setConfirm(null)} danger={false} />}
    </>
  )
}
