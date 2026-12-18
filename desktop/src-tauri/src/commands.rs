//! The commands of the address screen. Only the local page may call them
//! (capabilities/address-screen.json); each also checks that it is called
//! from there, so a server's page can never change the address.

use serde::Serialize;
use tauri::{Runtime, State, WebviewWindow};

use crate::address::{self, AddressError};
use crate::navigation;
use crate::AppState;

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ScreenState {
    /// The server in use, when the screen was opened to change it.
    current: Option<String>,
}

fn from_app_page<R: Runtime>(window: &WebviewWindow<R>) -> bool {
    window.url().is_ok_and(|url| navigation::is_app_page(&url))
}

#[tauri::command]
pub fn screen_state<R: Runtime>(
    window: WebviewWindow<R>,
    state: State<'_, AppState>,
) -> ScreenState {
    let current = from_app_page(&window)
        .then(|| state.server())
        .flatten()
        .map(|url| url.as_str().trim_end_matches('/').to_owned());
    ScreenState { current }
}

/// Checks the address, keeps it and opens the server in the window.
#[tauri::command]
pub async fn connect<R: Runtime>(
    window: WebviewWindow<R>,
    state: State<'_, AppState>,
    address: String,
) -> Result<(), AddressError> {
    if !from_app_page(&window) {
        return Err(AddressError::Invalid);
    }
    let server = address::normalize(&address)?;
    let server = address::check(&server).await?;
    state
        .set_server(server.clone())
        .map_err(|_| AddressError::SaveFailed)?;
    window
        .navigate(server)
        .map_err(|_| AddressError::Unreachable)
}

/// Cancel on the screen opened to change the server: back to the one in use.
#[tauri::command]
pub fn back_to_server<R: Runtime>(window: WebviewWindow<R>, state: State<'_, AppState>) {
    if let (true, Some(server)) = (from_app_page(&window), state.server()) {
        let _ = window.navigate(server);
    }
}
