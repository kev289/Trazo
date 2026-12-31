// The current site: the one the screens show (stock, movements, kiosk).
//
// The choice is chosen with the site selector at the top and saved in
// localStorage, so it survives a reload and a kiosk keeps its site.
//   - An admin can pick any active site or "all sites" (saved as "all").
//   - An operator always works at their own site: the saved choice is ignored.
// A saved site that no longer exists (deleted or deactivated) falls back to
// "all sites" instead of showing an empty screen.
import { useEffect, useRef, useSyncExternalStore } from 'react'
import { useSession } from '@/features/auth/api'
import { useSites, type Site } from './api'

const STORAGE_KEY = 'trazo.site'
const ALL = 'all'
const listeners = new Set<() => void>()

// savedSite is the id saved earlier, or null for "all sites".
export function savedSite(): string | null {
  try {
    const value = localStorage.getItem(STORAGE_KEY)
    return value && value !== ALL ? value : null
  } catch {
    return null // without localStorage (strict private mode)
  }
}

// saveSite stores the choice (null = all sites) and tells every screen.
export function saveSite(siteId: string | null) {
  try {
    localStorage.setItem(STORAGE_KEY, siteId ?? ALL)
  } catch {
    // without localStorage the choice lasts until the page is reloaded
  }
  listeners.forEach((notify) => notify())
}

function subscribe(notify: () => void) {
  listeners.add(notify)
  // Another tab of the same browser changed it.
  const onStorage = (e: StorageEvent) => {
    if (e.key === STORAGE_KEY) notify()
  }
  window.addEventListener('storage', onStorage)
  return () => {
    listeners.delete(notify)
    window.removeEventListener('storage', onStorage)
  }
}

export type CurrentSite = {
  siteId: string | null // null = every site
  site: Site | null
  sites: Site[] // the active sites, to choose from
  canChange: boolean // false for an operator
  ready: boolean // false while the session or the sites load
  setSite: (siteId: string | null) => void
}

export function useCurrentSite(): CurrentSite {
  const session = useSession()
  const sitesQuery = useSites()
  const saved = useSyncExternalStore(subscribe, savedSite, () => null)

  const profile = session.data
  const sites = sitesQuery.data ?? []
  const isOperator = profile?.user.role === 'operator'

  let siteId: string | null
  if (isOperator) {
    siteId = profile?.user.site_id ?? null
  } else {
    // While the sites load the saved id is trusted; once they arrive, an id
    // that is not among them falls back to all sites.
    siteId = saved && (!sitesQuery.data || sites.some((s) => s.id === saved)) ? saved : null
  }

  const fromList = sites.find((s) => s.id === siteId) ?? null
  // An operator's site may be missing from the list (deactivated): the
  // session still knows its name.
  const site =
    fromList ??
    (isOperator && profile?.site
      ? { id: profile.site.id, name: profile.site.name, active: true, created_at: '' }
      : null)

  return {
    siteId,
    site,
    sites,
    canChange: !isOperator,
    ready: profile !== undefined && !sitesQuery.isPending,
    setSite: saveSite,
  }
}

// useOnSiteChange calls onChange when another site is chosen, here or in
// another tab. Loading the session or the sites is not a change.
export function useOnSiteChange(onChange: () => void) {
  const latest = useRef(onChange)
  latest.current = onChange

  useEffect(() => {
    let last = savedSite()
    return subscribe(() => {
      const now = savedSite()
      if (now === last) return
      last = now
      latest.current()
    })
  }, [])
}
