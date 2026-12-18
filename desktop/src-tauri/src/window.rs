//! The main window: the server's web app, or the address screen until there
//! is a server. Its navigation is held to the server (navigation.rs).

use tauri::menu::{Menu, MenuItem, Submenu};
use tauri::webview::NewWindowResponse;
use tauri::{AppHandle, Manager, Runtime, WebviewUrl, WebviewWindow, WebviewWindowBuilder};
use tauri_plugin_opener::OpenerExt;
use url::Url;

use crate::i18n::Lang;
use crate::navigation::{self, Decision};
use crate::AppState;

pub const MAIN: &str = "main";
pub const ADDRESS_SCREEN: &str = "index.html";

pub mod menu_id {
    pub const CHANGE_SERVER: &str = "change-server";
    pub const RELOAD: &str = "reload";
    pub const QUIT: &str = "quit";
}

/// Opens the main window on the server, or on the address screen without one.
/// Its size and place are restored by the window-state plugin.
pub fn create_main<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<WebviewWindow<R>> {
    let start = match app.state::<AppState>().server() {
        Some(server) => WebviewUrl::External(server),
        None => WebviewUrl::App(ADDRESS_SCREEN.into()),
    };
    let nav = app.clone();
    let popup = app.clone();
    let builder = WebviewWindowBuilder::new(app, MAIN, start)
        .title("Framepage")
        .inner_size(1200.0, 800.0)
        .min_inner_size(360.0, 480.0)
        .center()
        .menu(menu(app, Lang::system())?)
        .on_navigation(move |url| follow(&nav, url, false))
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

/// The window's menu: Framepage → Change server…, Reload, Quit.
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
    let quit = MenuItem::with_id(app, menu_id::QUIT, t.quit, true, Some("CmdOrCtrl+Q"))?;
    let framepage = Submenu::with_items(app, "Framepage", true, &[&change, &reload, &quit])?;
    Menu::with_items(app, &[&framepage])
}

pub fn on_menu<R: Runtime>(app: &AppHandle<R>, id: &str) {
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
        menu_id::QUIT => app.exit(0),
        _ => {}
    }
}
