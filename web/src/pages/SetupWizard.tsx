import { useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { bundledIcon } from '../lib/icons'
import { shortName } from '../lib/format'
import type { Release } from '../components/Installer'
import { Icon } from '../components/icons'
import { Loading, Spinner, errMsg } from '../components/ui'
import { AddressPanel, type AddressCommit } from '../components/BoxAddress'
import { AddressRailStatus, AddressReadyBanner, useBoxAddress } from '../components/AddressWatch'
import { RemotePanel } from '../components/RemoteAccess'

// First-run setup of a Core that is not on a Pocket Box (install.sh on any Linux machine): pick the
// apps to start with, as Pocket Box's bundles or one by one, and Core installs them one after the
// other (internal/server/setup.go). On a Pocket Box, BoxWizard does this.

interface Bundle { id: string; name: string; description: string; apps: string[] }
interface QueueItem { slug: string; name: string; state: 'waiting' | 'installing' | 'done' | 'failed'; error?: string }
/** What apps need in memory (internal/server/setup_memory.go): per app, and per service one brings along. */
interface MemoryGuide { app_mb: number; helper_over_mb: number; unknown_helper_mb: number; system_mb: number; helpers: { match: string; name: string; mb: number }[] }
interface Setup {
  pending: boolean; bundles: { base: string[]; bundles: Bundle[] }; install: { running: boolean; items: QueueItem[] }
  machine?: { memory_mb: number; swap_mb: number; cores: number }; memory?: MemoryGuide
}

type StepId = 'address' | 'apps' | 'remote' | 'install' | 'done'
const STEPS: { id: StepId; icon: string; title: string; sub: string; optional?: boolean }[] = [
  { id: 'address', icon: 'lock', title: 'Secure address', sub: 'How phones and computers reach Pocket with a padlock. Pocket\'s free address is ready in a minute or two and needs nothing from you; it carries on in the background while you pick your apps.' },
  { id: 'apps', icon: 'grid', title: 'Choose your apps', sub: 'Start with a bundle, then tick or untick single apps. Everything else stays one click away under Apps → Install app.' },
  { id: 'remote', icon: 'globe', title: 'Away from home', sub: 'Reach Pocket from your phone and laptop anywhere, through Tailscale. Your apps keep installing meanwhile.', optional: true },
  { id: 'install', icon: 'download', title: 'Installing', sub: 'One app after the other. You can close this page: the installs carry on, and each app shows up under Apps when it is ready.' },
  { id: 'done', icon: 'check', title: 'All set', sub: 'Your apps are ready. Each one signs you in with your Pocket Core account.' },
]
const DEFAULT_BUNDLE = 'essentials'

function AppIcon({ a }: { a: Release }) {
  const [ok, setOk] = useState(true)
  const src = bundledIcon(a.slug) || a.icon
  return <span className="setup-app-icon">{src && ok ? <img src={src} alt="" onError={() => setOk(false)} /> : shortName(a.name)[0]}</span>
}

// The service the catalog lists first ("immich-server (ghcr.io/immich-app/immich-server:…)"), as
// people know it: Immich, SearXNG, ONLYOFFICE…
const KNOWN: Record<string, string> = { immich: 'Immich', searxng: 'SearXNG', onlyoffice: 'ONLYOFFICE', gotenberg: 'Gotenberg', drawio: 'draw.io', navidrome: 'Navidrome', jellyfin: 'Jellyfin', bazarr: 'Bazarr', libretranslate: 'LibreTranslate', guacd: 'Guacamole', sockpuppetbrowser: 'a browser' }
function serviceName(svc: string): string {
  const [key, img = ''] = svc.replace(')', '').split(' (')
  const fromImage = img.split(':')[0].split('/').pop() || ''
  for (const n of [key.split('-')[0], fromImage.split('-')[0], fromImage]) if (KNOWN[n]) return KNOWN[n]
  return key
}

/** About how much memory an app needs once it runs, in MB. */
function appMB(a: Release, g: MemoryGuide): number {
  let mb = g.app_mb
  for (const svc of a.requires?.services || []) {
    const h = g.helpers.find(h => svc.toLowerCase().includes(h.match))
    mb += (h ? h.mb : g.unknown_helper_mb) + g.helper_over_mb
  }
  return mb
}
const gb = (mb: number) => mb >= 1000 ? `${(mb / 1024).toFixed(1)} GB` : `${Math.round(mb / 10) * 10} MB`

/** The memory the picks need against what this machine has, with the heaviest picks to untick. */
function MemoryMeter({ setup, chosen, installed, known, toggle }: { setup: Setup; chosen: string[]; installed: string[]; known: Map<string, Release>; toggle: (slug: string) => void }) {
  const g = setup.memory, have = setup.machine?.memory_mb || 0
  if (!g || !have || !chosen.length) return null
  const size = (slug: string) => appMB(known.get(slug)!, g)
  const need = g.system_mb + [...chosen, ...installed].reduce((n, s) => n + size(s), 0)
  const pct = need / have
  const state = pct > 1 ? 'over' : pct > 0.8 ? 'tight' : 'ok'
  const heavy = chosen.map(s => ({ slug: s, mb: size(s), name: shortName(known.get(s)!.name) })).filter(h => h.mb >= 120).sort((x, y) => y.mb - x.mb).slice(0, 5)
  return (
    <div className={`mem-meter ${state}`}>
      <div className="mem-meter-head">
        <b>{state === 'over' ? "Too much for this machine's memory" : state === 'tight' ? "Close to this machine's memory" : 'Fits in memory'}</b>
        <span>your picks need about <b>{gb(need)}</b> · this machine has <b>{gb(have)}</b></span>
      </div>
      <div className="mem-meter-bar" role="img" aria-label={`About ${Math.round(pct * 100)}% of this machine's memory`}><span style={{ width: `${Math.min(100, Math.round(pct * 100))}%` }} /></div>
      {state !== 'ok' && <p>
        {state === 'over'
          ? 'They would install, and then the machine runs out of memory: pages stop loading and apps show as down. Pick fewer apps; the rest stay one click away under Apps → Install app.'
          : 'It will work, but may feel slow when several apps are busy at once.'}
        {heavy.length > 0 && <> The heaviest of your picks (click to leave one out):</>}
      </p>}
      {state !== 'ok' && heavy.length > 0 && <div className="mem-meter-heavy">
        {heavy.map(h => <button key={h.slug} type="button" className="btn sm" onClick={() => toggle(h.slug)} title={`Leave ${h.name} out`}>{h.name} <em>≈ {gb(h.mb)}</em><Icon name="x" size={12} /></button>)}
      </div>}
    </div>
  )
}

/** What an app brings along, so a big one (Immich, ONLYOFFICE…) is no surprise. */
function extra(a: Release): string {
  const r = a.requires
  if (!r) return ''
  if (r.services?.length) return `+ ${serviceName(r.services[0])}`
  if (r.docker_socket || r.host_network || r.privileged) return 'needs extra access'
  return ''
}

/** Pocket on NixOS: an app only the machine's own configuration can add (it needs services a rebuild sets up). */
const nixOnly = (a?: Release) => !!a && a.managed === 'nix' && a.available === false && !a.installed

function AppTile({ a, on, toggle }: { a: Release; on: boolean; toggle: (slug: string) => void }) {
  const off = a.managed === 'nix' && !a.present // the NixOS configuration's, not Core's to pick
  return (
    <label className={`setup-app ${(on && !off) || a.present ? 'on' : ''} ${a.present ? 'have' : ''} ${off ? 'nix-only' : ''}`}
      title={nixOnly(a) ? `Can't be installed from Pocket Core: add "${a.slug}" to services.pocket.apps in your NixOS configuration and rebuild` : off ? a.managed_note : a.description}>
      <input type="checkbox" checked={(on && !off) || a.present} disabled={a.present || off} onChange={() => toggle(a.slug)} />
      <AppIcon a={a} />
      <span className="grow">
        <b>{shortName(a.name)}</b>
        <span>{a.present ? 'Installed' : nixOnly(a) ? 'Add it in your NixOS config' : off ? 'In your NixOS config' : extra(a) || a.description}</span>
      </span>
      <span className="setup-check"><Icon name="check" size={12} /></span>
    </label>
  )
}

export default function SetupWizard() {
  const navigate = useNavigate()
  const { refresh, status } = useApp()
  const [setup, setSetup] = useState<Setup | null>(null)
  const [apps, setApps] = useState<Release[] | null>(null)
  const [err, setErr] = useState('')
  const steps = STEPS.filter(s => (s.id !== 'address' || status?.box_address) && (s.id !== 'remote' || status?.box_remote))
  const [step, setStep] = useState<StepId>(steps[0].id)
  // The address carries on in the background after the first step: followed on every step (side rail, banner).
  const addr = useBoxAddress(!!status?.box_address, step)
  const [bundles, setBundles] = useState<Set<string>>(new Set())
  const [picked, setPicked] = useState<Set<string>>(new Set())
  const [busy, setBusy] = useState(false)
  const [all, setAll] = useState(false) // the whole catalog, to tick single apps
  // Continue on the address step saves the option picked there, then goes on.
  const commit: AddressCommit = useRef(null)
  const [saving, setSaving] = useState(false)
  const leaveAddress = async () => {
    setSaving(true)
    try { if (!commit.current || await commit.current()) setStep('apps') } finally { setSaving(false) }
  }

  // The bundles, the catalog, and whether installs are already under way (a reload mid-install).
  useEffect(() => {
    Promise.all([api.get<Setup>(`${V1}/first-apps`), api.get<{ apps: Release[] }>(`${V1}/installer`)])
      .then(([s, cat]) => {
        setSetup(s)
        // Apps only a NixOS configuration can add stay in the list, greyed out with how.
        setApps(cat.apps.filter(a => a.slug !== 'core' && (a.available !== false || a.managed === 'nix')))
        if (s.install.items.length) { setStep(s.install.running ? 'install' : 'done'); return }
        const first = s.bundles.bundles.find(b => b.id === DEFAULT_BUNDLE) || s.bundles.bundles[0]
        if (first) { setBundles(new Set([first.id])); setPicked(new Set(first.apps)) }
      })
      .catch(e => setErr(errMsg(e)))
  }, [])

  // At the end: the address Pocket ended up at (a new name means signing in there once more).
  useEffect(() => {
  }, [step])

  // While installing: follow the queue.
  useEffect(() => {
    if (step !== 'install') return
    let stop = false
    const tick = async () => {
      try {
        const s = await api.get<Setup>(`${V1}/first-apps`)
        if (stop) return
        setSetup(s)
        if (!s.install.running) { setStep('done'); return }
      } catch { /* a restart of Core: ask again */ }
      if (!stop) setTimeout(tick, 2000)
    }
    tick()
    return () => { stop = true }
  }, [step])

  const known = useMemo(() => new Map((apps || []).map(a => [a.slug, a])), [apps])
  const categories = useMemo(() => {
    const by = new Map<string, Release[]>()
    for (const a of [...(apps || [])].sort((x, y) => x.name.localeCompare(y.name))) {
      const c = a.category || 'other'
      by.set(c, [...(by.get(c) || []), a])
    }
    return [...by.entries()].sort(([a], [b]) => a.localeCompare(b))
  }, [apps])
  // Apps of the NixOS configuration (managed) come by themselves; only Core's are installed here.
  const chosen = [...picked].filter(s => known.has(s) && !known.get(s)!.present && !known.get(s)!.managed)
  const nixSkipped = [...picked].filter(s => nixOnly(known.get(s))).map(s => shortName(known.get(s)!.name))
  const installed = (apps || []).filter(a => a.present).map(a => a.slug)

  const toggleBundle = (b: Bundle) => {
    const on = new Set(bundles)
    const next = new Set(picked)
    if (on.has(b.id)) {
      on.delete(b.id)
      // Untick the bundle's apps unless another chosen bundle has them too.
      const keep = new Set((setup?.bundles.bundles || []).filter(o => on.has(o.id)).flatMap(o => o.apps))
      b.apps.forEach(s => { if (!keep.has(s)) next.delete(s) })
    } else {
      on.add(b.id)
      b.apps.forEach(s => next.add(s))
    }
    setBundles(on)
    setPicked(next)
  }
  const toggleApp = (slug: string) => {
    const next = new Set(picked)
    if (next.has(slug)) next.delete(slug); else next.add(slug)
    setPicked(next)
  }

  const install = async () => {
    setBusy(true); setErr('')
    try {
      const q = await api.post<Setup['install']>(`${V1}/first-apps/install`, { apps: chosen.map(s => ({ slug: s, name: known.get(s)!.name })) })
      setSetup(s => s && q?.items ? { ...s, install: q } : s) // the rail counts them from the next step on
      setStep(steps.some(s => s.id === 'remote') ? 'remote' : 'install')
    } catch (e) { setErr(errMsg(e)) }
    setBusy(false)
  }
  const finish = async (to: string) => {
    setBusy(true)
    try { await api.post(`${V1}/first-apps/done`) } catch { /* it is offered again next time, no harm */ }
    if (to.startsWith('https://')) { window.location.href = to; return }
    await refresh()
    navigate(to, { replace: true })
  }
  const named = addr && addr.domain && addr.mode !== 'plain' ? `https://core.${addr.domain}` : ''
  const naming = addr && (addr.mode === 'pocket' || addr.mode === 'cloudflare') && !named

  const items = setup?.install.items || []
  const doneN = items.filter(i => i.state === 'done').length
  const failed = items.filter(i => i.state === 'failed')
  const at = Math.max(0, steps.findIndex(s => s.id === step))
  const cur = steps[at]
  const pct = step === 'done' ? 100 : step === 'install' && items.length ? Math.round(60 + 40 * (doneN + failed.length) / items.length) : Math.round(100 * (at + 0.5) / steps.length)

  return (
    <div className="wz">
      <div className="wz-shell">
        <aside className="wz-rail">
          <div className="wz-brand">
            <img src="/favicon.svg" alt="" width={34} height={34} />
            <div>
              <b>Set up {status?.box_name || 'Pocket'}</b>
              <span>{step === 'done' ? 'Done' : step === 'install' || step === 'remote' ? `${doneN} of ${items.length} apps ready` : `${steps.length - 1 - at} steps to go`}</span>
            </div>
          </div>
          <div className="wz-progress" aria-hidden="true"><i style={{ width: `${pct}%` }} /></div>
          <ol className="wz-steps" aria-label="Steps">
            {steps.map((s, n) => (
              <li key={s.id} className={n === at ? 'on' : n < at ? 'done' : ''}>
                <button type="button" disabled aria-current={n === at ? 'step' : undefined} title={s.title}>
                  <span className="wz-dot">{n < at ? <Icon name="check" size={13} /> : <Icon name={s.icon} size={14} />}</span>
                  <span className="wz-label"><b>{s.title}</b>{s.optional && <em>Optional</em>}</span>
                </button>
              </li>
            ))}
          </ol>
          <AddressRailStatus a={addr} />
          <p className="wz-rail-note">Apps can be added and removed any time under Apps.</p>
        </aside>

        <main className="wz-main">
          <section className="wz-step" key={step}>
            <header className="wz-head">
              <span className={`wz-tile ${step === 'done' ? 'ok' : ''}`}><Icon name={cur.icon} size={22} /></span>
              <div>
                <p className="wz-eyebrow">{step === 'done' ? 'Finished' : `Step ${at + 1} of ${steps.length - 1}`}{cur.optional ? ' · optional' : ''}</p>
                <h1>{cur.title}</h1>
              </div>
            </header>
            <p className="wz-sub">{cur.sub}</p>
            <div className="wz-body">
              {err && <div className="callout danger">{err}</div>}
              {step !== 'address' && step !== 'done' && <AddressReadyBanner a={addr} />}
              {step === 'address' && <AddressPanel startOpen commitRef={commit} />}
              {step === 'remote' && <RemotePanel />}
              {step === 'address' || step === 'remote' ? null : !setup || !apps ? (!err && <Loading />) : <>
                {step === 'apps' && <>
                  <MemoryMeter setup={setup} chosen={chosen} installed={installed} known={known} toggle={toggleApp} />
                  <div className="setup-bundles">
                    {setup.bundles.bundles.map(b => (
                      <label key={b.id} className={`address-choice setup-bundle ${bundles.has(b.id) ? 'on' : ''}`}>
                        <input type="checkbox" checked={bundles.has(b.id)} onChange={() => toggleBundle(b)} />
                        <span className="setup-check"><Icon name="check" size={13} /></span>
                        <span className="grow">
                          <span className="setup-bundle-head"><b>{b.name}</b><em>{b.apps.filter(s => known.has(s) && !nixOnly(known.get(s))).length} apps</em></span>
                          <span className="address-text" title={b.description}>{b.description}</span>
                        </span>
                      </label>
                    ))}
                  </div>
                  {nixSkipped.length > 0 && <div className="callout"><Icon name="info" size={15} /><span>
                    <b>{nixSkipped.join(', ')}</b> can't be installed from Pocket Core here: {nixSkipped.length > 1 ? 'they need' : 'it needs'} services only your NixOS configuration sets up. Add {nixSkipped.length > 1 ? 'them' : 'it'} to <code>services.pocket.apps</code> and run <code>sudo nixos-rebuild switch</code>; {nixSkipped.length > 1 ? 'they connect' : 'it connects'} here by {nixSkipped.length > 1 ? 'themselves' : 'itself'}.
                  </span></div>}
                  <div className="setup-cat">
                    <div className="row setup-cat-head">
                      <h3 className="grow">{all ? 'All apps' : `Your apps · ${chosen.length} to install`}</h3>
                      <button type="button" className="btn ghost sm" onClick={() => setAll(!all)}>
                        <Icon name={all ? 'chevron-up' : 'plus'} size={14} />{all ? 'Show only mine' : 'Add or remove single apps'}
                      </button>
                    </div>
                    {!all && (chosen.length || installed.length ? <div className="setup-apps">
                      {[...chosen, ...installed].map(slug => known.get(slug)!).map(a => <AppTile key={a.slug} a={a} on={picked.has(a.slug)} toggle={toggleApp} />)}
                    </div> : <p className="muted small">Nothing picked yet: choose a bundle above, or add single apps.</p>)}
                  </div>
                  {all && categories.map(([cat, list]) => (
                    <div key={cat} className="setup-cat">
                      <h3>{cat.replace(/-/g, ' ')}</h3>
                      <div className="setup-apps">
                        {list.map(a => <AppTile key={a.slug} a={a} on={picked.has(a.slug)} toggle={toggleApp} />)}
                      </div>
                    </div>
                  ))}
                </>}
                {step === 'done' && named && <div className="callout"><Icon name="lock" size={15} /><span>Pocket is at <b>{named}</b> now, with a padlock. Sign in there once more; the address here keeps working on this network.</span></div>}
                {step === 'done' && naming && <div className="callout"><Icon name="refresh" size={15} /><span>The secure address is still being set up. It takes a minute or two more; Settings → System shows how far it got.</span></div>}
                {(step === 'install' || step === 'done') && <ul className="wz-summary setup-queue">
                  {items.map(it => (
                    <li key={it.slug}><span className="setup-queue-row">
                      <span className={`wz-sum-ico ${it.state === 'done' ? 'ok' : ''}`}>
                        {it.state === 'installing' ? <Spinner /> : <Icon name={it.state === 'done' ? 'check' : it.state === 'failed' ? 'alert' : 'clock'} size={14} />}
                      </span>
                      <span className="grow"><b>{it.name}</b>{it.state === 'failed' && <span className="setup-q-err" title={it.error}>{it.error || 'see Apps → Install app'}</span>}</span>
                      <span className={`setup-q-state ${it.state}`}>{it.state === 'installing' ? 'Installing…' : it.state === 'waiting' ? 'Waiting' : it.state === 'done' ? 'Ready' : "Didn't install"}</span>
                    </span></li>
                  ))}
                </ul>}
                {step === 'done' && failed.length > 0 && <p className="muted small">Try the ones that didn't install again under Apps → Install app; the log there says what went wrong.</p>}
              </>}
            </div>
          </section>
          <nav className="wz-nav">
            {step === 'apps' && steps[at - 1]?.id === 'address' && <button type="button" className="btn ghost" onClick={() => setStep('address')}><Icon name="chevron-left" size={15} />Back</button>}
            <span className="grow" />
            {step === 'address' && <button type="button" className="btn primary lg" onClick={leaveAddress} disabled={saving}>{saving ? <Spinner /> : null}Continue{!saving && <Icon name="chevron-right" size={15} />}</button>}
            {step === 'remote' && <button type="button" className="btn primary lg" onClick={() => setStep('install')}>Continue<Icon name="chevron-right" size={15} /></button>}
            {step === 'apps' && <button type="button" className="btn primary lg" onClick={install} disabled={busy || !chosen.length}>
              {busy ? <Spinner /> : null}{chosen.length ? `Install ${chosen.length} app${chosen.length === 1 ? '' : 's'}` : 'Pick at least one app'}{!busy && <Icon name="chevron-right" size={15} />}
            </button>}
            {step === 'install' && <button type="button" className="btn ghost" onClick={() => finish('/apps')} disabled={busy}>Continue while it installs</button>}
            {step === 'done' && <button type="button" className="btn primary lg" onClick={() => finish(named ? `${named}/` : '/')} disabled={busy}>
              {busy ? <Spinner /> : null}{named ? `Open ${named.replace('https://', '')}` : 'Open Pocket Core'}{!busy && <Icon name="chevron-right" size={15} />}
            </button>}
          </nav>
        </main>
      </div>
      {(step === 'apps' || step === 'address') && <button type="button" className="btn ghost sm wz-later" onClick={() => finish('/apps')} disabled={busy}>Pick apps later</button>}
    </div>
  )
}
