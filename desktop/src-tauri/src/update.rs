//! Updates of the app (Tauri's updater plugin): the app looks for a new
//! version when it starts and then once a day, quietly, in the `latest.json`
//! of the newest GitHub release. A new one is offered, never installed by
//! itself: the menus (the tray's and the window's) get "Update to X.Y.Z" and a
//! notification tells about it once per version; only that menu item
//! downloads it, checks its signature and installs it. docs/desktop.md.
//!
//! Without a public key in `tauri.conf.json` (`plugins.updater.pubkey`) the
//! app never looks: a build that can't check a signature offers nothing.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Mutex;
use std::time::{Duration, SystemTime};

use semver::Version;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::{AppHandle, Manager, Runtime};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_updater::{Update, UpdaterExt};

use crate::i18n::Lang;
use crate::window::menu_id;
use crate::AppState;

/// How often the app looks for a new version, after an answer.
const EVERY: Duration = Duration::from_secs(24 * 60 * 60);
/// When it looks again after no answer (offline, GitHub down).
const RETRY: Duration = Duration::from_secs(60 * 60);
/// The longest sleep between two looks at the clock: a computer that slept
/// doesn't count its sleep in a timer, the clock does.
const NAP: Duration = Duration::from_secs(10 * 60);

/// The notifications' ids: apart from the bell's, which count up from 1.
const NOTIFICATION_AVAILABLE: i32 = i32::MAX;
const NOTIFICATION_FAILED: i32 = i32::MAX - 1;

/// Whether a version offered is an update of the running one: a release
/// (no pre-release), newer than it. A version that isn't newer is never
/// offered, so a release can't be undone by a manifest.
pub fn is_update(running: &Version, offered: &Version) -> bool {
    offered.pre.is_empty() && offered > running
}

/// When the app looks next, after a look at `now` that got an answer
/// (`answered`; an update or not) or didn't.
pub fn next_look(now: SystemTime, answered: bool) -> SystemTime {
    now + if answered { EVERY } else { RETRY }
}

/// Whether it is time to look: `next` has come, or the clock was put back
/// (then `next` is further away than a whole wait).
pub fn due(now: SystemTime, next: SystemTime) -> bool {
    match next.duration_since(now) {
        Ok(left) => left.is_zero() || left > EVERY,
        Err(_) => true,
    }
}

/// How long to sleep before looking at the clock again.
pub fn nap(now: SystemTime, next: SystemTime) -> Duration {
    next.duration_since(now).unwrap_or(Duration::ZERO).min(NAP)
}

/// Whether this build looks for updates: it has the key to check them with.
pub fn enabled<R: Runtime>(app: &AppHandle<R>) -> bool {
    app.config()
        .plugins
        .0
        .get("updater")
        .and_then(|updater| updater.get("pubkey"))
        .and_then(|key| key.as_str())
        .is_some_and(|key| !key.trim().is_empty())
}

/// A menu the update's item goes into: the tray's, or the window's Framepage menu.
pub enum Place<R: Runtime> {
    Menu(Menu<R>),
    Submenu(Submenu<R>),
}

/// The update found and the menus' items that offer it.
pub struct Updates<R: Runtime> {
    found: Mutex<Option<Update>>,
    places: Mutex<Vec<Place<R>>>,
    items: Mutex<Vec<MenuItem<R>>>,
    installing: AtomicBool,
}

impl<R: Runtime> Default for Updates<R> {
    fn default() -> Self {
        Updates {
            found: Mutex::default(),
            places: Mutex::default(),
            items: Mutex::default(),
            installing: AtomicBool::new(false),
        }
    }
}

/// A menu that shows "Update to X.Y.Z" once an update is found.
pub fn add_place<R: Runtime>(app: &AppHandle<R>, place: Place<R>) {
    if let Some(updates) = app.try_state::<Updates<R>>() {
        if let Ok(mut places) = updates.places.lock() {
            places.push(place);
        }
    }
}

/// Looks for updates now and then once a day, while the app runs.
pub fn start<R: Runtime>(app: &AppHandle<R>, lang: Lang) {
    if !enabled(app) {
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        let mut next = SystemTime::now();
        loop {
            let now = SystemTime::now();
            if due(now, next) {
                let answered = match look(&app).await {
                    Ok(Some(update)) => {
                        offer(&app, update, lang);
                        true
                    }
                    Ok(None) => true,
                    Err(err) => {
                        eprintln!("Framepage: can't look for updates: {err}");
                        false
                    }
                };
                next = next_look(SystemTime::now(), answered);
            }
            tokio::time::sleep(nap(SystemTime::now(), next)).await;
        }
    });
}

async fn look<R: Runtime>(app: &AppHandle<R>) -> tauri_plugin_updater::Result<Option<Update>> {
    app.updater_builder()
        .version_comparator(|running, release| is_update(&running, &release.version))
        .build()?
        .check()
        .await
}

/// An update found: kept, the menus offer it, and a notification tells about
/// it, once per version.
fn offer<R: Runtime>(app: &AppHandle<R>, update: Update, lang: Lang) {
    let updates = app.state::<Updates<R>>();
    if updates.installing.load(Ordering::SeqCst) {
        return;
    }
    let version = update.version.clone();
    {
        let Ok(mut found) = updates.found.lock() else {
            return;
        };
        if found.as_ref().is_some_and(|f| f.version == version) {
            return;
        }
        *found = Some(update);
    }
    show_items(app, &lang.update_to(&version), true);

    let state = app.state::<AppState>();
    if state.update_told().as_deref() != Some(version.as_str()) {
        let (title, body) = lang.update_available(&version);
        notify(app, NOTIFICATION_AVAILABLE, &title, &body);
        if let Err(err) = state.set_update_told(&version) {
            eprintln!("Framepage: can't save the settings: {err}");
        }
    }
}

/// Puts the update's item into every menu, or changes the items there.
fn show_items<R: Runtime>(app: &AppHandle<R>, text: &str, enabled: bool) {
    let updates = app.state::<Updates<R>>();
    let Ok(mut items) = updates.items.lock() else {
        return;
    };
    if items.is_empty() {
        let Ok(places) = updates.places.lock() else {
            return;
        };
        for place in places.iter() {
            let made = MenuItem::with_id(app, menu_id::UPDATE, text, enabled, None::<&str>)
                .and_then(|item| {
                    let separator = PredefinedMenuItem::separator(app)?;
                    match place {
                        Place::Menu(menu) => {
                            menu.insert(&item, 0)?;
                            menu.insert(&separator, 1)?;
                        }
                        Place::Submenu(menu) => {
                            menu.insert(&item, 0)?;
                            menu.insert(&separator, 1)?;
                        }
                    }
                    Ok(item)
                });
            match made {
                Ok(item) => items.push(item),
                Err(err) => eprintln!("Framepage: can't add the update to a menu: {err}"),
            }
        }
    } else {
        for item in items.iter() {
            let _ = item.set_text(text);
            let _ = item.set_enabled(enabled);
        }
    }
}

/// "Update to X.Y.Z" chosen: the update downloaded, its signature checked,
/// and installed; the app then starts again in its new version (on Windows
/// the installer does that). A failure leaves the app as it was.
pub fn install<R: Runtime>(app: &AppHandle<R>, lang: Lang) {
    let updates = app.state::<Updates<R>>();
    let Some(update) = updates.found.lock().ok().and_then(|f| f.clone()) else {
        return;
    };
    if updates.installing.swap(true, Ordering::SeqCst) {
        return;
    }
    show_items(app, &lang.updating(&update.version), false);
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        // On Windows this ends the app once the installer has started.
        match update.download_and_install(|_, _| {}, || {}).await {
            Ok(()) => app.restart(),
            Err(err) => {
                eprintln!("Framepage: can't update to {}: {err}", update.version);
                let (title, body) = lang.update_failed();
                notify(&app, NOTIFICATION_FAILED, title, body);
                show_items(&app, &lang.update_to(&update.version), true);
                app.state::<Updates<R>>()
                    .installing
                    .store(false, Ordering::SeqCst);
            }
        }
    });
}

/// A notification of the app's own. A click on it shows the window (watch.rs:
/// it opens no page).
fn notify<R: Runtime>(app: &AppHandle<R>, id: i32, title: &str, body: &str) {
    let shown = app
        .notification()
        .builder()
        .id(id)
        .title(title)
        .body(body)
        .show();
    if let Err(err) = shown {
        eprintln!("Framepage: can't show a notification: {err}");
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn v(s: &str) -> Version {
        Version::parse(s).unwrap()
    }

    #[test]
    fn only_a_newer_release_is_an_update() {
        assert!(is_update(&v("0.1.0"), &v("0.4.0")));
        assert!(is_update(&v("0.4.0"), &v("0.4.1")));
        assert!(is_update(&v("0.9.9"), &v("1.0.0")));
        assert!(is_update(&v("1.2.3"), &v("1.10.0")), "numbers, not text");
        assert!(!is_update(&v("0.4.0"), &v("0.4.0")), "the same version");
        assert!(!is_update(&v("0.4.0"), &v("0.3.9")), "an older one");
        assert!(!is_update(&v("1.0.0"), &v("0.99.0")));
        assert!(!is_update(&v("0.4.0"), &v("0.5.0-beta.1")), "a pre-release");
        assert!(is_update(&v("0.4.0-dev"), &v("0.4.0")));
    }

    #[test]
    fn looks_again_in_a_day_or_after_an_hour_without_an_answer() {
        let now = SystemTime::UNIX_EPOCH + Duration::from_secs(1_800_000_000);
        assert_eq!(next_look(now, true), now + EVERY);
        assert_eq!(next_look(now, false), now + RETRY);
    }

    #[test]
    fn due_when_the_time_has_come() {
        let now = SystemTime::UNIX_EPOCH + Duration::from_secs(1_800_000_000);
        let next = next_look(now, true);
        assert!(!due(now, next));
        assert!(!due(now + EVERY - Duration::from_secs(1), next));
        assert!(due(now + EVERY, next));
        assert!(due(now + EVERY * 3, next), "a computer that slept for days");
        // The first look, at the start.
        assert!(due(now, now));
        // The clock put back by a week: the wait is longer than a day, look now.
        assert!(due(now - Duration::from_secs(7 * 24 * 60 * 60), next));
    }

    #[test]
    fn naps_are_short_so_a_sleep_of_the_computer_is_noticed() {
        let now = SystemTime::UNIX_EPOCH + Duration::from_secs(1_800_000_000);
        assert_eq!(nap(now, next_look(now, true)), NAP);
        assert_eq!(
            nap(now, now + Duration::from_secs(30)),
            Duration::from_secs(30)
        );
        assert_eq!(nap(now + EVERY * 2, now + EVERY), Duration::ZERO);
    }

    /// The release's check of its update files (desktop-release.yml), run
    /// with `--ignored`: every file `latest.json` (LATEST_JSON) lists is in
    /// UPDATE_FILES, its signature there is made with the key whose public
    /// half is UPDATE_PUBKEY (as `tauri.conf.json` holds it), and the
    /// signature names the manifest's version, as the app requires
    /// (`requireSignedVersion`). The updater's own verifier checks it.
    #[test]
    #[ignore = "the release's check, needs its files"]
    fn release_signatures() {
        use base64::Engine;
        use minisign_verify::{PublicKey, Signature};

        let env = |name: &str| std::env::var(name).unwrap_or_else(|_| panic!("{name} is not set"));
        let b64 = |s: &str| {
            let bytes = base64::engine::general_purpose::STANDARD
                .decode(s.trim())
                .expect("base64");
            String::from_utf8(bytes).expect("utf-8")
        };
        let key = PublicKey::decode(&b64(&env("UPDATE_PUBKEY"))).expect("the public key");
        let manifest: serde_json::Value =
            serde_json::from_slice(&std::fs::read(env("LATEST_JSON")).unwrap()).unwrap();
        let version = manifest["version"].as_str().expect("version");
        Version::parse(version).expect("a semver version");
        let dir = std::path::PathBuf::from(env("UPDATE_FILES"));
        let platforms = manifest["platforms"].as_object().expect("platforms");
        assert!(!platforms.is_empty());
        for (platform, entry) in platforms {
            let url = url::Url::parse(entry["url"].as_str().unwrap()).unwrap();
            let name = url.path_segments().unwrap().next_back().unwrap();
            let data = std::fs::read(dir.join(name)).unwrap_or_else(|e| panic!("{name}: {e}"));
            let signature = Signature::decode(&b64(entry["signature"].as_str().unwrap()))
                .expect("the signature");
            key.verify(&data, &signature, true)
                .unwrap_or_else(|e| panic!("{platform}: {name} is not signed by the key: {e}"));
            let signed = signature
                .trusted_comment()
                .split('\t')
                .find_map(|field| field.strip_prefix("version:"));
            assert_eq!(signed, Some(version), "{platform}: the signed version");
            println!("{platform}: {name} signed for {version}");
        }
    }
}
