# The desktop app

Framepage for Windows: the web app of the user's own Framepage server in a window of its own. It is built with [Tauri 2](https://v2.tauri.app/) and shows the server's pages in the system's web view (WebView2 on Windows). The code is in [`desktop/`](../desktop).

## Decisions

- **The web app is the app.** Every screen is the server's web app, loaded from the user's server; the desktop app adds no screens of its own but one, the server's address. A change of the web app reaches the desktop app at once, with no new release of it. Around the window the app adds the tray icon with the bell's count, notifications of the system and the start with Windows (below).
- **One screen of its own: the server's address.** On the first start the window shows it. The address may be `https://` or plain `http://` (a home network, a tailnet); without a scheme `https://` is assumed, and plain http shows a warning that the password travels unencrypted. The app asks `GET /api/health` at the address and tells apart a server that doesn't answer, one whose https certificate this computer doesn't trust (self-signed, expired, for another name; told by SChannel's error codes, OpenSSL's on Linux) and an address that answers but isn't Framepage (a 200 with `{"status": "ok", "version": …}`). Redirects are followed, never from https down to http, and the origin that answered is kept. Only the origin is kept (`https://host:port/`): the web app lives at its server's root. The screen follows [DESIGN.md](../DESIGN.md) (its tokens, Noto Sans, both themes by the system's) and speaks English, Russian or German by the system's language.
- **Changing the server:** the window's menu **Framepage → Change server…** (Ctrl+Shift+L) opens the address screen with the current address filled in and **Cancel** (or Escape) back to it. The menu also has **Reload** (F5), **Start with Windows** and **Quit** (Ctrl+Q), its texts in the system's language.
- **Back and forward in the web app.** The window has no browser's buttons, so the web app shows back and forward arrows in its top bar, left of the search, when it runs in the app (Tauri marks the app's pages with `window.isTauri`; a browser never shows them), from the tablet width up (a phone-sized window keeps the room for the search). An arrow with nowhere to go is dimmed and does nothing, but stays focusable (`aria-disabled`), so the keyboard focus stays on it at the history's end: the Navigation API tells it in WebView2 (only the server's own pages count, not the address screen before them), React Router's index in the history's state where the web view lacks that API. Alt+← and Alt+→ work as in a browser.
- **The tray.** The app has a tray icon from its start: the app's icon with the bell's count in an amber badge (1 to 9, then "9+"; drawn by the app, [`badge.rs`](../desktop/src-tauri/src/badge.rs)) and a tooltip with the count. A click on it shows the window; its menu has **Open Framepage**, **Start with Windows** and **Quit**. The window's close button hides the window in the tray, and the app keeps running; it ends with **Quit** in the tray's menu or the window's. Starting the app again (the Start menu, say) shows the window of the one that runs ([single-instance plugin](https://v2.tauri.app/plugin/single-instance/)).
- **The bell is read by the app itself**, with the window's own session: `GET /api/me/notifications` at the server with the cookies the web view holds for the server's origin (Tauri's `cookies_for_url`, which includes the HttpOnly session cookie), never following a redirect, so the cookie goes nowhere else. It is read once a minute, as the web app's bell is, at once when a page of the server loads (a reload), and when the window's session changes: the app looks at the cookies every five seconds (that asks the server nothing), so a sign-in or a sign-out in the page shows on the tray at once. It is read whether the window is shown or not. Signed out (a 401, or no cookie), the count is 0. A read belongs to the server and the session it was made with: an answer that comes after the server changed is dropped, a new session (another sign-in) starts with a read that only counts, and a click on a notification of a server used before only shows the window. This keeps the server's pages without any IPC: the web app tells the app nothing, so no capability lists a remote URL, the `is_app_page` check and `withGlobalTauri: false` stay as they were, and the count also comes while the window is hidden (a hidden web view's timers are slowed down, so a page could not be relied on to report it).
- **Notifications of the system** (Windows' toasts, through the [notification plugin](https://v2.tauri.app/plugin/notification/)) tell what is new in the bell since the last read: each new notification of the bell with the bell's own texts (Plex is read, Plex signed you out, a server can't be reached), and one for the titles new among the newest suggestions, with their names. What waits when the app starts, signs in or changes the server is not news: the first read only counts. A click on a notification shows the window on the page the bell's item opens (the import page, the media servers settings, the sync screen); Windows reports the click only while the toast is on screen, so one clicked in the Action Center starts the app again, which shows the window. Their texts are in the system's language, as the menus'.
- **Start with Windows** is off until the user turns it on in the tray's menu or the window's (the [autostart plugin](https://v2.tauri.app/plugin/autostart/): a value in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`). The app then starts with `--autostart`, its window hidden in the tray.
- **Signing in is the web app's**, with its cookie, kept by the web view between starts. The app keeps no password and no key.
- **The window stays on the server.** A page of the user's server (the same scheme, host and port) opens in the window; any other web address, a `mailto:` link, a link with `target="_blank"` or `window.open()` opens in the system's browser (a page of the server asked for in a new window opens in this one). The app never opens a second window. Other schemes are refused.
- **The window's size and place** are remembered between starts ([window-state plugin](https://v2.tauri.app/plugin/window-state/)), but not whether it was shown, since the app may be quit with its window in the tray. On the first start the window is 1200×800 or less, so that it fits, with its frame, in the primary screen's work area (not under the taskbar), and centred there.
- **Least power to the server's pages.** No Tauri API is put on the pages (`withGlobalTauri` is off: the address screen imports `invoke` from `@tauri-apps/api` itself). Tauri's IPC is present on every page, but only the address screen, a local page, has a capability ([`capabilities/address-screen.json`](../desktop/src-tauri/capabilities/address-screen.json)) for the app's three commands (`screen_state`, `connect`, `back_to_server`); the plugins' commands (notifications, autostart) are granted to no page, the app uses them from Rust; no capability lists a remote URL, so a server's page can call nothing, and each command also checks that the window shows the local page: exactly the app's origin on this platform (`http://tauri.localhost` on Windows, `tauri://localhost` elsewhere), no other port, scheme or host. The address screen has a strict Content Security Policy (`tauri.conf.json`).
- **The address check is made by the app**, not the page: the server's API sends no CORS headers, and the app's HTTP client (reqwest with the system's TLS, SChannel on Windows) trusts the same certificates as WebView2.
- **WebView2's switches from the environment.** WebView2 documents `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` and `WEBVIEW2_USER_DATA_FOLDER` as overriding what an app sets, but a Tauri app doesn't get them; Microsoft Edge WebDriver starts the app with them to drive it. So the app passes them on itself ([`webview2.rs`](../desktop/src-tauri/src/webview2.rs)), keeping Tauri's own switches. Without them nothing changes.
- **The window is opened once the event loop runs**, not inside Tauri's `setup`: on Windows, building it there waits for WebView2, which needs that loop, and no window ever appears.
- **Without a code signature.** The installers are not signed, so Windows SmartScreen warns on the first start ("More info → Run anyway").
- **Settings** live in `settings.json` in the app's config folder (`%APPDATA%\io.github.selfhostery.framepage\` on Windows); the web view's data (the cookie) in `%LOCALAPPDATA%\io.github.selfhostery.framepage\`.
- **Identity:** the identifier `io.github.selfhostery.framepage` (as the Android app's), the name *Framepage*, the icon drawn from the logo ([`docs/assets/logo.svg`](assets/logo.svg)) with `npx tauri icon`.

### What comes next

The app is built in steps: the shell, then the tray with the bell's notifications.

- **Releases and updates:** the installers attached to the GitHub release of a tag `vX.Y.Z`, as the Android APK is, and updates through Tauri's updater (signed update files; the app's version is then the tag's).

## Code map

```
desktop/
  ui/                   the address screen: index.html, style.css (DESIGN.md's tokens), main.js, i18n.js (en, ru, de)
  scripts/build-ui.mjs  ui/ and Noto Sans (npm) into dist/, the files Tauri embeds
  src-tauri/
    src/main.rs         start: plugins, the commands, the settings, the tray, the main window (closing hides it)
    src/window.rs       the main window: its start page, the navigation rule applied, new windows, the menu
    src/tray.rs         the tray icon: the count on it, its menu, Start with Windows
    src/badge.rs        the tray icon's badge with the count, drawn on the app's icon
    src/bell.rs         the bell read with the window's cookie, and what is new in it since the last read
    src/watch.rs        the bell read every minute and after a page loads: the tray's count, the notifications, their clicks
    src/navigation.rs   the rule: the server's origin and the app's own pages stay, other web addresses open in the browser
    src/address.rs      the address typed turned into the server's origin, the check with GET /api/health
    src/commands.rs     the address screen's commands
    src/settings.rs     settings.json
    src/i18n.rs         the texts of the menus, the tray and the notifications
    src/webview2.rs     WebView2's switches from the environment (for WebDriver)
    capabilities/       what the address screen may call (nothing for the server's pages)
    icons/              the app's icons (npx tauri icon ../docs/assets/logo.svg)
    tauri.conf.json     the app's name, identifier, version, the installers (NSIS for the current user, MSI)
  e2e/                  the UI tests over WebDriver (app.test.mjs), the server's API they use (server.mjs), their Linux run (run-linux.sh)
                        with a D-Bus desktop of stand-ins (dbus-fakes.mjs), what they do on Windows outside WebDriver (windows.ps1)
  Dockerfile, compose.yaml  the Linux build and tests in Docker
```

## Building and testing

The Windows installers are built on GitHub Actions only (below). On a developer's machine the app is built for **Linux in Docker**, to check its logic: the same code with WebKitGTK in place of WebView2. Run from the repository root:

```sh
# the Rust checks and tests (the address, the navigation rule, the settings, the texts, the bell and what is new in it, the badge)
docker compose -f desktop/compose.yaml run --rm --no-deps desktop sh -c 'npm ci && npm run ui && cd src-tauri && cargo fmt --check && cargo clippy --all-targets -- -D warnings && cargo test'

# the app built, then the UI tests under Xvfb against a fresh Framepage server (the UI test stand's)
docker compose -f desktop/compose.yaml down
docker compose -f desktop/compose.yaml run --rm desktop
docker compose -f desktop/compose.yaml down
```

The second run builds the Linux app (`npx tauri build --no-bundle`), starts the server of [compose.test.yaml](../compose.test.yaml) (included by `desktop/compose.yaml`) with its fake TMDB and Plex, and runs [`e2e/app.test.mjs`](../desktop/e2e/app.test.mjs) through `tauri-driver` and WebKitWebDriver under Xvfb. Its screenshots are left in `desktop/e2e/screenshots/`. The first `down` makes sure the server is built from the current code and has an empty database (the tests create its first account).

The UI tests go through a first start: the address screen; an empty address, one where nothing answers and one that isn't Framepage refused with their texts; the server's address taken, the web app's sign-in in the window, Home; other sites kept out of the window and no second window; no Tauri API and no IPC for the server's pages; the address screen opened to change the server (with the current address; Cancel and Escape); and the next start opening the server at once, still signed in (on Windows: at once, see below); back and forward in the top bar; then the bell: a Plex account connected through the API (the fake Plex) rings it, the tray's count and a notification follow, a new start counts what waits but tells nothing, and a click on the notification of a new suggestion opens the sync screen. The menu itself is native and out of WebDriver's reach, and so are the tray and the notifications: the Linux run has a D-Bus session of its own (`dbus-run-session`) where the tests are the notification server and the tray ([`e2e/dbus-fakes.mjs`](../desktop/e2e/dbus-fakes.mjs); on Linux the app's tray icon is a StatusNotifierItem), so they read the notifications, click one, read the tray icon's tooltip, picture and menu, click it, turn Start with Windows on and off (the autostart entry in `~/.config/autostart`) and end the app with Quit. On Windows the tests close the window with `WM_CLOSE` (it hides; the app runs on), click the tray icon by its window message, start the app again (no second app; the window shows), read the app's notifications that Windows keeps (WinRT's notification history, by the app's AppUserModelID: the new ones are there, nothing after a new start) and take screenshots of the whole screen with the tray icon (taken out of the hidden icons) and of the notification center ([`e2e/windows.ps1`](../desktop/e2e/windows.ps1)). A click on a Windows notification is Windows' own and is checked by hand. The Linux run hands the system's browser a stand-in `xdg-open` that writes down what it gets, so the tests also check that the other sites really went there. A new window (`window.open()`, as a `target="_blank"` link asks) is tested on Windows only: under WebKitWebDriver new windows are the automation's own and never reach the app (a WebDriver click on a `target="_blank"` link is the automation's on both). On Windows msedgedriver gives every session a new, empty WebView2 profile, so the next start there shows that the server opens at once (its sign-in page); that the cookie survives a restart is checked on Linux, where the driver keeps the app's profile.

**Linux, as a check only:** on WebKitGTK the navigation rule also applies to frames inside a page (WebView2 asks only for the window's own navigations), so an embedded player from another site doesn't load there. The Linux build is not shipped.

### On GitHub Actions

The job **Desktop: Windows build and test** of [ci.yml](../.github/workflows/ci.yml) runs on `windows-latest` when a pull request or a push to `main` changes `desktop/` or the workflow: `cargo fmt --check`, `cargo clippy` (warnings are errors) and the Rust tests, `npx tauri build` (the NSIS and MSI installers), kept as the run's artifact **framepage-windows** for 14 days; then the NSIS installer is installed silently and the installed app is started once (it must keep running, with WebView2; a screenshot of the screen is kept), a Framepage server is built (the web app embedded) and started with a fresh database and its fake TMDB and Plex (`cmd/tmdbfake`), and the UI tests drive the installed app with `tauri-driver` and the msedgedriver of the runner's WebView2 version. Their screenshots are the artifact **desktop-windows-screenshots**, among them the whole screen with the window hidden in the tray and with the notifications of the bell.

To try an installer: open the run of a pull request in GitHub's Actions tab, download **framepage-windows** (a zip with `Framepage_<version>_x64-setup.exe` and `Framepage_<version>_x64_en-US.msi`) and run the setup; SmartScreen asks first, since it is not signed. It installs for the current user, without administrator rights, into `%LOCALAPPDATA%\Framepage`, with a Start menu entry and an uninstaller in Windows' list of apps.

### Versions

Tauri's crates and its CLI are pinned exactly (`desktop/src-tauri/Cargo.toml`, `desktop/package.json`; `Cargo.lock` and `package-lock.json` are committed), the latest stable release at least two weeks old, as the web app's packages are. `tauri`, `tauri-build`, `@tauri-apps/cli` and `@tauri-apps/api` are moved together.

The Linux tests' D-Bus library (`dbus-next`, a dev dependency) has an optional native socket module, `usocket`, which no longer works on current Node; `overrides` in `desktop/package.json` puts an empty package in its place, and `dbus-next` then uses Node's own socket.
