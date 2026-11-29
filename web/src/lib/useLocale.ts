import { useTranslation } from 'react-i18next'
import { LANGUAGES, type Language } from '../i18n'

/** The interface language, one of LANGUAGES; the component re-renders when it changes. */
export function useLocale(): Language {
  const { i18n } = useTranslation()
  return LANGUAGES.find((l) => l === i18n.resolvedLanguage) ?? 'en'
}
