fn main() {
    // The app's own commands are declared, so each gets a permission and is
    // allowed only where a capability grants it: the local address screen
    // (capabilities/address-screen.json), never the server's pages.
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(
        tauri_build::AppManifest::new().commands(&["screen_state", "connect", "back_to_server"]),
    ))
    .expect("failed to run tauri-build");
}
