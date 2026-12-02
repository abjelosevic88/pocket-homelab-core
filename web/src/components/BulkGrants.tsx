import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { ago } from '../lib/format'
import type { App, AppLink, User } from '../lib/types'
import { useAsync, useToast } from './ui'

// Bulk export and import (move:export / move:import) reach a person's whole
// data in every app at once, so Core issues them only while an admin's grant
// is open: a run window, or standing for an app that reads every night
// (Pocket Insights). Apps refused for want of one send the admin here with
// ?confirm=<app>&user=<email>.

interface Grant { id: number; app: string; app_name: string; user_email: string; user_name: string; scope: string; expires_at?: string; granted_by?: string; created_at: string }

const SCOPE_WORD: Record<string, string> = { 'move:export': 'export', 'move:import': 'import' }
const WINDOWS = [
  { value: '60', label: '1 hour' },
  { value: '1440', label: '24 hours' },
  { value: 'standing', label: 'Until I end it' },
]

function until(iso?: string) {
  if (!iso) return 'standing'
  const mins = Math.round((new Date(iso).getTime() - Date.now()) / 60000)
  return mins < 60 ? `${Math.max(mins, 1)} min left` : `${Math.round(mins / 60)} h left`
}

export function BulkGrants({ links, apps }: { links: AppLink[]; apps: App[] }) {
  const { toast } = useToast()
  const [sp, setSp] = useSearchParams()
  const { data, reload } = useAsync(() => api.get<{ grants: Grant[] }>(`${V1}/link-grants`).catch(() => ({ grants: [] as Grant[] })), [])
  const { data: users } = useAsync(() => api.get<User[]>(`${V1}/users`).catch(() => [] as User[]), [])
  // the apps that declared move:* somewhere, with the scopes they asked for
  const acting = useMemo(() => {
    const m = new Map<string, { name: string; scopes: Set<string> }>()
    for (const l of links) if (SCOPE_WORD[l.scope]) {
      const cur = m.get(l.app_slug) || { name: l.app_name, scopes: new Set<string>() }
      cur.scopes.add(l.scope); m.set(l.app_slug, cur)
    }
    return m
  }, [links])
  const asked = sp.get('confirm') || ''
  const [app, setApp] = useState(asked)
  const [user, setUser] = useState(sp.get('user') || '')
  const [what, setWhat] = useState<string[]>(['move:export'])
  const [win, setWin] = useState('60')
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => { if (asked) ref.current?.scrollIntoView({ block: 'start' }) }, [asked])
  useEffect(() => { if (!app && acting.size) setApp(acting.has('move') ? 'move' : [...acting.keys()][0]) }, [acting, app])
  useEffect(() => { if (!user && users?.length) setUser(users[0].email) }, [users, user])
  if (acting.size === 0 && !(data?.grants || []).length) return null

  const offered = acting.get(app)?.scopes || new Set<string>()
  const toggle = (sc: string) => setWhat(w => w.includes(sc) ? w.filter(x => x !== sc) : [...w, sc])
  const scopes = what.filter(sc => offered.has(sc))
  const grant = async () => {
    await api.post(`${V1}/link-grants`, { app, user, scopes, ...(win === 'standing' ? { standing: true } : { minutes: Number(win) }) })
    reload(); toast('Confirmed')
    if (asked) { sp.delete('confirm'); sp.delete('user'); setSp(sp, { replace: true }) }
  }
  const end = async (g: Grant) => { await api.del(`${V1}/link-grants/${g.id}`); reload(); toast('Ended') }

  return (
    <div className="lk-rules" ref={ref}>
      <div className="lk-rules-h"><b>Bulk export and import</b><span className="muted small">
        Copying a person’s whole data out of every app (or into it) needs your confirmation each time, for that app and that person. Pocket Move asks for a run; an app that reads every night (Pocket Insights) keeps a standing one.</span></div>
      {asked && <p className="small"><b>{acting.get(asked)?.name || asked}</b> is waiting for your confirmation{sp.get('user') ? <> to act for <b>{sp.get('user')}</b></> : null}.</p>}
      {(data?.grants || []).map(g => (
        <div key={g.id} className="link-scope">
          <div className="grow">
            <div><b>{g.app_name}</b> may {SCOPE_WORD[g.scope] || g.scope} for <b>{g.user_name || g.user_email}</b> <span className={`badge${g.expires_at ? '' : ' warn'}`}>{until(g.expires_at)}</span></div>
            <div className="muted small">Confirmed {ago(g.created_at)}{g.granted_by ? ` by ${g.granted_by}` : ''}</div>
          </div>
          <button type="button" className="btn sm" onClick={() => end(g)}>End</button>
        </div>))}
      {acting.size > 0 && (
        <div className="row wrap" style={{ gap: 8, alignItems: 'center', marginTop: 8 }}>
          <select value={app} onChange={e => setApp(e.target.value)} aria-label="App">
            {[...acting].map(([slug, a]) => <option key={slug} value={slug}>{apps.find(x => x.slug === slug)?.name || a.name}</option>)}
          </select>
          <span className="muted small">for</span>
          <select value={user} onChange={e => setUser(e.target.value)} aria-label="Person">
            {(users || []).filter(u => !u.disabled).map(u => <option key={u.id} value={u.email}>{u.name || u.email}</option>)}
          </select>
          {['move:export', 'move:import'].filter(sc => offered.has(sc)).map(sc => (
            <label key={sc} className="small"><input type="checkbox" checked={what.includes(sc)} onChange={() => toggle(sc)} /> {SCOPE_WORD[sc]}</label>))}
          <select value={win} onChange={e => setWin(e.target.value)} aria-label="How long">
            {WINDOWS.map(w => <option key={w.value} value={w.value}>{w.label}</option>)}
          </select>
          <button type="button" className="btn primary sm" disabled={!app || !user || scopes.length === 0} onClick={grant}>Confirm</button>
        </div>)}
    </div>
  )
}
