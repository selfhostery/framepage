# Development

How to build and run Framepage from source. For now the project is the server with its database and accounts (first-run setup, sign-in), searching for movies and putting them on your list, the web app around that, and tests.

**The recommended way to work on Framepage is with Docker**: nothing else to install, the same environment on every computer, the server restarts and the web app refreshes by themselves when you change the code. Running it with Go installed on your computer still works and is described below, but Docker is the default for development.

## With Docker (recommended)

You need [Docker](https://docs.docker.com/get-started/get-docker/) with Compose (Docker Desktop on Windows and macOS).

```sh
docker compose up        # first start builds the image and installs packages
```

Then open **http://127.0.0.1:5173** — the web app. Two services run:

| Service | Address | What it is |
|---|---|---|
| `web` | `127.0.0.1:5173` | the web app from the Vite dev server; it passes `/api` requests to `server` |
| `server` | `127.0.0.1:4080` | the Go API (and the last built web app, see [The web app](#the-web-app)) |

- The web app **updates in the browser as you save** (hot reload): changes to `web/src` appear without reloading the page.
- The server **rebuilds and restarts by itself** when you change the application code: Go files and SQL migrations in `cmd/` and `internal/`, or `go.mod`/`go.sum` ([air](https://github.com/air-verse/air) watches them). Test files (`*_test.go`) don't trigger a restart; run the tests instead.
- Logs, including a line for every request, appear in the same terminal.
- Stop with Ctrl+C, or `docker compose down` from another terminal.
- The development database lives in the Docker volume `data` (mounted at `/data`), not in your working copy, and survives restarts. To start from an empty database: `docker compose down -v` (deletes the volumes).
- Run commands inside the same environment:

```sh
docker compose run --rm server go test ./...
docker compose run --rm server go vet ./...
docker compose run --rm web npm run lint
docker compose run --rm web npm run typecheck
```

The web packages (`web/node_modules`) live in a Docker volume, not in your working copy: they are built for Linux, and a volume is much faster than a folder shared from Windows or macOS. On start the `web` service runs `npm ci`, which installs exactly what `package-lock.json` lists and refuses to start if it doesn't match `package.json`. To add or upgrade a package:

```sh
docker compose stop web
docker compose run --rm web npm install <package>@<version>   # updates package.json and package-lock.json
docker compose up -d web
```

Commit both `package.json` and `package-lock.json`.

What's where: `compose.yaml` (both services, ports, mounted source, data volume, Go caches and the web packages), `Dockerfile.dev` (Go toolchain plus air), `.air.toml` (what to rebuild and how). The image doesn't contain the code: your working copy is mounted into it.

This setup is for development only. An image for running Framepage on a server comes later.

## With Go on your computer (alternative)

If you prefer not to use Docker, you need **Go 1.27+** and, for the web app, **Node.js 26+**. There is no automatic restart here: stop and start the server yourself after changes.

```sh
go run ./cmd/framepage
```

The server starts on `http://127.0.0.1:4080`. Check that it answers:

```sh
curl http://127.0.0.1:4080/api/health
# {"status":"ok","version":"dev"}
```

Stop it with Ctrl+C. The database is created in `data/` next to where you started the server.

To build a binary:

```sh
go build -o bin/ ./cmd/framepage
./bin/framepage
```

The web app runs separately with hot reload; it passes `/api` to the server on `127.0.0.1:4080`:

```sh
cd web
npm install
npm run dev      # http://127.0.0.1:5173
```

## The web app

`web/` is a React app in TypeScript, built with [Vite](https://vite.dev/), styled with [Tailwind CSS](https://tailwindcss.com/) and the Framepage palette ("Deep navy + golden", the logo's colours `#071A33` and `#FFB91F`; tokens in `web/src/index.css`). The logo's source files are in `docs/assets/`: `logo.svg` (the mark on its tile), `logo-glyph.svg` (one colour, no tile, for any background) and `logo-small.svg` (simplified for 16–32 px); the app draws them in `web/src/components/Logo.tsx`, and `web/public/` has the favicons and the iOS icon made from them. Server data is loaded with [TanStack Query](https://tanstack.com/query). The Noto Sans font is bundled, not loaded from Google (other scripts fall back to the device's fonts, stack in `index.css`). The look follows [DESIGN.md](../DESIGN.md): components are [shadcn/ui](https://ui.shadcn.com) (Radix underneath) in `web/src/components/ui`, restyled with our tokens (`web/components.json` is its config; add one with `docker compose run --rm web npx shadcn@<version> add <name>`, then check it uses our token names), icons come from [Lucide](https://lucide.dev) (`lucide-react`, stroke 1.75). `@/` is an alias for `web/src` (`import { cn } from '@/lib/utils'`; `cn()` joins class names and resolves Tailwind conflicts). Tokens live in `index.css`: `bg`, `surface`, `raised`, `overlay`, `line`, `text`, `muted`, `primary`/`primary-fg`, `accent-text`, `danger`, `status-*`, `amber`, light and dark; shadcn's names (`background`, `card`, `popover`, `secondary`, `accent`, `destructive`, `border`, `ring`, `*-foreground`) are mapped onto them, except that `muted` keeps meaning the secondary *text* colour (write `bg-raised` where shadcn says `bg-muted`). The fluid type scale of DESIGN.md is `text-fluid-xs|sm|base|lg|xl|2xl|num`; the default `text-sm`, `text-lg`… keep their fixed sizes.

- **In development** the Vite dev server serves the app with hot reload and passes `/api` to the Go server.
- **For release** `npm run build` writes the app to `web/dist`, and the Go binary **embeds** it: one program serves both the web app and the API. Any address that isn't `/api` or a real file gets `index.html`, so the app's own page addresses work; content-hashed files in `assets/` are cached by browsers for a year.

Until the web app is built, `web/dist` holds only a placeholder and the server answers `/` with a JSON error `web_not_built`. The app is embedded when the Go binary is built, so after `npm run build` rebuild and restart the server: in Docker `docker compose restart server` (air rebuilds on start); without Docker, run `go run` / `go build` again.

| Command (in `web/`) | What it does |
|---|---|
| `npm run dev` | dev server with hot reload |
| `npm run build` | type-checks and builds `web/dist` |
| `npm run lint` | ESLint |
| `npm run typecheck` | TypeScript |

Package versions are pinned exactly in `web/package.json`; `package-lock.json` is committed.

### Screens and routing

Pages are routed with [React Router](https://reactrouter.com/) (`BrowserRouter` in `main.tsx`). `App.tsx` decides what a visitor sees, using `GET /api/setup` and `GET /api/me`:

| Situation | What is shown |
|---|---|
| the server has no administrator yet | the first-run screen (`pages/SetupPage.tsx`) at **any** address; creating the administrator signs them in |
| signed out | `/login` (`pages/LoginPage.tsx`; it links to sign-up only while registration is open); `/register` (`pages/RegisterPage.tsx`; while registration is closed it says so); any other address redirects to `/login` and remembers itself as `?next=` (only addresses inside the app are followed: `lib/redirect.ts`) |
| signed in | the app inside `components/AppShell.tsx`, the shell of [DESIGN.md](../DESIGN.md#navigation-approved-on-2026-12-01) (`components/AppNav.tsx`, `components/MobileNav.tsx`): on a viewport of 1024 px and wider a sticky **sidebar** (the brand; **Library**: **Movies** = my list, active also on movie, person and franchise pages, and TV Series, Anime, Manga, Books as disabled "Soon" items; for administrators **Administration**: **Catalog** with **Movies** and **People** (with their totals) and **Server settings**; at the bottom the account, whose menu holds **Settings** and **Sign out**), from 600 to 1023 px an **icon rail**, under 600 px a **bottom bar** (Movies, Search, Menu) whose Menu opens a drawer (a left sheet on radix-ui's Dialog) with the whole menu and the account actions; the slim bar over the page holds the search field; `/franchises/:id` is a franchise's page (`pages/FranchisePage.tsx`); `/` is the start page, **My list** (`pages/HomePage.tsx`: the movies the user added, with the status and the rating, a status filter with counts and a sort choice; both live in the URL as `?status=…&sort=…`, see [Movies, the catalog and posters](#movies-the-catalog-and-posters)); `/movies/:id` is the movie page (`pages/MoviePage.tsx`; `id` is the movie's public id, see [Movies, the catalog and posters](#movies-the-catalog-and-posters)); `/movies/:id/credits` is the movie's full cast and crew (`pages/CreditsPage.tsx`; `GET /api/movies/{id}/credits`; side by side, or two tabs on a narrow screen; the movie page shows them in one section with the tabs Main, Cast and Crew over a row of cards, `components/MovieCredits.tsx`; common job and department names are translated in `lib/jobs.ts`, see [People](people.md)); `/people/:id` is a person (`pages/PersonPage.tsx`; `GET /api/people/{id}`: photo, facts, biography and the filmography by job with the user's statuses; the cast and makers cards and the full list's rows link to it, see [People](people.md)); the top bar holds the search field (`components/SearchBox.tsx`, see [Movies, the catalog and posters](#movies-the-catalog-and-posters)); `/settings` (`pages/SettingsPage.tsx`) holds the user's name, language and theme and the **Access tokens** (`components/TokensSection.tsx`, `api/tokens.ts`: list, create, revoke personal access tokens for AI assistants; a new token is shown once and lives only in the component's state, see [MCP](mcp.md)); `/server` (`pages/ServerSettingsPage.tsx`: the registration switch, sign-in protection, the TMDB key) and `/catalog` (`pages/CatalogPage.tsx`: the whole shared catalog and how it fills up) exist for administrators only; an unknown address, `/server` or `/catalog` for a regular user and `/login` or `/register` lead back to `/` |
| the server doesn't answer | an error screen with **Try again** (`pages/Splash.tsx`) |

Layout: `web/src/pages` — one file per screen; `web/src/components` — shared parts, `components/ui` — shadcn/ui-style basic pieces (`Button` with variants primary, secondary, ghost, danger; `TextField`, `FormError`); `web/src/lib/validation.ts` repeats the server's e-mail and password rules for instant feedback (the server stays the authority), and `lib/errors.ts` turns server error codes into texts. Component files export only components, so the contexts behind `useToast` and `useMoviePreview` live in `lib/`. Field problems of a `422 validation_failed` are shown next to the fields.

### Languages and themes

- **Languages:** English and Russian, with [i18next](https://www.i18next.com/) and react-i18next. Texts live in `web/src/i18n/en.ts` (the source of keys) and `ru.ts`; TypeScript reports a key missing from `ru.ts` and a mistyped key in `t('…')`. Keys are flat strings like `list.title`. Signed in, the language saved in the account is used; until the user has chosen one (`locale` is `null`) it is the browser's language, else English. On the sign-in pages (nobody signed in) it is the last language used in this browser, else the browser's; `<html lang>` follows it.
- **Themes:** system, light or dark (`web/src/lib/theme.ts`). The choice sets `data-theme` on `<html>`; without it the colors follow the system. A small synchronous script in `web/index.html` applies the saved choice before anything is drawn, so the page doesn't flash the other theme (it uses the same storage key as `theme.ts`).
- **Both are chosen in the settings** (`/settings`) and stored **in the account** (`users.locale`, `users.theme`; changed with `PATCH /api/me`), so they follow the user to every device. The choice shows at once and is rolled back if the server refuses it. While someone is signed in, `components/PreferencesSync.tsx` applies the account's choice (the theme always; the language once one is chosen). `localStorage` still keeps the last language and theme of this browser, so the next page load starts with the right colors before the app has loaded, and the sign-in pages look as the app did last time.

## Movies, the catalog and posters

What a signed-in user can do with movies, and how it works (the endpoints are in [`api/openapi.yaml`](../api/openapi.yaml), the tables in [Database](database.md)):

- **People don't need to know about TMDB.** Only the administrator deals with it (the key, in server settings). Everyone else sees one catalog of movies: search shows one list, and every movie opens from the catalog. Trouble with TMDB or its key reads neutrally and asks to tell the administrator (`movieErrorMessage` in `lib/errors.ts`). The movie page and the preview still show the TMDB rating and link to the movie on TMDB.
- **Search** is the field in the top bar (press `/` to jump to it). Results open right under it as **one list**: the catalog's matches come at once from the server's own database (`GET /api/search`; the user's own movies first, with their `entry`), and TMDB is asked a moment after the typing pauses (`GET /api/search/tmdb`) — it is only ever called for an explicit search. Its movies that the catalog didn't already show are added **below**, so rows on screen never move. Rows don't say where a movie comes from. The arrow keys pick a row, Enter opens its preview, Escape closes the results. Without a TMDB key only the catalog is searched; the administrator is told why and gets a link to the server settings, a regular user sees just the catalog's results.
- **The catalog is shared, lists are private.** A movie is saved to the catalog (`titles`, with its texts in Russian and English in `title_texts`) the first time anyone **opens** it (its preview or its page) or adds it; everyone then finds it by any of its titles, and **nobody can tell who added what**. Each user's own list (`list_entries`) holds their status for it, and only they see it. The search index is an SQLite FTS5 table: every word of the query matches the start of a word in a title, ignoring case and accents, and `ё` counts as `е` (so `унесенные` finds «Унесённые призраками»).
- **The preview** (a dialog, from a search row; a card in My list opens the movie page instead) shows the details, **always from the catalog**: the first time anyone opens a movie the catalog doesn't have yet, the server imports it from TMDB in both languages (`GET /api/movies/{id}`, the same call as the movie page), and later opens never call TMDB. This first open is the only time a page waits on TMDB. People opening the same new movie at once share one import. Opening a movie doesn't put it in the user's list. **Add to my list** adds it with *Plan to watch*; the **▾** part opens a menu with *Watched* and *Dropped* (Escape closes the menu first, then the dialog). Adding saves the movie to the catalog first if it is new (fetching it from TMDB in both languages), so adding something that is already in the catalog works **without a TMDB key**.
- **Languages.** TMDB localizes more than titles: people's names and the poster it picks depend on the language too, so the catalog keeps title, overview, genres, poster and backdrop **per language** (people's names and characters per language too, see the next point) and every answer takes `lang=ru|en` (missing or anything else: the account's language, then English).
- **Posters come from our server, with one exception.** The page loads every image from `GET /api/images/{size}/{file}`. The first request downloads the file from TMDB (`FRAMEPAGE_TMDB_IMAGE_URL`) into the **`images/` folder of the data folder** (`images/<size>/<file>`), every later one is served from there and cached by the browser for a year; only sizes we use and plain image file names are accepted, and only signed-in users, so the server is not an open proxy. Back up `images/` with the rest of the data if you don't want to download the posters again; if it is lost, the posters simply come back one by one. **The one exception** is the poster picker and the full-size viewer inside it (see the next point): they load the posters offered for choosing straight from TMDB's image server (`imageBaseUrl`, no key needed, `referrerpolicy="no-referrer"`), so looking through them saves nothing; only the poster the user picks is then served, and so cached, through `/api/images`.
- **The movie page** (`/movies/:id`, `web/src/pages/MoviePage.tsx`) is what My list cards, the administrator's catalog and the preview's **Open the movie page →** link open. `id` is the movie's **public id** (`internal/publicid`, e.g. `/movies/n8q90q3jgz`), **the one id of a movie** everywhere: in addresses, in every API answer and request (search rows, list items, `POST /api/list`, `/api/list/{id}`), and in the web app. No answer carries the database's id or TMDB's number as a key; the one exception is `tmdbId` in the movie's details (`GET /api/movies/{id}`), only for the link to the movie on TMDB. The id is a reversible encoding of the source, the type and the source's own id (TMDB's, for now), so a movie has the same address on every server, the server gives an id to any TMDB movie (also one the catalog doesn't have yet: a search result already has it) and turns an id back into the TMDB id. Opening `GET /api/movies/{id}` for a movie the catalog lacks imports it from TMDB (the preview and the movie page are one request, one query in the web app, `useMovie`); a malformed id, or one TMDB doesn't know, is 404 `movie_not_found`. Top: the backdrop, poster, title, year, runtime, directors, genres, the TMDB rating and the overview; below, **Mine** and **About**. **Mine** is the user's own band: the **status** as a colored dropdown (mouse, or ↑ ↓ Enter Escape), the **rating** as a big number with ten half stars (the left half of a star gives `.5`; clicking the same value again, **Clear** or Delete removes it; the stars are one slider for the keyboard: ← → Home End); a movie on *Plan to watch* has no rating — instead of the stars the band says it can be rated after watching, and moving a rated movie back to *Plan to watch* first asks in a small dialog (`components/ConfirmDialog.tsx`) whether to remove the rating; without a rating nothing is asked (the server enforces the rule: `not_allowed`), the date it was added, and **Remove from my list**, which offers **Undo** until it is used or dismissed (`POST /api/list/{id}/restore`, answered 201: it puts the entry back exactly as it was, including the date; it never overwrites: if the movie is in the list again, the server answers `already_in_list` and nothing changes). A movie that is not in the list shows **Add to my list ▾** instead. Changes to one entry are shown at once and sent to the server one after another (so quick key presses cannot arrive out of order); if the server refuses one, the page goes back and says so. Ratings are 0.5 to 10 in steps of 0.5 in the API and the web app, and whole half points (1 to 20) in the database.
- **My list: filters and sorting.** `GET /api/list?status=all|planning|completed|…&sort=added|title|year|rating` filters and orders on the server; the answer also has `counts` (per status and `all`) over the whole list, so the filter buttons show their numbers whatever is selected. Title order uses the language's collation (`golang.org/x/text/collate`); year and rating put movies without one last; ties go to the most recently added. The home page keeps the choice in the address (`/?status=completed&sort=title`; the defaults, `all` and `added`, are left out), so Back, Forward and reload keep it. Unknown values are a 422 from the API and fall back to the defaults in the address.
- **Cast and crew.** A movie's credits come in the same TMDB answer as the movie (`append_to_response=credits`, once per language), so importing keeps **all** of them: people in the shared `people` table (one row per person, found by TMDB id, with a public id of their own, kind 2 in `internal/publicid`), the names in `person_texts`, one `credits` row per movie, person and job, the characters in `credit_texts`. The movie's credits are replaced as a whole in the same transaction as the movie (`Store.ImportTitle`). `GET /api/movies/{id}` carries the first 12 actors (`cast`), the key crew (`makers`: one entry per person with all their key jobs, ordered by the table `keyJobs` in `internal/catalog/credits.go`) and the counts; `GET /api/movies/{id}/credits` the full lists (cast in billing order, crew by department in a fixed order), and never imports. Job names stay TMDB's English ones in the API; photos (`profilePath`) are served by `/api/images` in sizes `w185` and `h632`. The directors of the search index and of MCP's `get_movie` are the credits with the job `Director`. Design and plan: [People](people.md).
- **A person's page.** `GET /api/people/{id}?lang=…` (`internal/server/people.go`, `catalog.Service.Person`). The id is a person's public id (kind 2): a malformed id, or one of a movie, is 404 `person_not_found`. A person whose `people.details_at` is set is read from the database and never from TMDB. Otherwise (unknown so far, or known only from a movie's credits) the first open **imports** them, like a movie's first open: `/person/{id}?append_to_response=movie_credits` once per language, one import per person at a time (`singleflight`, detached from the request so a caller who goes away doesn't fail the others), saved in one transaction by `Store.SavePerson` (`people` details and `details_at`, `person_texts` name and biography, `person_filmography` the credits as a snapshot per language); TMDB trouble is answered as for a movie (`writeTMDBError`), TMDB not knowing the person is 404. The filmography is grouped when read (`groupFilmography`): acting first, then the key jobs in the makers' order (Screenplay and Writer are one group), then the other jobs by department and name; newest first, undated last, a movie with several jobs of one group once with all of them. Which movies are on the user's list comes from one query for all of them (`LookupTMDB`); movies the catalog lacks have their public id made from the TMDB id, so opening one imports it. Biography and titles fall back to English. The web app asks again on every open (`staleTime: 0`), because statuses change on the movie page.
- **Backfill of credits.** Movies imported before credits were kept have none. At start, and then every hour, a background task (`Service.BackfillCredits`, run from `cmd/framepage`) imports them again one at a time, 2 seconds apart, through the same import as a new movie (one request per language), until no movie is missing. It does nothing without a TMDB key, stops cleanly on shutdown, stops for the rest of the run when TMDB refuses (bad key, rate limit, down; the next start tries again), skips a movie TMDB no longer has, and logs only what it filled or what failed. It never makes a page wait.
- **Franchises.** TMDB groups some movies in a "collection"; Framepage calls it a **franchise** everywhere (API, code, screens). It has a public id of its own (kind 3 in `internal/publicid`; `/franchises/{id}`) and is stored in `franchises` and `franchise_texts` (name, overview and the movies as a snapshot per language, see [Database](database.md)); a movie points at it with `titles.franchise_id`. **The import of a movie brings its franchise:** when the movie's TMDB answer has `belongs_to_collection`, `/collection/{id}` is asked once per language (`Service.syncFranchise`, `internal/catalog/franchises.go`), saved by `Store.SaveFranchise` and the movie is marked as looked up (`franchise_checked_at`); a movie with no collection is marked too. If the collection request fails, the import of the movie still succeeds and the movie stays unmarked, so the background job asks again. **Reading a franchise never calls TMDB** (only the first open of a movie the catalog doesn't have waits for its import, the franchise included): `GET /api/movies/{id}` has the movie's `franchise` and `GET /api/franchises/{id}` (`internal/server/franchises.go`) the whole franchise, both read from the catalog; an unknown franchise is never imported there (the fields and answers are in [`api/openapi.yaml`](../api/openapi.yaml)). Movies of a franchise the catalog doesn't have are listed all the same: their public id is made from the TMDB id, so opening one imports it, like on a person's page. **Backfill of franchises:** movies imported before this existed have `franchise_checked_at` empty. After the credits backfill, at start and then every hour, `Service.BackfillFranchises` takes them one at a time, 2 seconds apart (the same loop as the credits job), reads the movie's `belongs_to_collection` (one request, English) and saves the franchise as above; it does nothing without a TMDB key, stops for the rest of the run when TMDB refuses (bad key, rate limit, down), skips a movie TMDB no longer has and logs only what it did or what failed. A movie whose franchise was saved, or that failed on its own (TMDB no longer has it, or answered about another movie), is not tried again until the server restarts; one stopped by a rate limit or an outage is tried again the next hour. On the movie page `components/FranchiseStrip.tsx`, after Cast & crew, shows the franchise: the label, the name and "see all →" (links to the franchise), "5 movies · 2 on your list", and a row of its movies, each with poster, title, year and the user's status chip when it is on their list (at most 7, a window around the current movie); every other movie links to its own page, the current one is marked "this movie" and is not a link; it stacks on narrow screens and is not shown when the movie has no franchise. `/franchises/:id` (`pages/FranchisePage.tsx`): a hero with the backdrop, the name, the count, the years and "on your list 2, watched 1", the overview, and all the movies in release order with the user's status chip or "Not on your list"; each row opens the movie's page. MCP doesn't know franchises yet.
- **Ratings.** The movie page's hero shows a row of tiles (`components/RatingTiles.tsx`): TMDB's own vote and, from [MDBList](https://mdblist.com), IMDb, Rotten Tomatoes (critics and audience in one tile) and Metacritic (critics and users in one tile). Each tile opens its source in a new tab; a source with no value has no tile. Rotten Tomatoes and Metacritic show both values side by side, each with how many gave it ("96% · 309 critics", "90% · 10K viewers"). MDBList gives their pages as paths (`/m/barbarian_2022`, `/barbarian`); the server puts them on `https://www.rottentomatoes.com` and `https://www.metacritic.com/movie`, and drops any full address that isn't an https page of that site (`sourceURL` in `internal/catalog/ratings.go`). **Without an MDBList key no IMDb, Rotten Tomatoes or Metacritic rating is shown**, in the web app, the API or MCP, even ones fetched before: they would never be refreshed. They show again as soon as a key is saved. The administrator adds a free MDBList key in Server settings (the key section works like the TMDB one: checked first, kept encrypted, never shown; `GET/PUT/DELETE /api/admin/mdblist`, stored as the setting `mdblist_key`). **A page never waits on MDBList and never calls it:** `GET /api/movies/{id}` reads `imdbId` and `ratings` from the database (`title_ratings`, see [Database](database.md)), and MDBList is called only when the key is checked and from a background job. The job (`Service.RatingsLoop` and `RefreshRatings` in `internal/catalog/ratings.go`, started in `cmd/framepage`) runs at start, every 10 minutes and whenever it is nudged (`Service.RatingsNudge`: after a movie is imported and after the administrator saves a key). It takes up to 200 movies that have no ratings yet, or whose ratings are over a week old, asks MDBList once for them (`POST /tmdb/movie/` with their TMDB ids), saves each movie's answer in one transaction, and repeats until none is left. A movie MDBList doesn't know is marked as fetched with no ratings, so it is asked again only when stale. The free tier allows 1,000 requests a day (resetting at midnight UTC), enough for 200,000 movies a day; a rate limit (429) or any other trouble ends the run quietly (one log line, never the key or the address) and the next run tries again. Without a key the job does nothing. The IMDb id comes from TMDB at import; MDBList's fills it when TMDB had none. MDBList's answer shape is not documented in detail, so `internal/mdblist` reads it leniently: ids from `ids.tmdb` / `ids.imdb` (or `tmdbid`, `imdbid` at the top), and for each rating its `source`, `value`, `votes` and `url`; only the sources `imdb`, `tomatoes`, `popcorn`, `metacritic` and `metacriticuser` are kept, and a rating without a value is dropped. Tests use `internal/mdblist/mdblistfake`: Interstellar has every source, Inception only IMDb (and no IMDb id on TMDB's side), Arrival nothing.
- **The personal poster.** The poster at the top of the movie page opens at full size (a viewer: Escape or a click outside closes it). For a movie in the user's list, **Change poster** on it opens a picker with the posters TMDB has **in the interface language** (textless ones and other languages are left out; the default poster is marked and the current one checked). A click on a tile applies it at once with an **Undo** toast; the magnifier on a tile opens the viewer with the posters one after another (← → keys or buttons, **Use this poster**). The choice is **personal and per language** (table `poster_choices`, see [Database](database.md)), applies only while the movie is in the list, stays when it is removed (so **Undo** and adding it again bring it back) and is the poster shown on the movie page, in My list and in search. Listing the posters asks TMDB and so happens **only when the picker opens**; saving or clearing a choice calls no TMDB. The picker shows thumbnails and the full-size view straight from TMDB's image server (`FRAMEPAGE_TMDB_IMAGE_URL`). The endpoints and their fields are in [`api/openapi.yaml`](../api/openapi.yaml).
- **The administrator's catalog** (`/catalog`, under **Administration → Catalog** in the navigation; `GET /api/admin/catalog`) lists every movie in the shared catalog, the most recently imported first, 50 at a time with **Show more**, and searches it by title. Each row shows when the movie was imported and when its data last came from TMDB, never who has it in their list. The page also explains how the catalog fills up, and the TMDB key section links to it. The page has two tabs, links with their counts: **Movies** at `/catalog` and **People** at `/catalog/people` (`pages/CatalogPeopleTab.tsx`; `GET /api/admin/people?q=&offset=&limit=&lang=`, administrators only, same paging rules as the movie list). The People tab lists everyone in the shared people catalog, newest first, 50 at a time: round photo, name, original name and what they are known for, how many catalog movies they have credits in, a chip (**page loaded** when someone opened their page, **only from credits** otherwise) and when they were added; a row opens `/people/:id`. The search is a case-insensitive part of a name in any language (`store.PeoplePage`: `LIKE` over `person_texts.name` through the `fp_fold` SQL function, which lower-cases and folds ё like the movie search does, with `%` and `_` taken literally; the movies count and the names come in the same query). The summary line says how many people match and for how many overall the page was loaded (`pagesLoaded`). The tab counts come from two one-row requests, not narrowed by a search.
- **Code:** the rules live in `internal/catalog` (search, preview, adding, the list, credits and the makers rule), which the HTTP handlers (`internal/server/catalog.go`) only call, so other clients (an assistant, a bot) can use the same service later; `internal/images` is the poster cache; `internal/tmdb/movies.go` is the TMDB part for movies and people (details, search, the posters of a movie, a person with their movie credits); `web/src/components/HeroPoster.tsx` and `PosterPicker.tsx` are the poster viewer and picker.

## Configuration

Environment variables, all optional:

| Variable | Default | Meaning |
|---|---|---|
| `FRAMEPAGE_ADDR` | `127.0.0.1:4080` | address to listen on |
| `FRAMEPAGE_DATA_DIR` | `data` | folder for the database (`framepage.db`), the key file `secret.key` and the downloaded posters (`images/`); created if missing; must not contain `?` (the server refuses to start). In Docker it is `/data`, a volume |
| `FRAMEPAGE_TMDB_API_URL` | `https://api.themoviedb.org/3` | the TMDB API (v3) the server talks to. Only tests change it, to point at the fake TMDB (`cmd/tmdbfake`). Must be `https://` — the key travels with every request — unless `FRAMEPAGE_TMDB_ALLOW_HTTP=1`; the server refuses to start otherwise |
| `FRAMEPAGE_TMDB_IMAGE_URL` | `https://image.tmdb.org/t/p` | where posters and backdrops are downloaded from (once each, see [Movies, the catalog and posters](#movies-the-catalog-and-posters)); the poster picker also hands this address to the browser, which shows the posters on offer from there. Only tests change it, to point at the fake TMDB (in the UI test stand the browser reaches it as the `tmdbfake` service). Must be `https://` like the API address, unless `FRAMEPAGE_TMDB_ALLOW_HTTP=1` |
| `FRAMEPAGE_MDBLIST_API_URL` | `https://api.mdblist.com` | the MDBList API (ratings) the server talks to. Only tests change it, to point at the fake MDBList (served by `cmd/tmdbfake` under `/mdblist`). Must be `https://` — the key travels in every request — unless `FRAMEPAGE_TMDB_ALLOW_HTTP=1`; the server refuses to start otherwise |
| `FRAMEPAGE_TMDB_ALLOW_HTTP` | empty | `1` allows a plain `http://` TMDB or MDBList address. **Tests only** (the fakes have no HTTPS) |

## Logs

The server logs to the console it was started from. How much it logs depends on the build:

| Build | Version | Log level |
|---|---|---|
| development: `go run`, plain `go build` | `dev` | **debug** — everything, including a line for every request |
| release: built with a version (the Docker image, later) | e.g. `v0.1.0` | **info** — start, stop and problems |

A release build sets the version like this:

```sh
go build -ldflags "-X framepage/internal/version.Version=v0.1.0" -o bin/ ./cmd/framepage
```

## API

Every endpoint is described in **[`api/openapi.yaml`](../api/openapi.yaml)** ([OpenAPI](https://spec.openapis.org/oas/v3.1.0) 3.1): requests, answers with their status codes, JSON schemas, examples and error codes. Any OpenAPI viewer shows it (for example the OpenAPI extension of your editor, or paste it into [editor.swagger.io](https://editor.swagger.io)).

The spec is checked by the Go tests:

- it must be valid OpenAPI;
- every `/api` answer the API tests get must match it: the status is documented for that operation and the body matches its schema. Two kinds of answers are let through without a schema check: the catch-all `404 not_found` for paths that don't exist, and the CSRF guard's `403 cross_site` / `415 json_required` for a method the path doesn't have (the guard answers before routing);
- every operation in it must exist in the server.

Posters are binary, so the spec lists the image types and the tests read them as files rather than text.

The tests see only what they exercise: a changed answer, status or route makes them fail, but something no test touches — say, a new optional request field — doesn't. So every change to an endpoint updates `api/openapi.yaml` in the same pull request, together with an API test for it.

The rules shared by all endpoints are in the spec's description: errors are `{"error": {"code", "message"}}` with a stable `code`; state-changing requests send `Content-Type: application/json`; bodies are one JSON object up to 1 MiB with no unknown fields. Paths outside `/api` serve the web app (see [The web app](#the-web-app)).

Conventions every answer follows (the API tests check the first two against the spec):

- **A field is always there; unknown is `null`.** Within one schema nothing is left out of an answer: what is not known is `null` (lists are `[]`). In the Go structs that means no `omitempty` on answer fields.
- **A movie is one shape.** Every movie object (search results, the list, the movie page, the answer to adding) carries the user's own data in `entry` (`{status, rating, addedAt, updatedAt}`), `null` when the movie is not in their list; nothing of it sits at the top level. The short form (`MovieSummary`: `id`, `title`, `originalTitle`, `year`, `posterPath`, `entry`) is for search and the list, the detailed one (`Movie`, `GET /api/movies/{id}`) adds the details. Changing, removing and restoring an entry answer with the `Entry` itself.
- **Language is `?lang=ru|en` in the query, never in a body.** One helper (`langOf` in `internal/server/catalog.go`) decides it for every endpoint: the query when it is `ru` or `en`, else the signed-in user's saved language (`preferences.locale`), else `en`. A poster choice (`PUT /api/list/{id}/poster`) is for the language it gives.
- **The signed-in user is `GET /api/me`** (`PATCH /api/me` changes it); the version in `GET /api/health` is told only to a signed-in user.

## Accounts and security

- **The first account is the administrator.** On a fresh database `GET /api/setup` says `needsSetup`, and `POST /api/setup` creates the administrator. The check "no users yet" and the insert are one SQL statement, so two simultaneous setups can't create two administrators.
- **Registration** is closed until an administrator opens it (`PUT /api/admin/registration`, stored in `app_settings`; see [Database](database.md)). `GET /api/registration` is public, so the sign-in page knows whether to offer sign-up. `POST /api/register` creates an account with the same e-mail and password rules as setup and signs it in; the role is always `user` (extra fields such as `role` are refused). While closed it answers 403 at once, before validating or hashing. `taken` marks an e-mail that is in use: the UNIQUE constraint decides, so two sign-ups racing for one address can't both succeed. The endpoints for administrators are wrapped in `requireAdmin` (401 when signed out, 403 for other roles, checked against the role just read from the database).
- **Sign-in protection** stops password guessing. Failed sign-ins are counted per e-mail (also for e-mails without an account, so the answer never reveals which exist) and per client address, in the `login_attempts` table (see [Database](database.md)), so a restart doesn't reset them. After the administrator's limit of attempts within 15 minutes (default 5, from 3 to 20; `GET`/`PUT /api/admin/security`, stored in `app_settings`) the e-mail is locked for 15 minutes; one client address gets 4 times as many failures. While locked, even the right password is refused **without looking up the account or hashing anything**: `429 too_many_attempts` with the wait in seconds in the `Retry-After` header and in `error.retryAfter`. Each attempt is counted **before** its password is checked (one SQL statement checks the lock and counts), so requests sent at the same time can't all slip past the limit: an attempt counts while its password is still being checked, and a request that arrives once the limit is reached that way gets 429. A successful sign-in then gives its attempt back and starts the e-mail's count over (ending its lock), not the address's; an attempt that ends in a server error or a cancelled request is given back too. The client address is the connection's own (`r.RemoteAddr`); `X-Forwarded-For` is ignored because anyone can send it — behind a reverse proxy every visitor shares the proxy's address and therefore the address limit. A new limit applies from the next failed attempt.
- **Cleanup:** once at start and then every hour the server deletes expired sessions and sign-in counters whose window and lock have passed (`cmd/framepage`; it stops cleanly on shutdown and logs only when it deleted something).
- **The server's TMDB key** is one setting for the whole server, managed by administrators only (Server settings in the web app; the requests are in [`api/openapi.yaml`](../api/openapi.yaml)). Both kinds of TMDB key work — the API Read Access Token and the API Key; the format is detected from the key's shape. A new key is **checked with TMDB first** and saved only if it works, so a failed replacement never loses the working key. The check happens only when the administrator asks for it: opening the settings page never calls TMDB. The administrator sees the format, the last 4 characters and when the key was checked, **never the key**, and the key is kept out of logs and error messages. The TMDB address must be HTTPS, and the client follows no redirect to another address.
- **Secrets at rest.** The TMDB key and the MDBList key are stored in `app_settings` **encrypted** with AES-256-GCM (`internal/secret`). The encryption key is the file **`secret.key` in the data folder** (32 random bytes, mode 0600), created at the first start and never overwritten. A copy of the database alone therefore doesn't reveal the key. **Back `secret.key` up together with the database** (whoever has both can read the secrets, so keep the pair out of shared places), and **never commit it** (`secret.key` is in `.gitignore`). If it is lost, the stored keys can no longer be read and the administrator enters them again.
- **E-mail** is the account name. It is trimmed and lower-cased, and must have one `@`, text before it, a dot in the domain, no spaces, at most 254 characters.
- **Passwords** are 10–256 characters with a lower-case letter, an upper-case letter, a digit and a symbol (any alphabet). They are hashed with **argon2id** (19 MiB of memory, 2 passes, 1 thread — the OWASP minimum) into a self-describing string, so the parameters can be raised later and old hashes still verify. Signing in with an unknown e-mail runs a dummy hash check, so it takes as long as with a wrong password, and the answer is the same; a password longer than the 256 that can be set is not hashed at all and is answered (and counted) like a wrong one. A new sign-in (also setup and registration) deletes the session the browser came with once the new one exists, so sessions don't pile up and a failed sign-in leaves the old one working. At most one hash per CPU core (at least 2) is computed at a time; further sign-ins wait in line, so a flood of requests can't exhaust memory. After the first run `POST /api/setup` answers 409 before validating or hashing anything.
- **Sessions:** signing in sets the cookie `framepage_session` — `HttpOnly`, `SameSite=Lax`, `Path=/`, 30 days, and `Secure` when the request came over HTTPS (directly or `X-Forwarded-Proto: https` from a proxy). The cookie holds a random 256-bit token; the database stores only its **SHA-256**, so session tokens can't be taken from a copy of the database and replayed. (A copy still holds the password hashes, which an attacker could try to guess offline — argon2id makes that slow.) The user and their role are read from the database on every request. Signing out deletes that session on the server.
- **Access tokens** let an assistant (MCP) sign in without a browser. A signed-in user creates one with `POST /api/me/tokens` (a name, the scopes `read` or `read`+`write`, and an expiry of 30, 90 or 365 days or never; default 90; at most 25 per account), lists them with `GET /api/me/tokens` and deletes them with `DELETE /api/me/tokens/{id}`; these endpoints take a session only, never a token. The token is `fpat_` + 32 random bytes in base64url and appears only in the answer to the creating request; the database stores only its **SHA-256** (`access_tokens`, see [Database](database.md)). The server-side check (`userByAccessToken`) hashes the token, finds a live one (unknown, deleted and expired are all "not found"), reads the user fresh from the database and records the last use at most once an hour. The requests are in [`api/openapi.yaml`](../api/openapi.yaml); the design is in [MCP](mcp.md).
- **Name, language and theme** belong to the account: every user the API returns carries them, and the user changes them on the settings page. The request and its rules are in [`api/openapi.yaml`](../api/openapi.yaml) (`PATCH /api/me`).
- **CSRF:** `POST`, `PUT`, `PATCH` and `DELETE` requests under `/api` are refused when the browser says the request is cross-site (`Sec-Fetch-Site: cross-site` or `same-site`), when an `Origin` header names another host than the request's, or when the body isn't `Content-Type: application/json` (a plain HTML form can't send that). Together with `SameSite=Lax` this closes the usual cross-site tricks. Clients other than browsers just send JSON. A proxy in front of the server must keep the browser's `Host` header (the Vite dev server does: `changeOrigin: false` in `web/vite.config.ts`), otherwise `Origin` and `Host` differ and every change is refused.

## MCP

AI assistants connect through the Model Context Protocol at `POST /mcp`, with a personal access token. The tools live in `internal/mcptools` (no HTTP; they call `internal/catalog`), the endpoint, token check, scopes and Origin check in `internal/server/mcp.go`. How it works, the tools and how to connect an assistant: [MCP](mcp.md). The tests are in `internal/server/mcp_test.go`; `/mcp` is not part of `api/openapi.yaml`.

## Database

Framepage keeps its data in **SQLite**: one file, `framepage.db` in the data folder, with its `-wal` and `-shm` companions. It runs in WAL mode (readers never wait for the writer) with foreign keys on. The driver is [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), written in pure Go, so no C compiler is needed.

**Migrations** change the database structure step by step. They are SQL files in `internal/store/migrations`, named `NNNN_description.sql`, built into the binary, and applied by [goose](https://github.com/pressly/goose) when the server starts — each once, in order, in its own transaction. goose records what is applied in the `goose_db_version` table.

To change the structure, add a new file with the next number:

```sql
-- +goose Up
CREATE TABLE example (...) STRICT;
```

Never edit a migration that has already been applied: someone's database already ran it. Tables are `STRICT`, so SQLite checks column types.

What is in the database — every table, column and link, with a diagram — is described in [Database](database.md). Update it in the same pull request as the migration.

## Checks and tests

There are three kinds of tests, in this order of importance:

1. **UI tests** (Playwright, a real Chromium) — what a person does in the web app, click by click.
2. **API tests** (Go `httptest`) — every endpoint: status codes, headers, JSON, errors.
3. **Unit tests** — small pieces of tricky logic.

**CI.** GitHub Actions ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) runs all of it on every pull request and every change of `main`, in seven jobs side by side, so a pull request shows which kind of check failed: **Go: lint** (`gofmt`: the official formatting; `go vet`: code that compiles but is almost certainly wrong), **Go: unit tests** (every package but `internal/server`), **Go: API tests** (`internal/server` but the MCP tests: the endpoints over HTTP, answers checked against `api/openapi.yaml`), **Go: MCP tests** (`TestMCP*` in `internal/server`: `/mcp` with the SDK's own client, see [MCP](mcp.md#tests)), **Web: lint** (ESLint), **Web: build** (`npm run build`: the type check, then the Vite build; the web app has no tests of its own — the UI tests cover it) and **UI tests** (the same `compose.test.yaml` stand as below; when it fails, the Playwright report and traces are kept for 14 days as the run's `playwright-report` artifact). A pull request can be merged into `main` only when all seven pass (required checks of the ruleset on `main`, by job name). GitHub lists a check as `CI / <name> (pull_request)`; the part in brackets is the event that started the run. Actions are pinned to commit hashes, with the version in a comment.

### Go checks and tests

```sh
gofmt -l .      # must print nothing
go vet ./...
go test ./...   # all Go tests
```

In Docker: `docker compose run --rm server <command>`. For the web app (in `web/`, or with `docker compose run --rm web`): `npm run lint`, `npm run typecheck`.

Go tests live next to the code they test (`internal/**/*_test.go`) and use only the standard library:

- **API tests** start the real HTTP handler on a local port with `net/http/httptest`, with a real SQLite database in a temporary folder, and check status codes, headers and JSON bodies. Every `/api` answer they get is also checked against `api/openapi.yaml` with [kin-openapi](https://github.com/getkin/kin-openapi), with the exceptions listed under [API](#api).
- **TMDB is always a fake in tests.** `internal/tmdb/tmdbfake` answers like the TMDB API for the endpoints Framepage uses (`/3/authentication`, `/3/search/movie`, `/3/movie/{id}` with credits, `/3/movie/{id}/images`, `/3/person/{id}` with movie credits (people of the fake credits only: Christopher Nolan with movies the fake has no page for and one without a date, Michael Caine with no Russian biography, Jóhann Jóhannsson with a deathday), `/3/collection/{id}` (one made-up collection, "Stargazers Collection": Inception, Interstellar, Arrival, "Stargazers: Beyond" — a movie the fake serves but no search finds, so opening it from the franchise page is what imports it — and one movie with no date and no page of its own; Spirited Away and Parasite are in none), and the images under `/t/p/{size}/{file}`), so no test reaches the real service. It knows a handful of movies (`tmdbfake.Movies`: ids, Russian and English titles, cast and crew with credits (one person on two movies, one with two jobs, 14 actors on one movie), names and characters that differ by language, and posters that differ by language, as on the real TMDB) that the tests rely on; two image names make it misbehave (`ImageMissing`, `ImageBroken`). API tests run it in the same process (`httptest`); UI tests run it as a service (`cmd/tmdbfake`). The keys it accepts (a token, an API key) and the ones that make it answer 401, 503 and 429 are **derived at run time**, not written in the code: nothing in the repository looks like a real key (secret scanners would flag it). The Go tests read them from the package; the UI tests ask the running fake (`GET /fake/keys`, see `tmdbKeys()` in `e2e/tests/env.ts`).
- **MDBList is a fake in tests too.** `internal/mdblist/mdblistfake` answers `GET /user` (the key check) and `POST /tmdb/movie/` (ratings by TMDB id) for a few of the fake TMDB's movies, with its own derived keys (valid, rejected, broken, busy). The UI test stand has no extra service for it: `cmd/tmdbfake` serves it under `/mdblist`, and its keys come with `GET /fake/keys` (`mdblist`, `mdblistRejected`, `mdblistBroken`, `mdblistBusy`).
- **Database tests** open a fresh database in a temporary folder: migrations run once, WAL and foreign keys are on.
- **Web app serving** is tested against a small in-memory build (`testing/fstest`): pages get `index.html`, assets are cached, `/api` is not swallowed.
- **Unit tests** cover small pieces of logic, such as reading settings, choosing the log level, password hashing and the validation rules.
- API tests that need a signed-in user use a small client with its own cookie jar and a server clock the test can move forward (to expire sessions, or to end a sign-in lock).

### UI tests

UI tests (`e2e/tests/*.spec.ts`) drive a real browser against a real server: the built web app embedded in the Go binary — the way users will run it — with an empty database. They use [Playwright](https://playwright.dev/).

**With Docker** (recommended), stop any test stand left from an earlier run, then run everything, then clean up:

```sh
docker compose -f compose.test.yaml down
docker compose -f compose.test.yaml run --rm e2e
docker compose -f compose.test.yaml down
```

The first `down` matters: `run --rm e2e` reuses a test server that is still running, and that server holds the code and web build from when it started, so the tests could pass against old code.

`compose.test.yaml` is a separate test stand that never touches the development services or their data:

1. `web-build` builds the web app into `web/dist`;
2. `tmdbfake` runs the fake TMDB, and under `/mdblist` the fake MDBList (`go run ./cmd/tmdbfake`), and reports when it answers; the server never talks to the real TMDB or MDBList here (`FRAMEPAGE_TMDB_API_URL`, `FRAMEPAGE_TMDB_IMAGE_URL` and `FRAMEPAGE_MDBLIST_API_URL` point at the fake);
3. `server` builds and starts the Go server with it embedded and an empty database (inside the container, so every run starts clean), and reports when it answers;
4. `e2e` runs the tests in the official Playwright image, which already has the browsers.

The first run takes about a minute (packages, Go build); later runs about half a minute. A failed test leaves a report in `e2e/playwright-report/` and a trace in `e2e/test-results/`; open the trace with `npx playwright show-trace <file>` or at [trace.playwright.dev](https://trace.playwright.dev/).

**Without Docker:** build the web app, start the fake TMDB and a server with its own empty database that uses it, then run the tests against it:

```sh
cd web && npm ci && npm run build && cd ..
# each in its own terminal; a separate data folder keeps your development database out of the tests
go run ./cmd/tmdbfake                                         # fake TMDB on 127.0.0.1:18081 (TMDBFAKE_ADDR changes it)
FRAMEPAGE_TMDB_API_URL=http://127.0.0.1:18081/3 FRAMEPAGE_TMDB_IMAGE_URL=http://127.0.0.1:18081/t/p FRAMEPAGE_MDBLIST_API_URL=http://127.0.0.1:18081/mdblist FRAMEPAGE_TMDB_ALLOW_HTTP=1 FRAMEPAGE_DATA_DIR=./tmp/e2e-data go run ./cmd/framepage      # PowerShell: set these with $env:NAME="value" first
cd e2e
npm ci
npx playwright install chromium
npx playwright test                    # BASE_URL=http://… to test another address, TMDB_FAKE_URL=http://… if the fake is elsewhere
```

Stop the server with Ctrl+C and delete `tmp/e2e-data` afterwards, so the next run starts with an empty database again (`tmp/` is ignored by git).

**Signed-in state.** The test stand starts one fresh server per run and the tests run in parallel, so they share one account:

- The `setup` project (`e2e/tests/global.setup.ts`) runs first and is the real first run: it creates the administrator (`admin@example.com`) through the first-run screen and saves the session cookie to `e2e/.auth/admin.json`. Test passwords are never written in the code: they are generated at run time (`newPassword()` in `e2e/tests/env.ts`), and the administrator's is kept in `e2e/.auth/admin-password`. The whole `e2e/.auth/` folder is git-ignored. Against a server that already has its administrator it signs in instead.
- Every other test starts signed in with that session (`playwright.config.ts`). A test that needs a visitor who is not signed in says `test.use({ storageState: SIGNED_OUT })` (from `tests/env.ts`).
- The name, language, theme and **list** are saved **per account**, so a test that changes them must not use the shared administrator (whose list stays empty, so `start.spec.ts` can rely on it). Each such test has its own account, named in `ACCOUNT_KEYS` in `tests/env.ts`: `global.setup.ts` registers all of them once, before any test runs (it opens registration only for that moment and puts the switch back as it was), and `signInAs(page, key)` (`tests/fixtures.ts`) signs in as one. A test that needs one more account adds a key to the list and uses it in one test only. Tests that only look at search results share the account `searcher`, whose list stays empty; every test that adds a movie has an account of its own. The **catalog** is shared by all accounts (a movie is in it once anyone adds it), so assertions about a search result accept it under "In the Framepage catalog" or "TMDB" unless the test set that up with a movie nobody else adds.
- **The TMDB key is one setting for the whole server.** Search and adding need a working key, so `global.setup.ts` saves one (the fake accepts it) and every test runs with it. `tmdb-key.spec.ts` is the only spec that deletes or replaces the key, so it runs in its own Playwright project (`tmdb-key`) that **depends on the main one**: it starts only after every other test has finished (and is skipped if one of them failed — fix that first). Its tests are `serial` (in order, in one worker), start with `beforeAll` deleting the key and end with `afterAll` deleting it again; what the app does *without* a key (search offering the catalog only) is tested there too. Failed checks (wrong shape, rejected, TMDB down or busy) save nothing, so they don't disturb the order either. A spec that needs some other key state plays the answers with `page.route`.
- **The MDBList key is one setting too.** `global.setup.ts` saves a working one (the fake accepts it), so the background job fetches ratings for every movie the tests import; `ratings.spec.ts` looks at the tiles and reloads until the job has run (`expect(...).toPass()`, no fixed waits). `mdblist-key.spec.ts` deletes and replaces the key, so it runs serially in the same last Playwright project as `tmdb-key.spec.ts`, starts from no key and puts a working key back at the end.
- A test that ends its session (sign out) must not use the shared one: it signs in again with `startOwnSession` (`tests/fixtures.ts`), which makes a new session.
- Registration is one switch for the whole server, so tests must not flip it in parallel. `registration.spec.ts` has a `serial` block that does it for real (its tests run in order in one worker, and `afterAll` closes registration again); everything else, including the sign-in test that expects no sign-up link, plays the server's answer to `GET /api/registration` with `page.route`. A test that needs a regular user registers one inside that block (visitor e-mails are random per run).
- **Sign-in protection is global, and so is the client address.** The limit is one setting, and every test comes from the same address (the test container), which has its own limit of 4 times the e-mail limit (20 by default) failed sign-ins within 15 minutes. So the suite keeps its failed sign-ins few: `login-lock.spec.ts` (5, on its own account `lockout`) and `auth.spec.ts` (2) make 7 in total, and the budget is written at the top of `login-lock.spec.ts`. Count before adding another failed sign-in. Tests never change the limit for real (`security-admin.spec.ts` saves the value that is already set, sends values the server refuses, or plays the answers with `page.route`); the address limit and a changed limit are covered by API tests.
- The real server can create its administrator only once, so `first-run.spec.ts` plays a server without one with `page.route` (`GET /api/setup` answers `needsSetup`, and the answers to `POST /api/setup` are made up, including the `422` field problems).

Writing UI tests:

- Every test starts in a fresh browser: English, light system theme, nothing saved. Change it with `test.use({ locale: 'ru-RU' })` or `colorScheme: 'dark'`.
- Find elements the way a person does: `getByRole`, `getByLabel`, `getByText`; `data-testid` only where there is no accessible name.
- Simulate server problems with `page.route(...)` rather than breaking the server.
