//! WebView2's switches from the environment. WebView2 documents
//! `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` and `WEBVIEW2_USER_DATA_FOLDER` as
//! overriding what an app sets, but a Tauri app (which always sets its own
//! switches and data folder) doesn't get them. Microsoft Edge WebDriver
//! (msedgedriver, under tauri-driver) starts the app with them to drive it,
//! so the app passes them on itself, keeping Tauri's own switches.
#![cfg_attr(not(windows), allow(dead_code))]

use std::path::PathBuf;

/// Tauri's (wry's) own switches for WebView2: no "mini menu", no SmartScreen.
const DEFAULT_ARGS: &str = "--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection";

/// What the environment asks of WebView2; none of it when it asks nothing.
#[derive(Debug, Default, PartialEq, Eq)]
pub struct Switches {
    /// The browser's switches: Tauri's and the environment's.
    pub args: Option<String>,
    /// The data folder (the profile: cookies, storage).
    pub data_dir: Option<PathBuf>,
}

/// Reads `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` and `WEBVIEW2_USER_DATA_FOLDER`.
pub fn from_env() -> Switches {
    switches(
        std::env::var("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")
            .ok()
            .as_deref(),
        std::env::var("WEBVIEW2_USER_DATA_FOLDER").ok().as_deref(),
    )
}

/// The switches: one `--disable-features` holding Tauri's list and the
/// environment's (Chromium reads only the last one).
pub fn switches(args: Option<&str>, data_folder: Option<&str>) -> Switches {
    let data_dir = data_folder
        .filter(|d| !d.trim().is_empty())
        .map(PathBuf::from);
    let Some(from_env) = args.map(str::trim).filter(|s| !s.is_empty()) else {
        return Switches {
            args: None,
            data_dir,
        };
    };
    let mut features: Vec<&str> = Vec::new();
    let mut others: Vec<&str> = Vec::new();
    for arg in DEFAULT_ARGS
        .split_whitespace()
        .chain(from_env.split_whitespace())
    {
        match arg.strip_prefix("--disable-features=") {
            Some(list) => {
                for f in list.split(',').filter(|f| !f.is_empty()) {
                    if !features.contains(&f) {
                        features.push(f);
                    }
                }
            }
            None => others.push(arg),
        }
    }
    let mut joined = format!("--disable-features={}", features.join(","));
    for arg in others {
        joined.push(' ');
        joined.push_str(arg);
    }
    Switches {
        args: Some(joined),
        data_dir,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn nothing_in_the_environment_keeps_tauris_default() {
        assert_eq!(switches(None, None), Switches::default());
        assert_eq!(switches(Some("  "), Some("")), Switches::default());
    }

    #[test]
    fn the_environments_switches_are_added_to_tauris() {
        let s = switches(
            Some("--disable-features=IgnoreDuplicateNavs,Prewarm --remote-debugging-port=0 --enable-automation"),
            Some("C:\\tmp\\profile"),
        );
        assert_eq!(
            s.args.as_deref(),
            Some(
                "--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection,IgnoreDuplicateNavs,Prewarm \
                 --remote-debugging-port=0 --enable-automation"
            )
        );
        assert_eq!(s.data_dir, Some(PathBuf::from("C:\\tmp\\profile")));
    }
}
