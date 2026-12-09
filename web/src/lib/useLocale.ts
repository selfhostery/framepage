import { useTranslation } from 'react-i18next'
import { useMe } from '../api/auth'
import { browserLanguage, LANGUAGES, type Language } from '../i18n'

/** The interface language, one of LANGUAGES; the component re-renders when it changes. */
export function useLocale(): Language {
  const { i18n } = useTranslation()
  return LANGUAGES.find((l) => l === i18n.resolvedLanguage) ?? 'en'
}

/**
 * The interface language once it is the account's (PreferencesSync switches
 * to it after the sign-in); null until then, so a page that reads texts in
 * the language waits instead of asking twice.
 */
export function useAccountLocale(): Language | null {
  const lang = useLocale()
  const me = useMe()
  if (!me.data) return null
  return (me.data.preferences.locale ?? browserLanguage()) === lang ? lang : null
}
