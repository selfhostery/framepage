// Framepage for the desktop: the web app of the user's own Framepage server in
// a window (WebView2 on Windows). The app has one screen of its own, the
// server's address; everything else is the server's web app. It lives in the
// tray with the bell's count and tells what is new in the bell as
// notifications of the system. It offers its own updates, and installs one
// only when the user chooses to. docs/desktop.md.
//
// No console window on Windows in release builds.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod address;
mod badge;
mod bell;
mod commands;
mod i18n;
mod navigation;
mod settings;
mod tray;
mod update;
mod watch;
mod webview2;
mod window;

use std::path::PathBuf;
use std::sync::{Mutex, RwLock};

use tauri::{Manager, WindowEvent};
use tauri_plugin_window_state::StateFlags;
use url::Url;

use i18n::Lang;
use settings::Settings;
use tray::AutostartItems;
use update::Updates;
use watch::Watch;

/// What the app keeps while it runs: the settings and where they are stored.
pub struct AppState {
    file: PathBuf,
    settings: RwLock<Settings>,
}

impl AppState {
    pub fn server(&self) -> Option<Url> {
        self.settings.read().ok()?.server.clone()
    }

    /// Keeps a new server: saved to disk first, then used.
    pub fn set_server(&self, server: Url) -> std::io::Result<()> {
        self.change(|settings| settings.server = Some(server))
    }

    pub fn update_told(&self) -> Option<String> {
        self.settings.read().ok()?.update_told.clone()
    }

    pub fn set_update_told(&self, version: &str) -> std::io::Result<()> {
        self.change(|settings| settings.update_told = Some(version.to_owned()))
    }

    /// Changes the settings: saved to disk first, then used.
    fn change(&self, edit: impl FnOnce(&mut Settings)) -> std::io::Result<()> {
        let mut settings = self
            .settings
            .write()
            .map_err(|_| std::io::Error::other("settings lock"))?;
        let mut next = settings.clone();
        edit(&mut next);
        next.save(&self.file)?;
        *settings = next;
        Ok(())
    }
}

fn main() {
    let lang = Lang::system();
    let autostarted = std::env::args().any(|arg| arg == tray::AUTOSTART_ARG);
    tauri::Builder::default()
        // One app at a time: starting it again (the Start menu, a click on a
        // notification in the Action Center) shows the window that runs.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            window::show_main(app);
        }))
        // The window's size and place, but not whether it was shown: the
        // app may be quit from the tray with the window hidden.
        .plugin(
            tauri_plugin_window_state::Builder::default()
                .with_state_flags(StateFlags::all() & !StateFlags::VISIBLE)
                .build(),
        )
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(
            tauri_plugin_autostart::Builder::new()
                .arg(tray::AUTOSTART_ARG)
                .build(),
        )
        // Used from Rust only (update.rs): no page may call it.
        .plugin(tauri_plugin_updater::Builder::new().build())
        .invoke_handler(tauri::generate_handler![
            commands::screen_state,
            commands::connect,
            commands::back_to_server
        ])
        .setup(move |app| {
            let file = settings::file(app.path().app_config_dir()?);
            let settings = RwLock::new(Settings::load(&file));
            app.manage(AppState { file, settings });
            app.manage(Watch::default());
            app.manage(AutostartItems::<tauri::Wry>(Mutex::default()));
            app.manage(Updates::<tauri::Wry>::default());
            tray::create(app.handle(), lang)?;
            // The window is built once the event loop runs: on Windows,
            // building it inside setup waits for WebView2, which needs that
            // loop, and the app never shows a window.
            let handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                if let Err(err) = window::create_main(&handle, autostarted) {
                    eprintln!("Framepage: can't open the window: {err}");
                    handle.exit(1);
                    return;
                }
                watch::start(&handle, lang);
                update::start(&handle, lang);
            });
            Ok(())
        })
        // The window's close button hides it in the tray; the app keeps
        // running until Quit (the tray's menu or the window's).
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event {
                if window.label() == window::MAIN {
                    api.prevent_close();
                    let _ = window.hide();
                }
            }
        })
        .on_menu_event(|app, event| window::on_menu(app, event.id().as_ref()))
        .run(tauri::generate_context!())
        .expect("error while running Framepage");
}
