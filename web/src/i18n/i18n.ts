import { createContext, useContext } from 'react'
import { en, type MessageKey } from './en'
import { ru } from './ru'

// All UI text goes through t(key). Adding a language = one more file + entry here.
export const LOCALES = { en, ru } as const
export type Locale = keyof typeof LOCALES
export const LOCALE_NAMES: Record<Locale, string> = { en: 'English', ru: 'Русский' }

export const LOCALE_STORAGE_KEY = 'framepage.locale'

export function detectLocale(): Locale {
  try {
    const saved = localStorage.getItem(LOCALE_STORAGE_KEY)
    if (saved && saved in LOCALES) return saved as Locale
  } catch {
    // storage blocked: fall back to the browser language
  }
  return navigator.language.toLowerCase().startsWith('ru') ? 'ru' : 'en'
}

export type Vars = Record<string, string | number>

export interface I18n {
  locale: Locale
  setLocale: (l: Locale) => void
  t: (key: MessageKey, vars?: Vars) => string
}

export function translate(locale: Locale, key: MessageKey, vars?: Vars): string {
  return LOCALES[locale][key].replace(/\{(\w+)\}/g, (m, name: string) => (vars && name in vars ? String(vars[name]) : m))
}

export const I18nContext = createContext<I18n | null>(null)

export function useI18n(): I18n {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18n must be used inside <I18nProvider>')
  return ctx
}
