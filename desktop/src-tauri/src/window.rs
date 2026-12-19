//! The main window: the server's web app, or the address screen until there
//! is a server. Its navigation is held to the server (navigation.rs).

use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::webview::{NewWindowResponse, PageLoadEvent};
use tauri::{AppHandle, Manager, Runtime, WebviewUrl, WebviewWindow, WebviewWindowBuilder};
use tauri_plugin_opener::OpenerExt;
use url::Url;

use crate::i18n::Lang;
use crate::navigation::{self, Decision};
use crate::update;
use crate::watch::Watch;
use crate::{tray, AppState};

pub const MAIN: &str = "main";
pub const ADDRESS_SCREEN: &str = "index.html";

pub mod menu_id {
    pub const CHANGE_SERVER: &str = "change-server";
    pub const RELOAD: &str = "reload";
    pub const QUIT: &str = "quit";
    pub const OPEN: &str = "open";
    pub const AUTOSTART: &str = "autostart";
    pub const UPDATE: &str = "update";
}

/// Opens the main window on the server, or on the address screen without one.
/// Its size and place are restored by the window-state plugin. `hidden`: it
/// starts in the tray (the start with Windows).
pub fn create_main<R: Runtime>(
    app: &AppHandle<R>,
    hidden: bool,
) -> tauri::Result<WebviewWindow<R>> {
    let start = match app.state::<AppState>().server() {
        Some(server) => WebviewUrl::External(server),
        None => WebviewUrl::App(ADDRESS_SCREEN.into()),
    };
    let nav = app.clone();
    let popup = app.clone();
    let builder = WebviewWindowBuilder::new(app, MAIN, start)
        .title("Framepage")
        .visible(!hidden)
        .min_inner_size(MIN_SIZE.0, MIN_SIZE.1);
    // The first start's size and place, within the screen's work area (not
    // under the taskbar); later starts restore the user's (window-state).
    let builder = match app.primary_monitor().ok().flatten() {
        Some(monitor) => {
            let scale = monitor.scale_factor();
            let area = monitor.work_area();
            let area = Rect {
                x: f64::from(area.position.x) / scale,
                y: f64::from(area.position.y) / scale,
                width: f64::from(area.size.width) / scale,
                height: f64::from(area.size.height) / scale,
            };
            let place = first_place(area);
            builder
                .inner_size(place.width, place.height)
                .position(place.x, place.y)
        }
        None => builder.inner_size(SIZE.0, SIZE.1).center(),
    };
    let builder = builder
        .menu(menu(app, Lang::system())?)
        .on_navigation(move |url| follow(&nav, url, false))
        .on_page_load(|window, payload| {
            // A page of the server loaded (a reload, a page opened from a
            // notification): the bell is read now, not in a minute.
            let app = window.app_handle();
            let on_server = app
                .state::<AppState>()
                .server()
                .is_some_and(|s| s.origin() == payload.url().origin());
            if payload.event() == PageLoadEvent::Finished && on_server {
                app.state::<Watch>().read_now();
            }
        })
        .on_new_window(move |url, _| {
            // A link with target="_blank" or window.open(): never a second
            // window of the app. The server's own pages open in this window.
            // The window goes there after this answer: WebView2 ignores a
            // navigation started while it waits for it.
            if follow(&popup, &url, true) {
                let app = popup.clone();
                tauri::async_runtime::spawn(async move {
                    if let Some(window) = app.get_webview_window(MAIN) {
                        let _ = window.navigate(url);
                    }
                });
            }
            NewWindowResponse::Deny
        });
    // WebView2's switches and data folder from the environment (webview2.rs).
    #[cfg(windows)]
    let builder = {
        let mut builder = builder;
        let switches = crate::webview2::from_env();
        if let Some(args) = switches.args {
            builder = builder.additional_browser_args(&args);
        }
        if let Some(dir) = switches.data_dir {
            builder = builder.data_directory(dir);
        }
        builder
    };
    builder.build()
}

/// The window's size on a first start (inner, logical pixels) and its least.
const SIZE: (f64, f64) = (1200.0, 800.0);
const MIN_SIZE: (f64, f64) = (360.0, 480.0);
/// Room for the frame around the page: borders, title bar and menu bar.
const FRAME: (f64, f64) = (16.0, 72.0);

/// A rectangle in logical pixels.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Rect {
    pub x: f64,
    pub y: f64,
    pub width: f64,
    pub height: f64,
}

/// The first start's window in a screen's work area: `SIZE` or less, so the
/// window with its frame fits, centred (`x`, `y` are the outer corner's).
pub fn first_place(area: Rect) -> Rect {
    let width = SIZE.0.min(area.width - FRAME.0).max(MIN_SIZE.0);
    let height = SIZE.1.min(area.height - FRAME.1).max(MIN_SIZE.1);
    Rect {
        x: area.x + ((area.width - width - FRAME.0) / 2.0).max(0.0),
        y: area.y + ((area.height - height - FRAME.1) / 2.0).max(0.0),
        width,
        height,
    }
}

/// Applies the navigation rule: true when the window may load `url`; an
/// outside address goes to the system's browser instead.
fn follow<R: Runtime>(app: &AppHandle<R>, url: &Url, new_window: bool) -> bool {
    let server = app.state::<AppState>().server();
    match navigation::decide(url, server.as_ref()) {
        Decision::Stay => !(new_window && url.as_str() == "about:blank"),
        Decision::OpenOutside => {
            let _ = app.opener().open_url(url.as_str(), None::<&str>);
            false
        }
        Decision::Refuse => false,
    }
}

/// The window's menu: Framepage → Change server…, Reload, Start with Windows,
/// Quit (and Update to X.Y.Z once an update is found, update.rs).
fn menu<R: Runtime>(app: &AppHandle<R>, lang: Lang) -> tauri::Result<Menu<R>> {
    let t = lang.texts();
    let change = MenuItem::with_id(
        app,
        menu_id::CHANGE_SERVER,
        t.change_server,
        true,
        Some("CmdOrCtrl+Shift+L"),
    )?;
    let reload = MenuItem::with_id(app, menu_id::RELOAD, t.reload, true, Some("F5"))?;
    let autostart = tray::autostart_item(app, lang)?;
    let quit = MenuItem::with_id(app, menu_id::QUIT, t.quit, true, Some("CmdOrCtrl+Q"))?;
    let separator = PredefinedMenuItem::separator(app)?;
    let framepage = Submenu::with_items(
        app,
        "Framepage",
        true,
        &[&change, &reload, &separator, &autostart, &quit],
    )?;
    update::add_place(app, update::Place::Submenu(framepage.clone()));
    Menu::with_items(app, &[&framepage])
}

/// The window's menu and the tray's.
pub fn on_menu<R: Runtime>(app: &AppHandle<R>, id: &str) {
    match id {
        menu_id::QUIT => app.exit(0),
        menu_id::OPEN => show_main(app),
        menu_id::AUTOSTART => tray::toggle_autostart(app),
        menu_id::UPDATE => update::install(app, Lang::system()),
        _ => {}
    }
    let Some(window) = app.get_webview_window(MAIN) else {
        return;
    };
    match id {
        menu_id::CHANGE_SERVER => {
            let _ = window.navigate(navigation::app_url(ADDRESS_SCREEN));
        }
        menu_id::RELOAD => {
            let _ = window.reload();
        }
        _ => {}
    }
}

/// Brings the window back: from the tray, minimized or behind others.
pub fn show_main<R: Runtime>(app: &AppHandle<R>) {
    if let Some(window) = app.get_webview_window(MAIN) {
        let _ = window.show();
        let _ = window.unminimize();
        let _ = window.set_focus();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn area(width: f64, height: f64) -> Rect {
        Rect {
            x: 0.0,
            y: 0.0,
            width,
            height,
        }
    }

    #[test]
    fn a_big_screen_gets_the_full_size_centred() {
        let place = first_place(area(1920.0, 1032.0));
        assert_eq!((place.width, place.height), SIZE);
        assert_eq!((place.x, place.y), (352.0, 80.0));
    }

    #[test]
    fn a_small_screen_gets_a_window_that_fits_above_the_taskbar() {
        // 1366×768 with a 48-pixel taskbar at the bottom.
        let work = area(1366.0, 720.0);
        let place = first_place(work);
        assert_eq!(place.width, 1200.0);
        assert!(place.y >= work.y);
        assert!(place.y + place.height + FRAME.1 <= work.y + work.height);
        assert!(place.x + place.width + FRAME.0 <= work.x + work.width);
    }

    #[test]
    fn the_work_area_may_start_anywhere() {
        // A taskbar at the top, or a second screen on the left.
        let place = first_place(Rect {
            x: -1280.0,
            y: 40.0,
            width: 1280.0,
            height: 680.0,
        });
        assert!(place.x >= -1280.0 && place.x + place.width + FRAME.0 <= 0.0);
        assert!(place.y >= 40.0 && place.y + place.height + FRAME.1 <= 720.0);
    }

    #[test]
    fn never_smaller_than_the_least_size() {
        let place = first_place(area(300.0, 400.0));
        assert_eq!((place.width, place.height), MIN_SIZE);
    }
}
