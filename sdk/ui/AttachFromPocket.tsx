// Pocket UI kit — synced from pocket-homelab-core/sdk/ui by scripts/sync-sdk.py. Change it there, not here.
import { useEffect, useState } from 'react'

/** A file picked in Core's "Attach from Pocket" (Core docs/attach.md): kept by
 *  reference — store uri (pocket://files/file/12) and show title, open url. */
export interface PocketPick { uri: string; app: string; app_name: string; kind: string; id: string; title: string; mime: string; size: number; url: string }

type PocketApp = { pick?: (o: { accept?: string[]; multiple?: boolean; title?: string }) => Promise<PocketPick[]> }
const pocketApp = () => (window as unknown as { pocketApp?: PocketApp }).pocketApp

/** Whether Core's picker is there (the app loads /pocket-ask.js and Core is linked). */
export function usePocketPick(): boolean {
  const [on, setOn] = useState(() => typeof pocketApp()?.pick === 'function')
  useEffect(() => {
    const check = () => setOn(typeof pocketApp()?.pick === 'function')
    window.addEventListener('pocket-app-ready', check)
    window.addEventListener('pocket-ask-available', check)
    check()
    return () => { window.removeEventListener('pocket-app-ready', check); window.removeEventListener('pocket-ask-available', check) }
  }, [])
  return on
}

/** Opens Core's picker; [] when closed or unavailable. */
export async function pickFromPocket(o: { accept?: string[]; multiple?: boolean; title?: string } = {}): Promise<PocketPick[]> {
  const p = pocketApp()?.pick
  return typeof p === 'function' ? p(o) : []
}

/** "From Pocket" button: picks files kept in your other apps (Files, Photos,
 *  Documents…) and hands them to onPick. Hidden when Core's picker isn't there. */
export function AttachFromPocket({ onPick, accept, multiple, label = 'From Pocket', className = 'btn' }: { onPick: (items: PocketPick[]) => void; accept?: string[]; multiple?: boolean; label?: string; className?: string }) {
  const on = usePocketPick()
  if (!on) return null
  return (
    <button type="button" className={className} title="Attach something you keep in another Pocket app"
      onClick={async () => { const items = await pickFromPocket({ accept, multiple }); if (items.length) onPick(items) }}>
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" style={{ marginRight: 6, verticalAlign: '-2px' }}>
        <path d="m21.4 11.6-8.5 8.5a5.5 5.5 0 0 1-7.8-7.8l8.5-8.5a3.7 3.7 0 0 1 5.2 5.2l-8.5 8.5a1.8 1.8 0 0 1-2.6-2.6l7.8-7.8" />
      </svg>
      {label}
    </button>
  )
}
