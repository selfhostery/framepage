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

  'common.loading': 'Загрузка…',
  'splash.errorTitle': 'Сервер не отвечает',
  'splash.retry': 'Повторить',

  'setup.title': 'Создайте администратора',
  'setup.intro':
    'Это первый запуск Framepage. Администратор — такой же пользователь, но ещё управляет сервером. Эта форма появляется только один раз.',
  'setup.submit': 'Создать и войти',
  'setup.submitting': 'Создаём…',

  'login.title': 'Вход',
  'login.submit': 'Войти',
  'login.submitting': 'Входим…',

  'field.email': 'Email',
  'field.password': 'Пароль',
  'field.password2': 'Повторите пароль',
  'hint.email': 'Для входа.',
  'password.rulesTitle': 'Правила пароля',
  'password.ruleMet': 'выполнено',
  'password.rule.length': 'Не меньше 10 символов',
  'password.rule.lower': 'Строчная буква',
  'password.rule.upper': 'Заглавная буква',
  'password.rule.digit': 'Цифра',
  'password.rule.symbol': 'Символ, например ! ? # - или пробел',

  'menu.open': 'Меню аккаунта',
  'menu.signOut': 'Выйти',
  'role.admin': 'администратор',
  'role.user': 'пользователь',

  'error.invalid_credentials': 'Неверный email или пароль.',
  'error.already_set_up': 'Администратор уже создан. Обновите страницу и войдите.',
  'error.network': 'Нет связи с сервером. Проверьте, что он запущен, и повторите.',
  'error.generic': 'Что-то пошло не так. Повторите.',

  'fieldError.required': 'Заполните поле.',
  'fieldError.invalid': 'Проверьте поле.',
  'fieldError.email.invalid': 'Введите email вида name@example.com.',
  'fieldError.email.too_long': 'Не больше 254 символов.',
  'fieldError.password.weak': 'Пароль не выполняет все правила ниже.',
  'fieldError.password.too_short': 'Не меньше 10 символов.',
  'fieldError.password.too_long': 'Не больше 256 символов.',
  'fieldError.password2.mismatch': 'Пароли не совпадают.',
}
