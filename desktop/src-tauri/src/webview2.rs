//! WebView2's switches from the environment. WebView2 documents
//! `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` and `WEBVIEW2_USER_DATA_FOLDER` as
//! overriding what an app sets, but a Tauri app (which always sets its own
//! switches and data folder) doesn't get them. Microsoft Edge WebDriver
//! (msedgedriver, under tauri-driver) starts the app with them to drive it,
//! so the app passes them on itself, keeping Tauri's own switches.

/// Tauri's (wry's) own switches for WebView2: no "mini menu", no SmartScreen.
const DEFAULT_ARGS: &str = "--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection";

/// The switches to give WebView2 when the environment has some: Tauri's and
/// the environment's, with one `--disable-features` holding both lists
/// (Chromium reads only the last one). None keeps Tauri's default.
#[cfg_attr(not(windows), allow(dead_code))]
pub fn browser_args(from_env: Option<&str>) -> Option<String> {
    let from_env = from_env.map(str::trim).filter(|s| !s.is_empty())?;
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
    let mut args = format!("--disable-features={}", features.join(","));
    for arg in others {
        args.push(' ');
        args.push_str(arg);
    }
    Some(args)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn nothing_in_the_environment_keeps_tauris_default() {
        assert_eq!(browser_args(None), None);
        assert_eq!(browser_args(Some("  ")), None);
    }

    #[test]
    fn the_environments_switches_are_added_to_tauris() {
        assert_eq!(
            browser_args(Some(
                "--disable-features=IgnoreDuplicateNavs,Prewarm --remote-debugging-port=0 --enable-automation"
            ))
            .as_deref(),
            Some(
                "--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection,IgnoreDuplicateNavs,Prewarm \
                 --remote-debugging-port=0 --enable-automation"
            )
        );
        assert_eq!(
            browser_args(Some("--remote-debugging-port=9222")).as_deref(),
            Some("--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection --remote-debugging-port=9222")
        );
    }
}
