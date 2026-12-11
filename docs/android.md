# The Android app

A native app for phones that talks to a Framepage server through the same API as the web app ([api/openapi.yaml](../api/openapi.yaml)). The code is in [`android/`](../android); how to build it, run its tests and install it is [below](#building-and-testing).

## Decisions

- **Native Kotlin with Jetpack Compose and Material 3.** One codebase for Android only; no cross-platform layer.
- **Phones only, portrait only**, Android 8.0 (API 26) and newer. Tablets and landscape come later, if at all.
- **The look of [DESIGN.md](../DESIGN.md)**: its colors in both themes (amber on navy in the dark one) and the Noto Sans font, embedded in the app ([its license](../android/app/NOTO-SANS-OFL.txt)).
- **English and Russian.** The language and the theme are kept on the phone, not on the server; by default both follow the phone. The language is Android's per-app language, so it is also shown in the system's settings of the app.
- **Nothing is kept for offline use.** Without a network a screen shows an error with "Try again"; there is no cache of the list.
- **The API client** is [Retrofit](https://square.github.io/retrofit/) with [kotlinx.serialization](https://github.com/Kotlin/kotlinx.serialization) and [OkHttp](https://square.github.io/okhttp/), with the request and answer types written by hand for the endpoints the app uses. A client generated from `api/openapi.yaml` was considered and left out: the generators handle OpenAPI 3.1 poorly (nullable fields written as `type: [string, "null"]`, `oneOf`), and the app needs only a few endpoints, each of them checked by the app's tests against a fake server. The same OkHttp client loads the posters ([Coil](https://coil-kt.github.io/coil/)), so the posters are asked with the session's key too.
- **Other libraries**: Navigation Compose (type-safe routes), DataStore (the settings and the session on the phone), AndroidX Browser (Custom Tabs), AppCompat (the per-app language before Android 13).

### Signing in

1. **The server's address.** `https://` is added when no scheme is given; `http://` is allowed with a warning that the password and the key travel unencrypted. The app asks `GET /api/health` and tells apart: no network on the phone, a server that doesn't answer, and an address that answers but is not Framepage.
2. **E-mail and password** → `POST /api/auth/sessions` with the name of the phone (`Android · <model>`, without control or invisible characters, at most 64 characters). The app sends no `Origin` header ([why](development.md#accounts-and-security)) and follows no redirect from `https` to `http`. A key that comes back after another server was chosen is dropped. Errors: wrong e-mail or password, too many attempts (`429` with `Retry-After`, shown in minutes), a blocked account, no network, a server that doesn't answer.
3. **The key** of the device session is kept on the phone encrypted with an AES key of the Android Keystore (the Keystore key never leaves it); every request carries it as `Authorization: Bearer`, and only to the server it was given by.
4. **A session that ended** (`401`, for example signed out on the website's session list): a dialog says so and asks for the password again; after that the app comes back to the same screen.
5. **Signing out** (Settings, with a confirmation) calls `POST /api/auth/logout` and forgets the key even when the server can't be reached. The server's address and the e-mail stay for the next sign-in.

### Screens

- **Bottom bar**: Home · Library · Search · Menu. The bell (top right) comes with Plex's suggestions.
- **Menu**: a drawer from the left with the library's sections — Movies and TV Series with their counts, Manga and Books marked "Soon" (they say they come later) — and Settings.
- **Library** opens the section chosen last (kept on the phone); the section is switched in the menu or with the title (`Movies ▾`).
- **Library → Movies** (My list): posters in three columns (two with a large font), the status chips with their counts, the filters by kind and by media server and the sort as on the website; pull to refresh.
- **Settings**: the account and the server, the language, the theme, the website's pages that the app doesn't have (the password, media servers, API & MCP, and the administration for an administrator) opened in a Custom Tab, signing out, the app's version and TMDB's notice.

### Tracked types (not built in the app yet)

The server keeps the user's **tracked types** (GLOSSARY.md): `trackedTypes` and `trackedTypesChosen` in the user (`GET /api/me`, the sign-in's answer), changed with `PATCH /api/me` `{trackedTypes}` (at least one type; `manga` and `book` come later and start turned off). The website asks "What do you want to track?" once, before anything else, and has them in Settings → Tracking. The app does not read them yet and must, in a part of its own:

- **Navigation:** the bottom bar and the menu's drawer show only the tracked types (Manga and Books stay "Soon"); Library never opens a type that is off (the section chosen last falls back to one that is on).
- **Search:** with one type left there is no choice of type, and `type` is never a type that is off (the server answers `422` `not_allowed`; `all` already searches only the tracked types).
- **Home:** Continue watching asks only the lists of the tracked types (`GET /api/list?type=…` of a type that is off is `422` `not_allowed`).
- **Lists:** the same for Library → Movies and TV Series.
- **A title's page:** it still opens for a type that is off, but without Mine: adding, the status, the rating, ticks and an own poster are refused (`422` `type: not_allowed`); the website shows "You don't track series. Turn them on in Settings → Tracking" in its place.
- **The question and the setting:** an account with `trackedTypesChosen` false (a new one) should be asked first, as on the website, or sent there; Settings may offer the same switches, or link to the website's Tracking section like the other pages the app doesn't have.

## Plan

The app is built in six parts, each one pull request (or a few small ones):

1. **The skeleton** — done: the project, the build and the tests in Docker and in CI, connecting to a server and signing in, the navigation, Library → Movies, Settings. Home, Search, TV Series and the movie page say that they come later.
2. **Search and the movie page**: search over the catalog and TMDB, the movie page with the status and the rating out of ten stars in halves (set by dragging, with Clear).
3. **Series**: My series (rows with the check of the next episode), a series' page, its seasons and episodes.
4. **Home**: Continue watching.
5. **The bell and Plex**: Plex's suggestions and the sync.
6. **Releases**: a signed APK built by CI and published on GitHub Releases.

## Code

```
android/Dockerfile, compose.yaml   the build environment (JDK 21, Android SDK) and its Gradle cache volume
android/gradle/libs.versions.toml  every library and plugin with its version
android/app/src/main/java/io/github/selfhostery/framepage/
  AppContainer.kt       the app's objects (storage, API client, image loader); tests give it fakes
  data/                 the server's address rules, the settings kept on the phone, the network check
  data/api/             the API client: endpoints (FramepageApi), answer types (Models), errors (ApiResult), the Bearer key (ApiClient)
  data/session/         the session on the phone and the Keystore encryption of its key
  platform/             Custom Tabs, the per-app language, the phone's name
  ui/                   the screens (Compose) with their ViewModels: connect/, signin/, shell/ (bottom bar, menu, routes), library/, settings/, theme/, common/
android/app/src/test/   the tests on the JVM: testing/ has the fake server (FakeFramepage, on MockWebServer) and the app with fakes (TestApp)
```

The root of the app is chosen by the session: no server → the address screen, no key → sign-in, otherwise the main screen; a session that ended adds the sign-in over the main screen, so it stays where it was.

## Building and testing

Everything runs in Docker; nothing is installed on the computer. From the repository root:

```sh
# the debug APK: android/app/build/outputs/apk/debug/app-debug.apk
docker compose -f android/compose.yaml run --rm android ./gradlew assembleDebug
# Android lint and all tests
docker compose -f android/compose.yaml run --rm android ./gradlew lintDebug testDebugUnitTest
# one test class
docker compose -f android/compose.yaml run --rm android ./gradlew testDebugUnitTest --tests '*SignInTest'
# when done: remove the container's network (add -v to drop the Gradle cache too)
docker compose -f android/compose.yaml down
```

The first run builds the image and downloads Gradle, the libraries and the Android jars of Robolectric into the volume; later runs take a minute. The build runs as user 1000 so that `android/build` belongs to you; if your user id is another one, export it first: `export UID GID=$(id -g)` (Bash and zsh define `UID` but don't pass it on).

**The tests** run on the JVM, without an emulator:

- **UI tests** (Compose with [Robolectric](https://robolectric.org/), `ui/*Test.kt`): the whole app against a fake server — connecting, signing in and its errors, the session that ended, the navigation and the menu, Movies with its filters, Settings, signing out.
- **Unit tests**: the ViewModels, the API client against MockWebServer (the Bearer key goes only to its server, `401` ends the session), the address rules, the session storage.

Like the rest of the repository, the tests have no passwords or keys written in them (`newPassword()`), and e-mail addresses are only `@example.com`.

**CI** runs the job **Android: build and test** (the debug APK, lint and the tests) when a pull request changes `android/`, `api/openapi.yaml` or the workflow; otherwise the job is skipped.

### Installing the debug APK on a phone

The debug build is a separate app (`io.github.selfhostery.framepage.debug`), so it can sit next to a release one.

- **With a cable**: turn on USB debugging on the phone (Developer options), then on a computer with Android's [platform tools](https://developer.android.com/tools/releases/platform-tools): `adb install -r android/app/build/outputs/apk/debug/app-debug.apk`.
- **Without a cable**: copy `app-debug.apk` to the phone (a cloud folder, a messenger, a USB stick) and open it; Android asks once to allow installing apps from that source.

To try it against the development stand (the web app's address also serves the API): the stand listens on `127.0.0.1:5173` only, so connect the phone with a cable, run `adb reverse tcp:5173 tcp:5173` and enter `http://localhost:5173` as the server. Or publish the port on an address the phone reaches in your own, untracked `compose.override.yaml`.
