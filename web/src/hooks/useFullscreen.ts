// useFullscreen puts the whole page in the browser's full screen (the kiosk)
// and tells whether it is in it. The browser only allows entering after a
// press or a key, so enter() is called from a button. The person can always
// leave with Escape; the kiosk also has its own exit button.
import { useCallback, useSyncExternalStore } from 'react'

function subscribe(notify: () => void) {
  document.addEventListener('fullscreenchange', notify)
  return () => document.removeEventListener('fullscreenchange', notify)
}

function isFullscreen() {
  return document.fullscreenElement != null
}

export function useFullscreen() {
  const active = useSyncExternalStore(subscribe, isFullscreen, () => false)
  // Some browsers (old iPhones) have no full screen: the kiosk still works,
  // it just keeps the browser bars.
  const supported = typeof document.documentElement.requestFullscreen === 'function'

  const enter = useCallback(async () => {
    if (!supported || isFullscreen()) return
    try {
      await document.documentElement.requestFullscreen()
    } catch {
      // The browser said no (no gesture, a policy): stay in the window.
    }
  }, [supported])

  const exit = useCallback(async () => {
    if (!isFullscreen()) return
    try {
      await document.exitFullscreen()
    } catch {
      // already out
    }
  }, [])

  return { active, supported, enter, exit }
}
