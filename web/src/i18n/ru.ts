import type { MessageKey } from './en'

// Russian texts: exactly the keys of en.ts (TypeScript reports a missing or extra key).
export const ru: Record<MessageKey, string> = {
  'app.tagline': 'Ваш собственный журнал всего, что вы смотрите и читаете',
  'app.intro': 'Это начало веб-приложения. Возможности будут появляться по шагам.',

  'health.checking': 'Проверяем сервер…',
  'health.ok': 'Сервер работает',
  'health.version': 'версия {{version}}',
  'health.down': 'Сервер не отвечает',

  'settings.language': 'Язык',
  'settings.theme': 'Тема',
  'theme.system': 'Как в системе',
  'theme.light': 'Светлая',
  'theme.dark': 'Тёмная',
}
