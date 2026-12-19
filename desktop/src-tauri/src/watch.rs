//! Keeps an eye on the bell while the app runs, the window shown or not:
//! reads it every minute (as the web app's bell does) and at once after a
//! page of the server loads (a sign-in, a reload), shows the count on the
//! tray icon, and tells what is new as notifications of the system. A click
//! on one shows the window on the page the bell's item opens.

use std::collections::HashMap;
use std::sync::Mutex;
use std::time::Duration;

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

/// What the watch shares with the rest of the app.
#[derive(Default)]
pub struct Watch {
    /// Wakes the watch for a read now.
    wake: Notify,
    /// The pages the shown notifications open, by notification id.
    pages: Mutex<HashMap<i32, String>>,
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
        open(&handle, page.as_deref());
    });
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        // What the bell held at the last read, and on which server.
        let mut last: Option<(Url, Seen)> = None;
        let mut count = 0;
        loop {
            let now = read(&app, lang).await;
            match now {
                Some((server, Read::Bell(bell))) => {
                    let seen = last
                        .as_ref()
                        .filter(|(s, _)| *s == server)
                        .map(|(_, seen)| seen);
                    for news in bell::news(seen, &bell, lang) {
                        notify(&app, news);
                    }
                    count = bell.count;
                    last = Some((server, Seen::of(&bell)));
                }
                // Signed out (or no server): nothing waits, and the next read
                // after a sign-in starts afresh.
                Some((_, Read::SignedOut)) | None => {
                    count = 0;
                    last = None;
                }
                Some((_, Read::Failed)) => {}
            }
            tray::set_count(&app, count, lang);
            let watch = app.state::<Watch>();
            tokio::select! {
                () = tokio::time::sleep(EVERY) => {}
                () = watch.wake.notified() => {}
            }
        }
    });
}

/// Reads the bell of the server in use with the window's session cookie;
/// `None` without a server or a window.
async fn read<R: Runtime>(app: &AppHandle<R>, lang: Lang) -> Option<(Url, Read)> {
    let server = app.state::<AppState>().server()?;
    let window = app.get_webview_window(MAIN)?;
    // On Windows this waits for WebView2 on the main thread: never call it
    // from there (it runs on the async runtime's threads here).
    let cookies = window.cookies_for_url(server.clone()).ok()?;
    if cookies.is_empty() {
        return Some((server, Read::SignedOut));
    }
    let header = bell::cookie_header(cookies.iter().map(|c| (c.name(), c.value())));
    let read = bell::read(&server, &header, lang).await;
    Some((server, read))
}

fn notify<R: Runtime>(app: &AppHandle<R>, news: bell::News) {
    let watch = app.state::<Watch>();
    let id = {
        let Ok(mut next) = watch.next_id.lock() else {
            return;
        };
        *next = next.wrapping_add(1);
        *next
    };
    if let Ok(mut pages) = watch.pages.lock() {
        pages.insert(id, news.path);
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

/// Shows the window, on `page` of the server when it is given.
fn open<R: Runtime>(app: &AppHandle<R>, page: Option<&str>) {
    window::show_main(app);
    let (Some(page), Some(server)) = (page, app.state::<AppState>().server()) else {
        return;
    };
    if let (Ok(url), Some(window)) = (server.join(page), app.get_webview_window(MAIN)) {
        let _ = window.navigate(url);
    }
}
