// English is the source of truth for translation keys: every other locale
// must provide the same keys (TypeScript checks this).
export const en = {
  'app.tagline': 'your watch & read log',
  'app.skeleton': 'Skeleton is up. Features come next: sign-in, movie search, your list.',
  'health.checking': 'Checking the server…',
  'health.ok': 'Server is running',
  'health.down': 'Server is not responding',
  'health.version': 'version {version}',
  'settings.language': 'Language',
  'settings.theme': 'Theme',
  'theme.system': 'System',
  'theme.light': 'Light',
  'theme.dark': 'Dark',
} as const

export type MessageKey = keyof typeof en
