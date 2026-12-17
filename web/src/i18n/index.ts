// Interface languages with i18next (https://www.i18next.com/) and react-i18next.
// Signed in, the language saved in the account wins (components/PreferencesSync.tsx).
// Otherwise (and on the sign-in pages): the last language used in this browser,
// else the browser's language, else English.
import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'
import { en } from './en'
import { ru } from './ru'
import { de } from './de'

export const LANGUAGES = ['en', 'ru', 'de'] as const
export type Language = (typeof LANGUAGES)[number]

// Each language is named in itself, so people find theirs whatever is shown now.
export const LANGUAGE_NAMES: Record<Language, string> = { en: 'English', ru: 'Русский', de: 'Deutsch' }

export const LANGUAGE_STORAGE_KEY = 'framepage.language'

// Keys are flat ("health.ok"), so dots and colons in them are not separators.
void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { en: { translation: en }, ru: { translation: ru }, de: { translation: de } },
    supportedLngs: LANGUAGES,
    nonExplicitSupportedLngs: true, // "ru-RU" from the browser counts as "ru", "de-AT" and "de-CH" as "de"
    fallbackLng: 'en',
    keySeparator: false,
    nsSeparator: false,
    interpolation: { escapeValue: false }, // React escapes already
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: LANGUAGE_STORAGE_KEY,
      caches: ['localStorage'],
    },
  })

// Keep <html lang> in step with the interface, for screen readers and hyphenation.
const setHtmlLang = (lng: string) => document.documentElement.setAttribute('lang', lng.split('-')[0] ?? 'en')
setHtmlLang(i18n.resolvedLanguage ?? 'en')
i18n.on('languageChanged', setHtmlLang)

/** The browser's preferred language among ours, else English. */
export function browserLanguage(): Language {
  for (const tag of navigator.languages ?? []) {
    const base = tag.split('-')[0]?.toLowerCase()
    const found = LANGUAGES.find((l) => l === base)
    if (found) return found
  }
  return 'en'
}

/** The current interface language, one of LANGUAGES. */
export function currentLanguage(): Language {
  const lng = i18n.resolvedLanguage
  return LANGUAGES.find((l) => l === lng) ?? 'en'
}

/**
 * A text put in the middle of a sentence ("Director, screenplay"): its first
 * letter becomes small, except in German, where nouns keep their capital.
 */
export function midSentence(s: string): string {
  return currentLanguage() === 'de' ? s : s.charAt(0).toLocaleLowerCase() + s.slice(1)
}

export default i18n
