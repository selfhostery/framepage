//! The few texts the app shows itself (the menu), in the web app's languages.
//! The language is the system's; anything else gets English.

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

    pub fn texts(self) -> &'static Texts {
        match self {
            Lang::En => &Texts {
                change_server: "Change server…",
                reload: "Reload",
                quit: "Quit",
            },
            Lang::Ru => &Texts {
                change_server: "Сменить сервер…",
                reload: "Обновить",
                quit: "Выйти",
            },
            Lang::De => &Texts {
                change_server: "Server wechseln…",
                reload: "Neu laden",
                quit: "Beenden",
            },
        }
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
}
