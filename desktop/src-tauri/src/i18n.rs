//! The few texts the app shows itself (the menus, the tray, the notifications
//! of what waits in the bell), in the web app's languages. The language is
//! the system's; anything else gets English. The bell's texts are the web
//! app's own (web/src/i18n, `bell.*`), so a notification says what the bell says.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Lang {
    En,
    Ru,
    De,
}

pub struct Texts {
    pub change_server: &'static str,
    pub reload: &'static str,
    pub quit: &'static str,
    pub open: &'static str,
    pub autostart: &'static str,
}

impl Lang {
    pub fn from_tag(tag: &str) -> Lang {
        match tag
            .split(['-', '_'])
            .next()
            .unwrap_or("")
            .to_ascii_lowercase()
            .as_str()
        {
            "ru" => Lang::Ru,
            "de" => Lang::De,
            _ => Lang::En,
        }
    }

    pub fn system() -> Lang {
        sys_locale::get_locale().map_or(Lang::En, |tag| Lang::from_tag(&tag))
    }

    /// The language's code, as the API takes it (`?lang=`).
    pub fn code(self) -> &'static str {
        match self {
            Lang::En => "en",
            Lang::Ru => "ru",
            Lang::De => "de",
        }
    }

    pub fn texts(self) -> &'static Texts {
        match self {
            Lang::En => &Texts {
                change_server: "Change server…",
                reload: "Reload",
                quit: "Quit",
                open: "Open Framepage",
                autostart: "Start with Windows",
            },
            Lang::Ru => &Texts {
                change_server: "Сменить сервер…",
                reload: "Обновить",
                quit: "Выйти",
                open: "Открыть Framepage",
                autostart: "Запускать вместе с Windows",
            },
            Lang::De => &Texts {
                change_server: "Server wechseln…",
                reload: "Neu laden",
                quit: "Beenden",
                open: "Framepage öffnen",
                autostart: "Mit Windows starten",
            },
        }
    }

    /// The tray icon's tooltip: the app, and what waits in the bell.
    pub fn tooltip(self, count: u64) -> String {
        if count == 0 {
            return "Framepage".to_owned();
        }
        let waiting = match self {
            Lang::En => format!("{count} waiting"),
            Lang::Ru => match plural_ru(count) {
                Plural::One => format!("ждёт {count}"),
                _ => format!("ждут {count}"),
            },
            Lang::De => format!("{count} offen"),
        };
        format!("Framepage · {waiting}")
    }

    /// "Plex is read: <account>" (`bell.importReady`, `bell.importReadyAccount`).
    pub fn import_ready(self, account: Option<&str>) -> String {
        let read = match self {
            Lang::En => "Plex is read",
            Lang::Ru => "Plex прочитан",
            Lang::De => "Plex ist eingelesen",
        };
        match account {
            Some(account) => format!("{read}: {account}"),
            None => read.to_owned(),
        }
    }

    /// "<n> titles are ready to import." (`bell.importReadyText`).
    pub fn import_ready_text(self, titles: u64) -> String {
        match (self, self.plural(titles)) {
            (Lang::En, Plural::One) => format!("{titles} title is ready to import."),
            (Lang::En, _) => format!("{titles} titles are ready to import."),
            (Lang::Ru, Plural::One) => format!("{titles} тайтл готов к импорту."),
            (Lang::Ru, Plural::Few) => format!("{titles} тайтла готовы к импорту."),
            (Lang::Ru, _) => format!("{titles} тайтлов готовы к импорту."),
            (Lang::De, Plural::One) => format!("{titles} Titel ist bereit zum Importieren."),
            (Lang::De, _) => format!("{titles} Titel sind bereit zum Importieren."),
        }
    }

    /// `bell.plexSignIn` and `bell.plexSignInText`.
    pub fn plex_signin(self, account: Option<&str>) -> (String, String) {
        let account = account.unwrap_or(match self {
            Lang::En => "your Plex account",
            Lang::Ru => "вашего аккаунта Plex",
            Lang::De => "Ihr Plex-Konto",
        });
        match self {
            Lang::En => (
                "Plex signed you out".to_owned(),
                format!("Plex no longer accepts Framepage’s sign-in for {account}. Connect it again in your settings."),
            ),
            Lang::Ru => (
                "Вход в Plex истёк".to_owned(),
                format!("Plex больше не принимает вход Framepage для {account}. Подключите его снова в настройках."),
            ),
            Lang::De => (
                "Plex hat Sie abgemeldet".to_owned(),
                format!("Plex akzeptiert die Anmeldung von Framepage für {account} nicht mehr. Verbinden Sie es in Ihren Einstellungen erneut."),
            ),
        }
    }

    /// `bell.serverDown` and `bell.serverDownText`.
    pub fn server_down(self, server: Option<&str>) -> (String, String) {
        let server = server.unwrap_or(match self {
            Lang::En => "A server",
            Lang::Ru => "Сервер",
            Lang::De => "Ein Server",
        });
        match self {
            Lang::En => (
                format!("{server} can’t be reached"),
                "Framepage hasn’t reached this server for more than a day. It keeps trying by itself.".to_owned(),
            ),
            Lang::Ru => (
                format!("{server} недоступен"),
                "Framepage не может связаться с этим сервером больше суток. Попытки продолжаются сами.".to_owned(),
            ),
            Lang::De => (
                format!("{server} ist nicht erreichbar"),
                "Framepage hat diesen Server seit über einem Tag nicht erreicht. Framepage versucht es automatisch weiter.".to_owned(),
            ),
        }
    }

    /// "Plex: <n> titles with suggestions" (`bell.plex`).
    pub fn suggestions(self, titles: u64) -> String {
        match (self, self.plural(titles)) {
            (Lang::En, Plural::One) => format!("Plex: {titles} title with suggestions"),
            (Lang::En, _) => format!("Plex: {titles} titles with suggestions"),
            (Lang::Ru, Plural::One) => format!("Plex: предложения для {titles} тайтла"),
            (Lang::Ru, _) => format!("Plex: предложения для {titles} тайтлов"),
            (Lang::De, _) => format!("Plex: {titles} Titel mit Vorschlägen"),
        }
    }

    /// "and <n> more titles" (`bell.more`).
    pub fn more(self, titles: u64) -> String {
        match (self, self.plural(titles)) {
            (Lang::En, Plural::One) => format!("and {titles} more title"),
            (Lang::En, _) => format!("and {titles} more titles"),
            (Lang::Ru, Plural::One) => format!("и ещё {titles} тайтл"),
            (Lang::Ru, Plural::Few) => format!("и ещё {titles} тайтла"),
            (Lang::Ru, _) => format!("и ещё {titles} тайтлов"),
            (Lang::De, Plural::One) => format!("und {titles} weiterer Titel"),
            (Lang::De, _) => format!("und {titles} weitere Titel"),
        }
    }

    /// The menu item that installs an update: "Update to 1.2.3".
    pub fn update_to(self, version: &str) -> String {
        match self {
            Lang::En => format!("Update to {version}"),
            Lang::Ru => format!("Обновить до {version}"),
            Lang::De => format!("Auf {version} aktualisieren"),
        }
    }

    /// The same item while the update is downloaded and installed.
    pub fn updating(self, version: &str) -> String {
        match self {
            Lang::En => format!("Updating to {version}…"),
            Lang::Ru => format!("Обновление до {version}…"),
            Lang::De => format!("Aktualisierung auf {version}…"),
        }
    }

    /// The notification of a new version: its title and text.
    pub fn update_available(self, version: &str) -> (String, String) {
        let item = self.update_to(version);
        match self {
            Lang::En => (
                format!("Framepage {version} is available"),
                format!(
                    "To install it, choose “{item}” in the menu of the window or of the tray icon."
                ),
            ),
            Lang::Ru => (
                format!("Доступен Framepage {version}"),
                format!("Чтобы установить, выберите «{item}» в меню окна или значка в трее."),
            ),
            Lang::De => (
                format!("Framepage {version} ist verfügbar"),
                format!(
                    "Wählen Sie zum Installieren „{item}“ im Menü des Fensters oder des Tray-Symbols."
                ),
            ),
        }
    }

    /// The notification of an update that failed: its title and text.
    pub fn update_failed(self) -> (&'static str, &'static str) {
        match self {
            Lang::En => (
                "Framepage couldn’t update",
                "Nothing was changed. Try again later from the menu.",
            ),
            Lang::Ru => (
                "Не удалось обновить Framepage",
                "Ничего не изменилось. Попробуйте позже ещё раз из меню.",
            ),
            Lang::De => (
                "Framepage konnte nicht aktualisiert werden",
                "Es wurde nichts geändert. Versuchen Sie es später über das Menü erneut.",
            ),
        }
    }

    fn plural(self, n: u64) -> Plural {
        match self {
            Lang::Ru => plural_ru(n),
            Lang::En | Lang::De if n == 1 => Plural::One,
            _ => Plural::Many,
        }
    }
}

/// The plural forms the texts need (CLDR's one, few, many).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Plural {
    One,
    Few,
    Many,
}

/// Russian's rule: 1, 21, 31… one; 2–4, 22–24… few; the rest many.
fn plural_ru(n: u64) -> Plural {
    match (n % 10, n % 100) {
        (1, r) if r != 11 => Plural::One,
        (2..=4, r) if !(12..=14).contains(&r) => Plural::Few,
        _ => Plural::Many,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn language_from_the_system_tag() {
        assert_eq!(Lang::from_tag("ru-RU"), Lang::Ru);
        assert_eq!(Lang::from_tag("de_AT"), Lang::De);
        assert_eq!(Lang::from_tag("DE"), Lang::De);
        assert_eq!(Lang::from_tag("en-GB"), Lang::En);
        assert_eq!(Lang::from_tag("fr-FR"), Lang::En);
        assert_eq!(Lang::from_tag(""), Lang::En);
    }

    #[test]
    fn russian_plurals() {
        for (n, form) in [
            (1, Plural::One),
            (21, Plural::One),
            (11, Plural::Many),
            (2, Plural::Few),
            (24, Plural::Few),
            (12, Plural::Many),
            (5, Plural::Many),
            (0, Plural::Many),
            (111, Plural::Many),
            (101, Plural::One),
        ] {
            assert_eq!(plural_ru(n), form, "{n}");
        }
    }

    #[test]
    fn texts_with_numbers() {
        assert_eq!(Lang::En.tooltip(0), "Framepage");
        assert_eq!(Lang::En.tooltip(3), "Framepage · 3 waiting");
        assert_eq!(Lang::Ru.tooltip(1), "Framepage · ждёт 1");
        assert_eq!(Lang::Ru.tooltip(5), "Framepage · ждут 5");
        assert_eq!(Lang::De.tooltip(2), "Framepage · 2 offen");
        assert_eq!(Lang::En.import_ready_text(1), "1 title is ready to import.");
        assert_eq!(Lang::Ru.import_ready_text(3), "3 тайтла готовы к импорту.");
        assert_eq!(
            Lang::Ru.import_ready_text(25),
            "25 тайтлов готовы к импорту."
        );
        assert_eq!(Lang::De.suggestions(1), "Plex: 1 Titel mit Vorschlägen");
        assert_eq!(Lang::Ru.more(2), "и ещё 2 тайтла");
        assert_eq!(Lang::En.import_ready(Some("owner")), "Plex is read: owner");
        assert_eq!(Lang::De.import_ready(None), "Plex ist eingelesen");
        assert_eq!(Lang::Ru.server_down(None).0, "Сервер недоступен");
    }

    #[test]
    fn update_texts() {
        assert_eq!(Lang::En.update_to("1.2.3"), "Update to 1.2.3");
        assert_eq!(Lang::Ru.update_to("1.2.3"), "Обновить до 1.2.3");
        assert_eq!(Lang::De.update_to("1.2.3"), "Auf 1.2.3 aktualisieren");
        assert_eq!(Lang::Ru.updating("1.2.3"), "Обновление до 1.2.3…");
        let (title, body) = Lang::En.update_available("1.2.3");
        assert_eq!(title, "Framepage 1.2.3 is available");
        assert!(body.contains("“Update to 1.2.3”"));
        // The notification names the menu item as the menu shows it.
        for lang in [Lang::En, Lang::Ru, Lang::De] {
            let (_, body) = lang.update_available("0.4.0");
            assert!(body.contains(&lang.update_to("0.4.0")), "{lang:?}");
            assert!(!lang.update_failed().0.is_empty());
        }
    }
}
