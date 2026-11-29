import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import type { Preferences } from '../api/auth'
import { browserLanguage } from '../i18n'
import { setTheme } from '../lib/theme'

/**
 * Applies the language and theme saved in the account, while someone is signed
 * in. The theme is always the account's. The language is the account's once
 * the user has chosen one; until then it is the browser's. Both modules keep
 * the last choice in this browser's storage, so the next page load (and the
 * sign-in page) starts the way the app looked last time.
 */
export function PreferencesSync({ preferences }: { preferences: Preferences }) {
  const { i18n } = useTranslation()
  const { locale, theme } = preferences

  useEffect(() => {
    const wanted = locale ?? browserLanguage()
    if (i18n.resolvedLanguage !== wanted) void i18n.changeLanguage(wanted)
  }, [locale, i18n])

  useEffect(() => {
    setTheme(theme)
  }, [theme])

  return null
}
