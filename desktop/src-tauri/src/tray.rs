//! The tray icon: the bell's count on the app's icon, a click shows the
//! window, and its menu has Open Framepage, Start with Windows and Quit (and
//! Update to X.Y.Z once an update is found, update.rs).
//! Start with Windows is the autostart plugin's entry (off until the user
//! turns it on); the window's menu has the same switch, and both show it.

use std::sync::Mutex;

use tauri::image::Image;
use tauri::menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager, Runtime};
use tauri_plugin_autostart::ManagerExt;

use crate::badge;
use crate::i18n::Lang;
use crate::update;
use crate::window::{self, menu_id};

pub const TRAY: &str = "main";

/// The app's icon as the tray shows it, before the badge.
const ICON: Image<'static> = tauri::include_image!("icons/32x32.png");

/// The menu items of Start with Windows (the tray's and the window's), kept
/// in step with the autostart entry.
pub struct AutostartItems<R: Runtime>(pub Mutex<Vec<CheckMenuItem<R>>>);

/// The argument the autostart entry starts the app with: then the window
/// starts hidden, in the tray.
pub const AUTOSTART_ARG: &str = "--autostart";

pub fn create<R: Runtime>(app: &AppHandle<R>, lang: Lang) -> tauri::Result<()> {
    let t = lang.texts();
    let open = MenuItem::with_id(app, menu_id::OPEN, t.open, true, None::<&str>)?;
    let autostart = autostart_item(app, lang)?;
    let quit = MenuItem::with_id(app, menu_id::QUIT, t.quit, true, None::<&str>)?;
    let separator = PredefinedMenuItem::separator(app)?;
    let menu = Menu::with_items(app, &[&open, &autostart, &separator, &quit])?;
    update::add_place(app, update::Place::Menu(menu.clone()));
    TrayIconBuilder::with_id(TRAY)
        .icon(ICON.clone())
        .tooltip(lang.tooltip(0))
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                window::show_main(tray.app_handle());
            }
        })
        .build(app)?;
    Ok(())
}

/// A Start with Windows item, checked as the autostart entry is.
pub fn autostart_item<R: Runtime>(
    app: &AppHandle<R>,
    lang: Lang,
) -> tauri::Result<CheckMenuItem<R>> {
    let on = app.autolaunch().is_enabled().unwrap_or(false);
    let item = CheckMenuItem::with_id(
        app,
        menu_id::AUTOSTART,
        lang.texts().autostart,
        true,
        on,
        None::<&str>,
    )?;
    if let Some(items) = app.try_state::<AutostartItems<R>>() {
        if let Ok(mut items) = items.0.lock() {
            items.push(item.clone());
        }
    }
    Ok(item)
}

/// Start with Windows chosen in a menu: the entry turned on or off, and every
/// item shows what the entry now is.
pub fn toggle_autostart<R: Runtime>(app: &AppHandle<R>) {
    let autolaunch = app.autolaunch();
    let on = autolaunch.is_enabled().unwrap_or(false);
    let result = if on {
        autolaunch.disable()
    } else {
        autolaunch.enable()
    };
    if let Err(err) = result {
        eprintln!("Framepage: can't change the start with Windows: {err}");
    }
    let now = autolaunch.is_enabled().unwrap_or(on);
    if let Ok(items) = app.state::<AutostartItems<R>>().0.lock() {
        for item in items.iter() {
            let _ = item.set_checked(now);
        }
    }
}

/// Shows the bell's count on the tray icon and in its tooltip.
pub fn set_count<R: Runtime>(app: &AppHandle<R>, count: u64, lang: Lang) {
    let Some(tray) = app.tray_by_id(TRAY) else {
        return;
    };
    let icon = match badge::label(count) {
        Some(label) => {
            let rgba = badge::draw(ICON.rgba(), ICON.width(), &label);
            Image::new_owned(rgba, ICON.width(), ICON.height())
        }
        None => ICON.clone(),
    };
    let _ = tray.set_icon(Some(icon));
    let _ = tray.set_tooltip(Some(lang.tooltip(count)));
}
