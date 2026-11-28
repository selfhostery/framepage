// English texts: the source of keys. Every key here must also exist in ru.ts
// (TypeScript checks it). Keys are flat strings; dots are only for grouping.
export const en = {
  'app.tagline': 'Your own log of everything you watch and read',
  'app.intro': 'This is the start of the web app. Features arrive step by step.',

  'health.checking': 'Checking the server…',
  'health.ok': 'Server is up',
  'health.version': 'version {{version}}',
  'health.down': 'Server is not answering',

  'settings.language': 'Language',
  'settings.theme': 'Theme',
  'theme.system': 'System',
  'theme.light': 'Light',
  'theme.dark': 'Dark',
} as const

export type MessageKey = keyof typeof en
