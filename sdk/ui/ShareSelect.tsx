// Pocket UI kit — synced from pocket-homelab-core/sdk/ui by scripts/sync-sdk.py. Change it there, not here.
import { useEffect, useState } from 'react'
import { api, V1 } from '../lib/api'

/** One line of a share picker: "" = only me, "household", "space:<n>" (Core docs/spaces.md). */
export interface ShareChoice { value: string; label: string; detail?: string }

let cache: { at: number; choices: ShareChoice[] } | null = null

/** Who you can share with: "Only me", then your spaces from Pocket Core.
 *  The app mounts core.SpacesHandler at /api/v1/pocket/spaces. Returns only
 *  "Only me" without Core, so callers hide the picker when length < 2. */
export function useShareChoices(): ShareChoice[] {
  const [choices, setChoices] = useState<ShareChoice[]>(() => cache?.choices || [{ value: '', label: 'Only me' }])
  useEffect(() => {
    if (cache && Date.now() - cache.at < 30_000) return
    let live = true
    api.get<{ choices: ShareChoice[] }>(`${V1}/pocket/spaces`)
      .then(r => { const c = r?.choices?.length ? r.choices : [{ value: '', label: 'Only me' }]; cache = { at: Date.now(), choices: c }; if (live) setChoices(c) })
      .catch(() => {})
    return () => { live = false }
  }, [])
  return choices
}

/** Plain words for a share value: "Only me", "Us two", "Everyone at home". */
export function shareLabel(value: string, choices: ShareChoice[]): string {
  return choices.find(c => c.value === value)?.label || (value ? 'Shared' : 'Only me')
}

/** "Shared with": one pill per choice (a radio group; the app's own Select
 *  can use useShareChoices instead). Renders nothing until the person is in a
 *  space with someone else. A value the person can no longer pick (they left
 *  the space) stays shown as it is. */
export function ShareSelect({ value, onChange, label = 'Shared with', disabled }: { value: string; onChange: (v: string) => void; label?: string; disabled?: boolean }) {
  const choices = useShareChoices()
  if (choices.length < 2) return null
  const all = choices.some(c => c.value === value) ? choices : [...choices, { value, label: 'A space you left' }]
  return (
    <div className="pocket-share" role="radiogroup" aria-label={label} style={{ display: 'grid', gap: 6 }}>
      <span style={{ fontSize: 13, fontWeight: 550 }}>{label}</span>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
        {all.map(c => {
          const on = c.value === value
          return (
            <button key={c.value || 'me'} type="button" role="radio" aria-checked={on} disabled={disabled} title={c.detail || undefined}
              onClick={() => onChange(c.value)}
              style={{ border: '1px solid ' + (on ? 'var(--accent, #245c43)' : 'var(--line, var(--border, #e0e7df))'), background: on ? 'var(--accent, #245c43)' : 'transparent',
                color: on ? 'var(--accent-contrast, #fff)' : 'inherit', borderRadius: 999, padding: '5px 12px', font: 'inherit', fontSize: 13, cursor: disabled ? 'default' : 'pointer' }}>
              {c.label}
            </button>
          )
        })}
      </div>
    </div>
  )
}
