// Light, dark or the system's choice. The colors themselves are CSS tokens in
// index.css: without a data-theme attribute on <html> they follow the system
// (prefers-color-scheme); data-theme="light" or "dark" is the user's choice.
// Signed in, the choice lives in the account (components/PreferencesSync.tsx
// applies it); this module also keeps the last one in this browser, so the page
// starts with the right colors before the app has loaded and on the sign-in pages.
import { useCallback, useSyncExternalStore } from 'react'

export const THEMES = ['system', 'light', 'dark'] as const
export type Theme = (typeof THEMES)[number]

export const THEME_STORAGE_KEY = 'framepage.theme'

const listeners = new Set<() => void>()

function isTheme(v: unknown): v is Theme {
  return THEMES.some((t) => t === v)
}

/** The saved choice; "system" when nothing (or something unknown) is saved. */
export function storedTheme(): Theme {
  try {
    const v = localStorage.getItem(THEME_STORAGE_KEY)
    return isTheme(v) ? v : 'system'
  } catch {
    return 'system' // storage blocked (private mode): just follow the system
  }
}

/** Puts the choice on <html>, where the CSS tokens pick it up. */
export function applyTheme(theme: Theme) {
  const root = document.documentElement
  if (theme === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', theme)
}

export function setTheme(theme: Theme) {
  try {
    if (theme === 'system') localStorage.removeItem(THEME_STORAGE_KEY)
    else localStorage.setItem(THEME_STORAGE_KEY, theme)
  } catch {
    // storage blocked: the choice lasts until the page is closed
  }
  applyTheme(theme)
  current = theme
  listeners.forEach((l) => l())
}

let current: Theme = storedTheme()

/** The theme choice and a setter, for React components. */
export function useTheme(): [Theme, (theme: Theme) => void] {
  const theme = useSyncExternalStore(
    useCallback((onChange: () => void) => {
      listeners.add(onChange)
      return () => listeners.delete(onChange)
    }, []),
    () => current,
  )
  return [theme, setTheme]
}
