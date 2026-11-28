// App health: every registered app at a glance, the ones that need a look first.
// GET /api/v1/fleet (admin) — health checks, the SDK outbox each app reports,
// webhook deliveries, newer releases in the catalog, Core's database waits.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { ago, formatVersion, shortName } from '../lib/format'
import type { App } from '../lib/types'
import { AppIcon } from '../components/AppIcon'
import { Icon } from '../components/icons'
import { Card, Empty, Loading, PageHeader, useAsync } from '../components/ui'

type Outbox = { pending: number; retrying: number; actions_pending: number; actions_retrying: number }
type FleetApp = {
  slug: string; name: string; icon?: string; url?: string; status: string; last_error?: string; checked_at?: string
  health_ms: number; version?: string; latest?: string; behind: boolean; sdk?: string; sdk_old: boolean
  outbox?: Outbox; hooks_failed: number; hooks_retrying: number; issues: string[]
}
type Fleet = {
  apps: FleetApp[]; need_a_look: number; behind: number; sdk_old: number; sdk_current: string
  core: { version: string; uptime_s: number; listeners: number; health_interval_s: number; deliveries: Record<string, number>; db: { recent_waits: number; recent_wait_ms_avg: number; waits_total: number; wait_ms_avg: number } }
}

const asApp = (a: FleetApp) => ({ name: a.name, icon: a.icon, url: a.url || '', public_url: a.url || '' }) as unknown as App

export default function Health() {
  const [tick, setTick] = useState(0)
  const { data, loading, error } = useAsync(() => api.get<Fleet>(`${V1}/fleet`), [tick])
  const [showAll, setShowAll] = useState(false)
  if (loading && !data) return <Loading />
  if (error || !data) return <div className="callout danger">{error || 'Could not load app health'}</div>
  const needs = data.apps.filter(a => a.issues.length > 0)
  const fine = data.apps.filter(a => a.issues.length === 0)
  const db = data.core.db
  return (
    <>
      <PageHeader title="App health" sub={`Each app is checked every ${data.core.health_interval_s} s, spread out so they don't all run at once.`}
        actions={<button type="button" className="btn" onClick={() => setTick(t => t + 1)}><Icon name="refresh" size={15} />Refresh</button>} />
      <div className="kpis">
        <Kpi icon="alert" tone={needs.length ? 'err' : 'ok'} value={needs.length} label={needs.length ? 'Need a look' : 'All apps fine'} />
        <Kpi icon="download" tone={data.behind ? 'warn' : ''} value={data.behind} label="Have a newer version" to="/apps" />
        <Kpi icon="layers" tone="" value={data.sdk_old} label="On an older SDK" />
        <Kpi icon="database" tone={db.recent_wait_ms_avg >= 50 ? 'warn' : ''} value={db.recent_waits ? `${db.recent_wait_ms_avg.toFixed(1)} ms` : '0'}
          label={db.recent_waits ? `Database waits, last minute (${db.recent_waits})` : 'Database waits, last minute'} />
      </div>
      <Card title={<><Icon name="alert" size={16} />Need a look</>} flush>
        {needs.length === 0 ? <Empty title="Nothing to fix" icon="check-circle">Every app answers, sends its events and gets Core's.</Empty> :
          <div className="fleet-list">{needs.map(a => <Row key={a.slug} a={a} />)}</div>}
      </Card>
      <div className="mt" />
      <Card title={<><Icon name="check-circle" size={16} />Fine ({fine.length})</>}
        actions={<button type="button" className="btn sm ghost" onClick={() => setShowAll(v => !v)}>{showAll ? 'Hide' : 'Show'}</button>} flush>
        {showAll && <div className="fleet-list">{fine.map(a => <Row key={a.slug} a={a} />)}</div>}
      </Card>
      <p className="muted small mt">"Older SDK" means the app was built before the current Core SDK ({data.sdk_current}); it still works, it just misses the newest fixes, such as staying signed in while Core restarts.</p>
    </>
  )
}

function Row({ a }: { a: FleetApp }) {
  const facts: string[] = []
  facts.push(formatVersion(a.version || ''))
  if (a.behind && a.latest) facts.push(`${a.latest} available`)
  if (a.status === 'ok') facts.push(`${a.health_ms} ms`)
  if (a.outbox && a.outbox.pending > 0) facts.push(`${a.outbox.pending} events waiting`)
  if (a.hooks_retrying > 0) facts.push(`${a.hooks_retrying} deliveries retrying`)
  facts.push(a.sdk_old ? 'older SDK' : 'current SDK')
  if (a.checked_at) facts.push(`checked ${ago(a.checked_at)}`)
  return (
    <Link to={`/apps/${a.slug}`} className="fleet-row" title={a.last_error || undefined}>
      <AppIcon a={asApp(a)} />
      <span className="grow">
        <span className="name">{shortName(a.name)}</span>
        <span className="meta">{facts.filter(Boolean).join(' · ')}</span>
        {a.issues.length > 0 && <span className="fleet-issues">{a.issues.map(i => <span key={i} className="chip sm">{i}</span>)}</span>}
      </span>
      <span className={`status-dot ${a.status}`} />
    </Link>
  )
}

function Kpi({ to, icon, value, label, tone = '' }: { to?: string; icon: string; value: React.ReactNode; label: string; tone?: string }) {
  const body = <><span className="kpi-ico"><Icon name={icon} size={19} /></span><span><span className="kpi-n">{value}</span><span className="kpi-l">{label}</span></span></>
  return to ? <Link to={to} className={`kpi ${tone}`}>{body}</Link> : <div className={`kpi ${tone}`}>{body}</div>
}
