import 'i18next'
import type { en } from './en'

// Type-checked keys: t('health.ok') compiles, t('health.typo') doesn't.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof en }
    keySeparator: false
    nsSeparator: false
  }
}
