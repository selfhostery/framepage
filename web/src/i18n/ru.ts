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
  'login.noAccount': 'Нет аккаунта?',
  'login.toRegister': 'Зарегистрироваться',

  'register.title': 'Регистрация',
  'register.submit': 'Зарегистрироваться',
  'register.submitting': 'Регистрируем…',
  'register.closedTitle': 'Регистрация закрыта',
  'register.closedText': 'Новые аккаунты сейчас не создаются. Попросите администратора открыть регистрацию.',
  'register.haveAccount': 'Уже есть аккаунт?',
  'register.toLogin': 'Войти',

  'server.title': 'Настройки сервера',
  'server.registration': 'Регистрация',
  'server.registrationOpen': 'Открыта',
  'server.registrationClosed': 'Закрыта',
  'server.registrationOpenHint': 'По этой ссылке аккаунт может создать любой, кто её знает. Закройте регистрацию, когда все присоединятся.',
  'server.registrationClosedHint': 'Создать аккаунт никто не может. Откройте регистрацию, чтобы пустить новых людей.',
  'server.copy': 'Копировать',
  'server.copied': 'Скопировано',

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
  'menu.server': 'Настройки сервера',
  'menu.signOut': 'Выйти',
  'role.admin': 'администратор',
  'role.user': 'пользователь',

  'error.invalid_credentials': 'Неверный email или пароль.',
  'error.already_set_up': 'Администратор уже создан. Обновите страницу и войдите.',
  'error.registration_closed': 'Регистрация закрыта. Попросите администратора открыть её.',
  'error.forbidden': 'Это может только администратор.',
  'error.network': 'Нет связи с сервером. Проверьте, что он запущен, и повторите.',
  'error.generic': 'Что-то пошло не так. Повторите.',

  'fieldError.required': 'Заполните поле.',
  'fieldError.invalid': 'Проверьте поле.',
  'fieldError.email.invalid': 'Введите email вида name@example.com.',
  'fieldError.email.too_long': 'Не больше 254 символов.',
  'fieldError.email.taken': 'Этот email уже зарегистрирован. Войдите.',
  'fieldError.password.weak': 'Пароль не выполняет все правила ниже.',
  'fieldError.password.too_short': 'Не меньше 10 символов.',
  'fieldError.password.too_long': 'Не больше 256 символов.',
  'fieldError.password2.mismatch': 'Пароли не совпадают.',
}
