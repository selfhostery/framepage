// The texts of the address screen in the app's languages (the web app's
// three). The language follows the system's; anything else gets English.
export const texts = {
  en: {
    title: 'Connect to your server',
    lead: 'Framepage runs on your own server. Enter its address, the same one you open in the browser.',
    label: 'Server address',
    connect: 'Connect',
    checking: 'Checking…',
    cancel: 'Cancel',
    httpWarning:
      'This address uses plain http: your password travels unencrypted. Use it only on your own network.',
    later: 'To change the server later: the Framepage menu, Change server (Ctrl+Shift+L).',
    'error.empty': 'Enter the address of your server.',
    'error.invalid': 'This is not a web address. For example: https://framepage.example.com',
    'error.unreachable': 'The server doesn’t answer. Check the address and that the server is running.',
    'error.not_framepage': 'This address answers, but it isn’t a Framepage server.',
    'error.untrusted_certificate':
      'The server’s certificate isn’t trusted on this computer (self-signed, expired or made for another address). Use an address with a trusted certificate, or add the certificate to Windows.',
    'error.save_failed': 'The address couldn’t be saved on this computer.',
  },
  ru: {
    title: 'Подключение к серверу',
    lead: 'Framepage работает на вашем сервере. Введите его адрес, тот же, что вы открываете в браузере.',
    label: 'Адрес сервера',
    connect: 'Подключиться',
    checking: 'Проверяем…',
    cancel: 'Отмена',
    httpWarning:
      'Адрес без https: пароль передаётся незашифрованным. Используйте его только в своей сети.',
    later: 'Сменить сервер можно потом: меню Framepage, «Сменить сервер» (Ctrl+Shift+L).',
    'error.empty': 'Введите адрес вашего сервера.',
    'error.invalid': 'Это не адрес сайта. Например: https://framepage.example.com',
    'error.unreachable': 'Сервер не отвечает. Проверьте адрес и что сервер запущен.',
    'error.not_framepage': 'По этому адресу отвечает не сервер Framepage.',
    'error.untrusted_certificate':
      'Этот компьютер не доверяет сертификату сервера (самоподписанный, просрочен или выпущен для другого адреса). Используйте адрес с доверенным сертификатом или добавьте сертификат в Windows.',
    'error.save_failed': 'Не удалось сохранить адрес на этом компьютере.',
  },
  de: {
    title: 'Mit Ihrem Server verbinden',
    lead: 'Framepage läuft auf Ihrem eigenen Server. Geben Sie seine Adresse ein, dieselbe, die Sie im Browser öffnen.',
    label: 'Serveradresse',
    connect: 'Verbinden',
    checking: 'Wird geprüft…',
    cancel: 'Abbrechen',
    httpWarning:
      'Diese Adresse nutzt einfaches http: Ihr Passwort wird unverschlüsselt übertragen. Nutzen Sie sie nur im eigenen Netzwerk.',
    later: 'Server später wechseln: Menü Framepage, „Server wechseln“ (Strg+Umschalt+L).',
    'error.empty': 'Geben Sie die Adresse Ihres Servers ein.',
    'error.invalid': 'Das ist keine Webadresse. Zum Beispiel: https://framepage.example.com',
    'error.unreachable': 'Der Server antwortet nicht. Prüfen Sie die Adresse und ob der Server läuft.',
    'error.not_framepage': 'Unter dieser Adresse antwortet kein Framepage-Server.',
    'error.untrusted_certificate':
      'Dieser Computer vertraut dem Zertifikat des Servers nicht (selbst signiert, abgelaufen oder für eine andere Adresse ausgestellt). Nutzen Sie eine Adresse mit vertrauenswürdigem Zertifikat, oder fügen Sie das Zertifikat zu Windows hinzu.',
    'error.save_failed': 'Die Adresse konnte auf diesem Computer nicht gespeichert werden.',
  },
}

export function language(tags) {
  for (const tag of tags) {
    const base = String(tag).toLowerCase().split('-')[0]
    if (base in texts) return base
  }
  return 'en'
}
