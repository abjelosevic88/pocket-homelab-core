import React, { useState } from 'react'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { Confirm, Field, Loading, Modal, Switch, errMsg, useAsync, useToast } from '../components/ui'
import { Icon } from '../components/icons'

interface Member { email: string; name: string }
interface Space { id: string; name: string; kind: 'household' | 'partner' | 'custom'; members: Member[]; space_id?: number; can_manage?: boolean; can_delete: boolean }

const first = (m: Member) => (m.name || m.email).split(' ')[0]

/** Settings → Spaces: the groups a person shares things with in every app. */
export function MySpaces() {
  const { user } = useApp()
  const { toast } = useToast()
  const { data, reload } = useAsync(() => api.get<Space[]>(`${V1}/me/spaces`), [])
  const { data: people } = useAsync(() => api.get<Member[]>(`${V1}/me/people`), [])
  const [edit, setEdit] = useState<Space | 'new' | null>(null)
  const [ask, setAsk] = useState<{ space: Space; what: 'leave' | 'delete' } | null>(null)
  if (!data) return <Loading />
  const others = (people || []).filter(p => p.email !== user?.email)
  return (
    <div className="stack loose">
      <section className="set-section">
        <div className="set-section-head">
          <span className="set-app-ico"><Icon name="users" size={17} /></span>
          <div className="grow"><h3>Your spaces</h3><p>Who you share with. Everything you keep stays yours until you pick a space for it in an app, and then the people in that space see it too.</p></div>
          <div className="row"><button type="button" className="btn sm primary" disabled={!others.length} onClick={() => setEdit('new')}><Icon name="plus" size={14} />New space</button></div>
        </div>
        <div className="set-section-body">
          <ul className="list" style={{ listStyle: 'none', margin: 0, padding: 0 }}>
            {data.map(s => (
              <li key={s.id} className="row" style={{ alignItems: 'center', gap: 12, padding: '10px 0', borderBottom: '1px solid var(--line)' }}>
                <div className="grow" style={{ minWidth: 0 }}>
                  <div style={{ fontWeight: 600 }}>{s.name}{s.kind === 'partner' && <span className="badge" style={{ marginLeft: 8 }}>Partner</span>}</div>
                  <div className="muted small">{s.kind === 'household' ? `Everyone with an account here · ${s.members.length}` : s.members.map(first).join(', ')}</div>
                </div>
                {s.kind !== 'household' && <>
                  <button type="button" className="btn sm ghost" onClick={() => setEdit(s)}><Icon name="edit" size={14} />Edit</button>
                  {s.can_delete
                    ? <button type="button" className="btn sm ghost" aria-label={`Delete ${s.name}`} onClick={() => setAsk({ space: s, what: 'delete' })}><Icon name="trash" size={14} /></button>
                    : <button type="button" className="btn sm ghost" onClick={() => setAsk({ space: s, what: 'leave' })}><Icon name="log-out" size={14} />Leave</button>}
                </>}
              </li>
            ))}
          </ul>
          {!others.length && <p className="muted small mt-s">You're the only person on this box. Spaces need someone else with an account.</p>}
        </div>
      </section>
      {edit && <SpaceModal space={edit === 'new' ? null : edit} people={others} onClose={() => setEdit(null)} onSaved={async () => { setEdit(null); await reload(); toast('Saved') }} />}
      {ask && <Confirm
        title={ask.what === 'delete' ? `Delete ${ask.space.name}?` : `Leave ${ask.space.name}?`}
        message={ask.what === 'delete' ? 'Things shared with this space go back to being seen only by whoever made them.' : 'You stop seeing what the others share with this space.'}
        confirmLabel={ask.what === 'delete' ? 'Delete' : 'Leave'}
        onCancel={() => setAsk(null)}
        onConfirm={async () => {
          try {
            if (ask.what === 'delete') await api.del(`${V1}/me/spaces/${ask.space.space_id}`)
            else await api.post(`${V1}/me/spaces/${ask.space.space_id}/leave`)
            setAsk(null); await reload()
          } catch (e) { toast(errMsg(e), 'err') }
        }} />}
    </div>
  )
}

function SpaceModal({ space, people, onClose, onSaved }: { space: Space | null; people: Member[]; onClose: () => void; onSaved: () => void }) {
  const { user } = useApp()
  const { toast } = useToast()
  const canManage = !space || (space.can_manage ?? space.can_delete)
  const [name, setName] = useState(space?.name || '')
  const [partner, setPartner] = useState(space?.kind === 'partner')
  const [picked, setPicked] = useState<Set<string>>(() => new Set((space?.members || []).map(m => m.email).filter(e => e !== user?.email)))
  const [busy, setBusy] = useState(false)
  const toggle = (email: string) => setPicked(p => {
    const n = new Set(partner ? [] : p)
    if (p.has(email)) n.delete(email); else n.add(email)
    return n
  })
  const ok = name.trim() !== '' && (!canManage || (picked.size > 0 && (!partner || picked.size === 1)))
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!ok) return
    setBusy(true)
    try {
      const body = canManage ? { name: name.trim(), kind: partner ? 'partner' : 'custom', members: [...picked] } : { name: name.trim() }
      if (space) await api.put(`${V1}/me/spaces/${space.space_id}`, body)
      else await api.post(`${V1}/me/spaces`, body)
      onSaved()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title={space ? `Edit ${space.name}` : 'New space'} onClose={onClose} size="sm"
      footer={<><button type="button" className="btn" onClick={onClose}>Cancel</button><button type="submit" form="space-form" className="btn primary" disabled={!ok || busy}>{space ? 'Save' : 'Create'}</button></>}>
      <form id="space-form" onSubmit={save} className="stack">
        <Field label="Name"><input autoFocus value={name} maxLength={60} placeholder={partner ? 'Us two' : 'The kids, Book club…'} onChange={e => setName(e.target.value)} /></Field>
        <div className="row" style={{ alignItems: 'center', justifyContent: 'space-between' }}>
          <span>Just the two of us</span>
          <Switch on={partner} disabled={!canManage} label="Just the two of us" onChange={v => { setPartner(v); if (v && picked.size > 1) setPicked(new Set([...picked].slice(0, 1))) }} />
        </div>
        <Field label={partner ? 'With' : 'Who is in it'} help={canManage ? "You're always in it." : 'Only whoever made this space can change who is in it.'}>
          <div className="stack tight">
            {people.map(p => (
              <label key={p.email} className="row" style={{ alignItems: 'center', gap: 10, cursor: canManage ? 'pointer' : 'default', opacity: canManage ? 1 : 0.65 }}>
                <input type={partner ? 'radio' : 'checkbox'} name="space-member" disabled={!canManage} checked={picked.has(p.email)} onChange={() => toggle(p.email)} />
                <span className="grow">{p.name || p.email}</span>
                <span className="muted small">{p.email}</span>
              </label>
            ))}
          </div>
        </Field>
      </form>
    </Modal>
  )
}
