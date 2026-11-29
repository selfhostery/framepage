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

  'common.loading': 'Loading…',
  'splash.errorTitle': 'Can’t reach the server',
  'splash.retry': 'Try again',

  'setup.title': 'Create the administrator',
  'setup.intro':
    'This is Framepage’s first run. The administrator is a regular user who also manages the server. This form appears only once.',
  'setup.submit': 'Create and sign in',
  'setup.submitting': 'Creating…',

  'login.title': 'Sign in',
  'login.submit': 'Sign in',
  'login.submitting': 'Signing in…',

  'field.email': 'E-mail',
  'field.password': 'Password',
  'field.password2': 'Repeat password',
  'hint.email': 'Used to sign in.',
  'password.rulesTitle': 'Password rules',
  'password.ruleMet': 'done',
  'password.rule.length': 'At least 10 characters',
  'password.rule.lower': 'A lowercase letter',
  'password.rule.upper': 'An uppercase letter',
  'password.rule.digit': 'A digit',
  'password.rule.symbol': 'A symbol, e.g. ! ? # - or a space',

  'menu.open': 'Account menu',
  'menu.signOut': 'Sign out',
  'role.admin': 'administrator',
  'role.user': 'user',

  'error.invalid_credentials': 'Wrong e-mail or password.',
  'error.already_set_up': 'The administrator already exists. Reload the page and sign in.',
  'error.network': 'No connection to the server. Check that it’s running and try again.',
  'error.generic': 'Something went wrong. Try again.',

  'fieldError.required': 'Fill this in.',
  'fieldError.invalid': 'Check this field.',
  'fieldError.email.invalid': 'Enter an e-mail like name@example.com.',
  'fieldError.email.too_long': 'At most 254 characters.',
  'fieldError.password.weak': 'The password doesn’t meet all the rules below.',
  'fieldError.password.too_short': 'At least 10 characters.',
  'fieldError.password.too_long': 'At most 256 characters.',
  'fieldError.password2.mismatch': 'Passwords don’t match.',
} as const

export type MessageKey = keyof typeof en
