//! Keeps an eye on the bell while the app runs, the window shown or not:
//! reads it every minute (as the web app's bell does), at once after a page
//! of the server loads (a reload) and when the window's session changes (a
//! sign-in or a sign-out in the page: its cookie is looked at every few
//! seconds, which asks the server nothing), shows the count on the tray icon,
//! and tells what is new as notifications of the system. A click on one shows
//! the window on the page the bell's item opens.

use std::collections::hash_map::DefaultHasher;
use std::collections::HashMap;
use std::hash::{Hash, Hasher};
use std::sync::Mutex;
use std::time::{Duration, Instant};

use tauri::{AppHandle, Manager, Runtime};
use tauri_plugin_notification::NotificationExt;
use tokio::sync::Notify;
use url::Url;

use crate::bell::{self, Read, Seen};
use crate::i18n::Lang;
use crate::window::{self, MAIN};
use crate::{tray, AppState};

/// How often the bell is read (the web app's bell: once a minute).
const EVERY: Duration = Duration::from_secs(60);
/// How often the window's session cookie is looked at.
const SESSION_CHECK: Duration = Duration::from_secs(5);

/// What the watch shares with the rest of the app.
#[derive(Default)]
pub struct Watch {
    /// Wakes the watch for a read now.
    wake: Notify,
    /// The pages the shown notifications open (the server and the path), by notification id.
    pages: Mutex<HashMap<i32, (Url, String)>>,
    next_id: Mutex<i32>,
}

impl Watch {
    /// Asks for a read of the bell now (a page of the server loaded).
    pub fn read_now(&self) {
        self.wake.notify_one();
    }
}

pub fn start<R: Runtime>(app: &AppHandle<R>, lang: Lang) {
    let handle = app.clone();
    let _ = app.notification().on_action(move |action| {
        if action.action_id() != "tap" {
            return;
        }
        let page = action.notification().and_then(|n| {
            handle
                .state::<Watch>()
                .pages
                .lock()
                .ok()?
                .get(&n.id())
                .cloned()
        });
        if let Some((server, path)) = page {
            open(&handle, &server, &path);
        } else {
            window::show_main(&handle);
        }
    });
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        // What the bell held at the last read, for which server and session.
        let mut last: Option<(Session, Seen)> = None;
        let mut count = 0;
        // When the bell was read last, and with which session.
        let mut read_at: Option<Instant> = None;
        let mut read_for: Option<Session> = None;
        let mut woken = true;
        loop {
            match session(&app) {
                None => {
                    // No server, or signed out: nothing waits, and the next
                    // read after a sign-in only counts.
                    count = 0;
                    last = None;
                    read_at = None;
                    read_for = None;
                }
                Some((session, cookie)) => {
                    let changed = read_for.as_ref() != Some(&session);
                    let due = read_at.is_none_or(|at| at.elapsed() >= EVERY);
                    if woken || changed || due {
                        read_at = Some(Instant::now());
                        read_for = Some(session.clone());
                        let read = bell::read(&session.server, &cookie, lang).await;
                        // The server may have changed while it was read: then
                        // this answer is no one's any more.
                        if app.state::<AppState>().server().as_ref() == Some(&session.server) {
                            match read {
                                Read::Bell(bell) => {
                                    let seen = last
                                        .as_ref()
                                        .filter(|(s, _)| *s == session)
                                        .map(|(_, seen)| seen);
                                    for news in bell::news(seen, &bell, lang) {
                                        notify(&app, &session.server, news);
                                    }
                                    count = bell.count;
                                    last = Some((session, Seen::of(&bell)));
                                }
                                Read::SignedOut => {
                                    count = 0;
                                    last = None;
                                }
                                Read::Failed => {}
                            }
                        }
                    }
                }
            }
            tray::set_count(&app, count, lang);
            let watch = app.state::<Watch>();
            woken = tokio::select! {
                () = tokio::time::sleep(SESSION_CHECK) => false,
                () = watch.wake.notified() => true,
            };
        }
    });
}

/// Whose bell a read is: the server, and the window's session there (a hash
/// of its cookies, so a new sign-in is a new session).
#[derive(Debug, Clone, PartialEq)]
struct Session {
    server: Url,
    cookies: u64,
}

/// The server in use and the window's cookies for it (their `Cookie`
/// header); `None` without a server, a window or a cookie.
fn session<R: Runtime>(app: &AppHandle<R>) -> Option<(Session, String)> {
    let server = app.state::<AppState>().server()?;
    let window = app.get_webview_window(MAIN)?;
    // On Windows this waits for WebView2 on the main thread: never call it
    // from there (it runs on the async runtime's threads here).
    let cookies = window.cookies_for_url(server.clone()).ok()?;
    if cookies.is_empty() {
        return None;
    }
    let header = bell::cookie_header(cookies.iter().map(|c| (c.name(), c.value())));
    let mut hasher = DefaultHasher::new();
    header.hash(&mut hasher);
    let session = Session {
        server,
        cookies: hasher.finish(),
    };
    Some((session, header))
}

fn notify<R: Runtime>(app: &AppHandle<R>, server: &Url, news: bell::News) {
    let watch = app.state::<Watch>();
    let id = {
        let Ok(mut next) = watch.next_id.lock() else {
            return;
        };
        *next = next.wrapping_add(1);
        *next
    };
    if let Ok(mut pages) = watch.pages.lock() {
        pages.insert(id, (server.clone(), news.path));
    }
    let shown = app
        .notification()
        .builder()
        .id(id)
        .title(news.title)
        .body(news.body)
        .show();
    if let Err(err) = shown {
        eprintln!("Framepage: can't show a notification: {err}");
    }
}

/// Shows the window, on the notification's page when the notification is of
/// the server in use (not of one used before).
fn open<R: Runtime>(app: &AppHandle<R>, server: &Url, path: &str) {
    window::show_main(app);
    if app.state::<AppState>().server().as_ref() != Some(server) {
        return;
    }
    if let (Ok(url), Some(window)) = (server.join(path), app.get_webview_window(MAIN)) {
        let _ = window.navigate(url);
    }
}
