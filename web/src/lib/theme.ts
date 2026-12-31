// Light and dark theme.
//
// With no choice saved, the app follows the device (prefers-color-scheme, in
// styles.css). Once the person presses the toggle, the choice is saved in
// localStorage and written on <html data-theme="...">, which wins over the
// device. index.html applies the saved choice before the first paint, so the
// page does not flash white in dark mode.
import { useSyncExternalStore } from 'react'

export type Theme = 'light' | 'dark'

const STORAGE_KEY = 'trazo.theme'
const listeners = new Set<() => void>()

function isTheme(value: unknown): value is Theme {
  return value === 'light' || value === 'dark'
}

// savedTheme is the choice from an earlier visit, or null to follow the device.
export function savedTheme(): Theme | null {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    return isTheme(saved) ? saved : null
  } catch {
    return null // without localStorage (strict private mode)
  }
}

// currentTheme is the theme on screen right now.
export function currentTheme(): Theme {
  const set = document.documentElement.dataset.theme
  if (isTheme(set)) return set
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function setTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // without localStorage the choice lasts until the page is reloaded
  }
  listeners.forEach((notify) => notify())
}

function subscribe(notify: () => void) {
  listeners.add(notify)
  // The device can change on its own (automatic dark mode at night).
  const media = window.matchMedia?.('(prefers-color-scheme: dark)')
  media?.addEventListener?.('change', notify)
  return () => {
    listeners.delete(notify)
    media?.removeEventListener?.('change', notify)
  }
}

// useTheme gives the theme on screen and redraws the component when it changes.
export function useTheme() {
  return useSyncExternalStore(subscribe, currentTheme, () => 'light' as Theme)
}
