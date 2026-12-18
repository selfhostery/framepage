// Framepage for the desktop: the web app of the user's own Framepage server in
// a window (WebView2 on Windows). The app has one screen of its own, the
// server's address; everything else is the server's web app. docs/desktop.md.
//
// No console window on Windows in release builds.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod address;
mod commands;
mod i18n;
mod navigation;
mod settings;
mod webview2;
mod window;

use std::path::PathBuf;
use std::sync::RwLock;

use tauri::Manager;
use url::Url;

use settings::Settings;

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
        let mut settings = self
            .settings
            .write()
            .map_err(|_| std::io::Error::other("settings lock"))?;
        let mut next = settings.clone();
        next.server = Some(server);
        next.save(&self.file)?;
        *settings = next;
        Ok(())
    }
}

fn main() {
    tauri::Builder::default()
        .plugin(tauri_plugin_window_state::Builder::default().build())
        .plugin(tauri_plugin_opener::init())
        .invoke_handler(tauri::generate_handler![
            commands::screen_state,
            commands::connect,
            commands::back_to_server
        ])
        .setup(|app| {
            let file = settings::file(app.path().app_config_dir()?);
            let settings = RwLock::new(Settings::load(&file));
            app.manage(AppState { file, settings });
            // The window is built once the event loop runs: on Windows,
            // building it inside setup waits for WebView2, which needs that
            // loop, and the app never shows a window.
            let handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                if let Err(err) = window::create_main(&handle) {
                    eprintln!("Framepage: can't open the window: {err}");
                    handle.exit(1);
                }
            });
            Ok(())
        })
        .on_menu_event(|app, event| window::on_menu(app, event.id().as_ref()))
        .run(tauri::generate_context!())
        .expect("error while running Framepage");
}
