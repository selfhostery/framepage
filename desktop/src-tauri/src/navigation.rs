//! Where the window may go: the app's own address screen and the user's
//! server stay in it; any other web address opens in the system's browser.

use url::Url;

/// What to do with a navigation of the window or a new window it asks for.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Decision {
    /// Load it in the window.
    Stay,
    /// Hand it to the system (the default browser, the mail app).
    OpenOutside,
    /// Neither: a scheme we don't hand anywhere.
    Refuse,
}

/// The address screen's own origin: `tauri://localhost` on Linux and macOS,
/// `http://tauri.localhost` on Windows (WebView2 has no custom schemes).
pub fn app_url(path: &str) -> Url {
    let base = if cfg!(windows) {
        "http://tauri.localhost/"
    } else {
        "tauri://localhost/"
    };
    Url::parse(base)
        .and_then(|b| b.join(path))
        .expect("a valid app URL")
}

/// Is this one of the app's own pages (the address screen)? Only this
/// platform's exact origin: the same scheme and host, no port, no user.
pub fn is_app_page(url: &Url) -> bool {
    // A `tauri:` URL's origin is opaque (never equal), so the parts are compared.
    let app = app_url("");
    url.scheme() == app.scheme()
        && url.host_str() == app.host_str()
        && url.port() == app.port()
        && url.username().is_empty()
        && url.password().is_none()
}

/// Decides a navigation of the window (or a new window, which never opens
/// inside the app: `stay` then means the window itself goes there).
pub fn decide(url: &Url, server: Option<&Url>) -> Decision {
    if is_app_page(url) || url.as_str() == "about:blank" {
        return Decision::Stay;
    }
    match url.scheme() {
        "http" | "https" => {
            if server.is_some_and(|s| s.origin() == url.origin()) {
                Decision::Stay
            } else {
                Decision::OpenOutside
            }
        }
        "mailto" => Decision::OpenOutside,
        _ => Decision::Refuse,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn u(s: &str) -> Url {
        Url::parse(s).unwrap()
    }

    #[test]
    fn the_server_stays_in_the_window() {
        let server = u("https://framepage.example.com/");
        for url in [
            "https://framepage.example.com/",
            "https://framepage.example.com/movies/n8q90q3jgz?x=1#top",
            "https://framepage.example.com:443/login",
        ] {
            assert_eq!(decide(&u(url), Some(&server)), Decision::Stay, "{url}");
        }
    }

    #[test]
    fn everything_else_on_the_web_opens_in_the_browser() {
        let server = u("http://framepage.local:4080/");
        for url in [
            "http://framepage.local:4081/",
            "https://framepage.local:4080/",
            "http://framepage.local.example.com:4080/",
            "https://www.themoviedb.org/movie/603",
            "https://app.plex.tv/desktop",
            "mailto:someone@example.com",
        ] {
            assert_eq!(
                decide(&u(url), Some(&server)),
                Decision::OpenOutside,
                "{url}"
            );
        }
        assert_eq!(
            decide(&u("https://framepage.example.com/"), None),
            Decision::OpenOutside
        );
    }

    #[test]
    fn the_app_pages_stay_and_odd_schemes_are_refused() {
        assert_eq!(decide(&app_url("index.html"), None), Decision::Stay);
        assert_eq!(decide(&u("about:blank"), None), Decision::Stay);
        for url in [
            "file:///C:/Windows/notepad.exe",
            "javascript:alert(1)",
            "ms-settings:privacy",
            "tauri://evil/",
        ] {
            assert_eq!(decide(&u(url), None), Decision::Refuse, "{url}");
        }
    }

    #[test]
    fn only_the_platforms_own_app_origin_is_the_app() {
        let (own, other) = if cfg!(windows) {
            (
                "http://tauri.localhost/index.html",
                "tauri://localhost/index.html",
            )
        } else {
            (
                "tauri://localhost/index.html",
                "http://tauri.localhost/index.html",
            )
        };
        assert!(is_app_page(&u(own)));
        for url in [
            other,
            "http://tauri.localhost:8080/index.html",
            "https://tauri.localhost/index.html",
            "http://user@tauri.localhost/index.html",
            "tauri://localhost:1/index.html",
            "tauri://localhost.example.com/",
            "http://evil.tauri.localhost/",
        ] {
            assert!(!is_app_page(&u(url)), "{url}");
        }
    }

    #[test]
    fn app_url_is_the_platforms_own() {
        assert!(is_app_page(&app_url("index.html")));
        assert!(app_url("index.html").path().ends_with("/index.html"));
    }
}
