# The Android app

A native app for phones that talks to a Framepage server through the same API as the web app ([api/openapi.yaml](../api/openapi.yaml)). The code is in [`android/`](../android); how to build it, run its tests and install it is [below](#building-and-testing).

## Decisions

- **Native Kotlin with Jetpack Compose and Material 3.** One codebase for Android only; no cross-platform layer.
- **Phones only, portrait only**, Android 8.0 (API 26) and newer. Tablets and landscape come later, if at all.
- **The look of [DESIGN.md](../DESIGN.md)**: its colors in both themes (amber on navy in the dark one) and the Noto Sans font, embedded in the app ([its license](../android/app/NOTO-SANS-OFL.txt)).
- **English and Russian.** The language and the theme are kept on the phone, not on the server; by default both follow the phone. The language is Android's per-app language, so it is also shown in the system's settings of the app.
- **Nothing is kept for offline use.** Without a network a screen shows an error with "Try again"; there is no cache of the library.
- **Opening a screen asks only the Framepage server**, never TMDB or Plex, as on the website. The one wait: the first time anyone opens a movie the catalog doesn't have yet, the server imports it from TMDB, and the page says so ("Getting … from TMDB…").
- **A change is shown at once** (a status, a rating) and goes back, with a message, when the server refuses it or can't be reached. A removal offers Undo, which still works after the page was left. The screens kept underneath (Home, Search, Library) follow a change made on a title's page.
- **The API client** is [Retrofit](https://square.github.io/retrofit/) with [kotlinx.serialization](https://github.com/Kotlin/kotlinx.serialization) and [OkHttp](https://square.github.io/okhttp/), with the request and answer types written by hand for the endpoints the app uses. A client generated from `api/openapi.yaml` was considered and left out: the generators handle OpenAPI 3.1 poorly (nullable fields written as `type: [string, "null"]`, `oneOf`), and the app needs only a few endpoints, each of them checked by the app's tests against a fake server. The same OkHttp client loads the posters ([Coil](https://coil-kt.github.io/coil/)), so the posters are asked with the session's key too.
- **Other libraries**: Navigation Compose (type-safe routes), DataStore (the settings and the session on the phone), AndroidX Browser (Custom Tabs), AppCompat (the per-app language before Android 13).

### Signing in

1. **The server's address.** `https://` is added when no scheme is given; `http://` is allowed with a warning that the password and the key travel unencrypted. The app asks `GET /api/health` and tells apart: no network on the phone, a server that doesn't answer, and an address that answers but is not Framepage.
2. **E-mail and password** → `POST /api/auth/sessions` with the name of the phone (`Android · <model>`, without control or invisible characters, at most 64 characters). The app sends no `Origin` header ([why](development.md#accounts-and-security)) and follows no redirect from `https` to `http`. A key that comes back after another server was chosen is dropped. Errors: wrong e-mail or password, too many attempts (`429` with `Retry-After`, shown in minutes), a blocked account, no network, a server that doesn't answer. The answer's `account` is kept on the phone with the key, under the name `account`; earlier builds kept it as `user`, so a phone signed in with one of them asks to sign in once after the update (the server's address and the e-mail stay).
3. **The key** of the device session is kept on the phone encrypted with an AES key of the Android Keystore (the Keystore key never leaves it); every request carries it as `Authorization: Bearer`, and only to the server it was given by.
4. **A session that ended** (`401`, for example signed out on the website's session list): a dialog says so and asks for the password again; after that the app comes back to the same screen.
5. **Signing out** (Settings, with a confirmation) calls `POST /api/auth/logout` and forgets the key even when the server can't be reached. The server's address and the e-mail stay for the next sign-in.

### Screens

- **Bottom bar**: Home · Library · Search · Menu; the app opens on Home.
- **Transitions**: a page opened over another slides in from the right and goes back to the right, the one underneath moving a little (as on iOS); the back gesture follows the finger and a release half-way cancels it (predictive back, without shrinking or fading). Between the bottom bar's screens the pages only fade. One switch, `val predictiveBack` in `app/build.gradle.kts`, set to `false` gives a plain instant back (no preview, no sliding) instead.
- **The bell** (top right of Home, Library, Search and Settings) counts what waits for the user's decision (the badge sits in the button's top-right corner and grows to the left, as on the website, so "99+" never reaches past the edge of the screen) (`GET /api/me/notifications`: the titles with Plex's suggestions, only of the [library types](#library-types), and the problems of media servers that last). It is asked again when the app comes to the front, when it is opened, after an answer to suggestions and after any change of the library; no polling and no push. A tap opens **Waiting for you**, a sheet with the website's list: "Plex: 12 titles with suggestions" (the sync screen) with the five newest titles (their pages), "Your Plex is read" after the first connection (the sync screen), and the problems ("Example Home can't be reached", "Plex signed you out"), which open the website's Media servers in the browser. Without Plex and suggestions it says "Nothing is waiting for you."
- **Sync with Plex** (the sync screen, from the bell) as on the website: the open suggestions as of the moment it opened (`asOf`, every page read), in groups — Add to your library, Status, Episodes, Ratings — each row with the user's value beside the suggested one, where and when Plex saw it, and a tick (none at first; a group's tick and ⋮ Select all / Clear all); the filters by type (not with one library type), server and Plex library (only those of the library types) and a search, all asked of the server. The bottom line sums up the ticks ("Add 2, change 1, ratings 1") with **Decline** and **Sync**; ⋮ has **Decline all…** (asked first). On the first connection *Sync* declines the rows left unticked. The rows answered go at once and come back, with the reason, when the server refuses; what an answer couldn't apply is named above the list and marked. A row's arrow opens the title's page. Connecting Plex stays on the website.
- **Menu**: a drawer from the left with the library's sections — Movies and TV Series with their counts (only the [library types](#library-types); Manga and Books, which no library can hold yet, have no item) — and Settings.
- **Home**: **Continue watching**, the movies and the series with the status Watching, the user's last action with the title first (`sort=activity`), one block per type with its heading, each loaded and shown on its own (a block that fails says so with "Try again"; when both fail, the screen is the error). A movie shows Plex's progress when there is one; a series its next episode ("S2 E5 · its name"), the progress over the aired episodes and the round tick of My series with Undo and the offers of a status, or "You’re up to date." A new user (both lists empty) gets a welcome with the first steps: find and add (opens Search) and connect Plex (Settings → Media servers in the browser; left out while a Plex account is connected, `GET /api/me/media`). A user with a library but nothing Watching gets "Nothing in progress" with the way to Movies and TV Series in the Library. Pull to refresh.
- **Library** opens the section chosen last (kept on the phone), or one that is on when its type was turned off; the section is switched in the menu or with the title (`Movies ▾`).
- **Library → Movies** (My movies): posters in three columns (two with a large font), the status chips with their counts, the filters by category and by media server and the sort as on the website; pull to refresh. A poster opens the movie's page.
- **Search**: the field, **All · Movies · Series** (always there: search finds every type, whatever the library holds), then the catalog's results ("In the catalog", the user's own titles first with their status) and, when the typing pauses, TMDB's ("From TMDB", only what the catalog didn't show), as on the website. **Add** opens a sheet with the statuses of the title's type; a title only TMDB knows is imported by the server first. Without a TMDB key only the catalog is searched (an administrator with the administrator’s view on is told); when TMDB fails the catalog's results stay with a note. A series opens its page.
- **The movie page**: the hero (the backdrop, or the poster blurred, under a navy scrim; the poster, the title, year · age rating · runtime · director, the categories and genres), then **Mine**: Plex's open suggestions for the movie with **Accept** / **No thanks**, **On your server** (one row per server; it opens the movie in the Plex app when it takes the link, otherwise in the browser), the status (a button that opens the sheet of statuses, with **Remove from library** and Undo), Plex's progress, **my rating** out of ten stars in halves, the Plex rating beside it, the watch history from Plex (a tap unfolds the plays) and the date it was added; for a movie not in the library, **Add to library** with the same sheet. Moving a rated movie to Plan to watch asks first, since the rating goes. Below: the ratings (TMDB, IMDb, Rotten Tomatoes, Metacritic), the overview, the cast (people have no pages in the app) and the facts. ⋮ has **Open in browser** and **Remove from library**. No trailers and no franchises (the user's decision).
- **Library → TV Series** (My series): rows with the poster, the title, the status, my rating, the progress over the aired episodes and "Next: S2 E5 · 12 left" (or "You’re up to date."); the status chips with their counts, the filters and the sort as for movies; pull to refresh. A round tick (48 dp) at the row's end marks the next episode (the row moves on when the server answers), with Undo. A row opens the series' page.
- **The series page**: the hero (years · age rating · seasons · network), then **Mine** as for a movie (Plex's suggestions, On your server, the status, Plex's progress, my rating, the watch history, the date added; a series not in the library says that ticking an episode adds it as Watching), the progress, **Up next** with **Mark S2 E5 watched** (or when the next episode airs), then the seasons (Specials last) with their progress, the TMDB rating, the overview, the cast and the facts (state, first and last aired, created by, network, countries, language, episode length, studios). ⋮ has **Open in browser** and **Remove from library**.
- **The season**: the tabs of the seasons, **Mark season watched** (the aired episodes; **Unmark season** when they all are watched), then the episodes with a round tick each; an episode not aired yet has a dashed tick that does nothing. ⋮ of an episode has **Episode details** (a sheet with the still, the overview and its own Mark watched) and **Watched up to here** (every aired episode before it too). A tick shows at once and goes back if the server refuses it.
- **A series' status never changes silently.** After the last episode of an ended series the app offers "All episodes watched. Mark Dark as Watched?"; after unmarking an episode of a Watched series, "Not all episodes are watched now. Mark Dark as Watching?". Undo of a tick takes back the tick only. Ticking an episode of a series not in the library (or Plan to watch, Paused, Dropped) makes it Watching, as on the website.
- **The rating**: ten stars in a row 48 dp high; half a star is too small to hit, so the value follows the finger along the row and is saved when it is lifted (a tap sets it too); **Clear** removes it. For TalkBack the row is a slider from 0 (no rating) to 10 in halves.
- **The administrator's view** (administrators only, in both states): a toggle button just before the bell on the same screens, named *Admin view*, on (a shield with a tick on an amber ground) while the administration is shown, off (a struck-out shield) when not. Off, the app shows exactly what an ordinary user sees: no Administration in Settings, no word about the TMDB key in Search. It is the account's choice on the server (`preferences.adminView`, `PATCH /api/me` `{adminView}`), as on the website, so a switch on one follows on the other (the app reads the account again when it comes to the front and when Settings opens). A switch shows at once and goes back with a message when the server refuses it. Only the interface: the role and its rights stay. In the code every place that differs for administrators asks `Account.adminView`, never the role (`Account.isAdmin` is asked only for the switch itself).
- **Settings**: the account and the server, the language, the theme, **Library** (the library types, below), the website's pages that the app doesn't have (the password, media servers, API & MCP, and the administration for an administrator with the administrator's view on) opened in a Custom Tab, signing out, the app's version and TMDB's notice.

### Library types

The server keeps the user's **library types** — what the library holds: `libraryTypes` and `libraryTypesChosen` in the user (`GET /api/me`, the sign-in's answer), changed with `PATCH /api/me` `{libraryTypes}` (at least one type; `manga` and `book` come later and start turned off). The app keeps the user on the phone and asks `GET /api/me` again whenever it comes to the front, so a change made on the website shows when the user comes back.

- **The question:** an account with `libraryTypesChosen` false (a new one signing in on the phone first) is asked "What will your library hold?" before anything else, as on the website: Movies and TV Series (both on to begin with; the last one on can't be turned off), Manga and Books "Soon", then **Continue**.
- **Settings → Library** (subtitle "What your library holds"): the same boxes, each change saved at once; a change the server refuses goes back, with the reason.
- **Navigation:** the menu's drawer and the Library's section sheet show only the library types (Manga and Books are never there; they are "Soon" only in Settings → Library and the question); Library never opens a type that is off (the section chosen last falls back to one that is on), and the menu's counts ask only the lists of the library types.
- **Search:** shows every type: the switch (All · Movies · Series) is always there and `type` is whatever the user picks (the server doesn't filter by the library types).
- **Home:** Continue watching asks only the lists of the library types, and its texts name the one type when the library holds only one.
- **A title's page:** it opens for a type that is off too, but in place of Mine it has the ordinary **Add to library** button. It asks "Add series to your library?" (the text says that "Title" turns the type on); **Add** sends `PATCH /api/me` with the library types plus this one, then `POST /api/library` as Plan to watch and the page becomes Mine as usual. A title the library kept from before (`entry` is there) has no Add: Mine shows "In your library: Paused", the rating and, for a series, the progress to read only, "Series are turned off in your library." and **Turn series on** (or movies), which sends only `PATCH /api/me` (`AddWithType` in `ui/title/TitleParts.kt`); a season says the same. Before that ⋮ has no Remove and a season has no ticks (the server refuses every change of such a title: `422` `type: not_allowed`).

## Plan

The app is built in six parts, each one pull request (or a few small ones):

1. **The skeleton** — done: the project, the build and the tests in Docker and in CI, connecting to a server and signing in, the navigation, Library → Movies, Settings. Home, Search, TV Series and the movie page say that they come later.
2. **Search and the movie page** — done: search over the catalog and TMDB with adding, the movie page with the status, the rating out of ten stars in halves (set by dragging, with Clear) and Plex's data and suggestions.
3. **Series** — done: My series (rows with the check of the next episode), a series' page, its seasons and episodes. **A series' status never changes silently**: after its last episode is ticked the app *offers* Watched, as the website does, and changes nothing until the user says so.
4. **Home and the library types** — done: Continue watching (the last action first, the tick of the next episode, Plex's progress, the first steps of a new user), "What will your library hold?" and Settings → Library, and everything that a type turned off hides (not search).
5. **The bell and Plex** — done: the bell with its count and its list, the sync screen with its groups, ticks, filters, Sync, Decline and Decline all.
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
  data/LibraryChanges.kt   tells the screens kept underneath that a title of the library changed on another screen
  ui/                   the screens (Compose) with their ViewModels: connect/, signin/, shell/ (bottom bar, menu, routes, the snackbar,
                        the account asked again), home/ (Continue watching, the first steps), librarytypes/ (the question, Settings → Library, Add to library of a type that is off),
                        library/ (My movies and My series with their shared filters), search/, title/ (the parts and the ViewModel
                        shared by the movie and series pages: Mine, the status, the rating, Plex), movie/, series/ (the series
                        page, the season, the ticks of episodes and the offers of a status), settings/, theme/,
                        bell/ (the bell's count shared by the screens, its button and its sheet), adminview/ (the administrator's view: its switch and its save), sync/ (the sync screen),
                        common/ (shared parts, the app's messages with Undo, the formats of dates and numbers)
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

- **UI tests** (Compose with [Robolectric](https://robolectric.org/), `ui/*Test.kt`): the whole app against a fake server (it fakes TMDB's search and imports too) — connecting, signing in and its errors, the session that ended, the navigation and the menu, Home (the order by the last action, Plex's progress, the tick with Undo, the offer of Watched, the welcome with and without Plex, nothing in progress, the server down), the library types (the menu, the Library and Home without a type that is off, Search that still finds it, "Add to library" on a title of a type that is off with its question, the question for a new account, Settings → Library with at least one type, a save that fails), Movies with its filters, My series (the tick of the next episode with Undo, the filters), Search (the catalog then TMDB, the type switch, adding with a status, the import on the first open, TMDB down, no TMDB key, the server down), the movie page (the status, removal with Undo, the rating by a tap, by dragging, Clear and as TalkBack's slider, a change that fails, Plex's blocks, accepting and declining a suggestion, Open in browser, the errors), the series page (the status, the rating, Up next, Search to the page, the server down and Try again), the season (one episode, the whole season, up to here, the ones not aired yet), both offers of a status, the bell (its count on the main screens, after the app comes back and after an answer, its list, the problems in the browser, without Plex, a failure and Try again), the sync screen (the groups, every page, Sync, Decline, a group's tick, Select all, Decline all, the first sync, a refused answer put back, the filters and one library type, a row to its page, empty, Plex still read, an error and Try again, no network), the administrator’s view (off shows what a user sees in Settings and Search, back on, a choice made on the website, a refused switch, no switch for a user), Settings, signing out.
- **Unit tests**: the ViewModels (Home's states, the library types in Home and Settings, the account asked again), the API client against MockWebServer (the Bearer key goes only to its server, `401` ends the session, the requests of search, the movie, the changes of the library and the removal's Undo, the series list, a series, a season and the marks of episodes, the bell, the pages of the sync screen with their filters and Decline all), the sync screen's state (the ratings after the library changes, the libraries of the library types), the bell forgetting an account and asked again after a change, the address rules, the session storage.

Like the rest of the repository, the tests have no passwords or keys written in them (`newPassword()`), and e-mail addresses are only `@example.com`.

**CI** runs the job **Android: build and test** (the debug APK, lint and the tests) when a pull request changes `android/`, `api/openapi.yaml` or the workflow; otherwise the job is skipped.

### Installing the debug APK on a phone

The debug build is a separate app (`io.github.selfhostery.framepage.debug`), so it can sit next to a release one.

**Every debug build is signed with the same key**, `android/debug.keystore` in the repository (Android's standard debug alias and passwords), whether it is built locally, in Docker or by CI, so a new debug APK installs over the previous one. The key is not a secret and signs only debug builds; releases get their own key, kept out of the repository (part 6). An APK built before this key was added (the first part) has another key: uninstall it once, then later ones install over each other.

- **With a cable**: turn on USB debugging on the phone (Developer options), then on a computer with Android's [platform tools](https://developer.android.com/tools/releases/platform-tools): `adb install -r android/app/build/outputs/apk/debug/app-debug.apk`.
- **Without a cable**: copy `app-debug.apk` to the phone (a cloud folder, a messenger, a USB stick) and open it; Android asks once to allow installing apps from that source.

To try it against the development stand (the web app's address also serves the API): the stand listens on `127.0.0.1:5173` only, so connect the phone with a cable, run `adb reverse tcp:5173 tcp:5173` and enter `http://localhost:5173` as the server. Or publish the port on an address the phone reaches in your own, untracked `compose.override.yaml`.
