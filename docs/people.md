# People: cast, crew and their pages

> **Status: all four pull requests are built: the data and the API for a movie's people, the screens on a movie page and the full list, and a person's page.** This document is the plan the pull requests follow (see [Pull requests](#pull-requests)). Each of them updates it to say what works. The prototype the screens follow was approved on 2026-11-30.

A movie's page shows who made it and who is in it, and every person has a page of their own with their movies. People are a **shared catalog**, like movies: one person, one row, whichever movies and users they appear for.

## Principles

- **The same rules as movies.** People come from TMDB, live in the shared catalog, and are read from the local database. TMDB is called only when the movie is imported (its credits come in the same request) and the first time anyone opens a person's page: like a movie's first open, that page waits for the import and is then drawn from our own data (the speed rule's exception in `AGENTS.md` covers both).
- **Everything at once, pictures on demand.** TMDB sends a movie's full cast and crew in the answer we already ask for when importing it (`/movie/{id}?append_to_response=credits`). Keeping only the first few would save no request, so all of them are stored. Photos are not downloaded in advance: like posters, a photo is fetched into the local image cache the first time a page shows it.
- **One id for everything a person sees.** A person has a public id like a movie's, the same on every server and reversible to the TMDB id (`/people/7xq2m4k9ta`, see [`internal/publicid`](../internal/publicid/publicid.go)). No TMDB numbers in addresses or answers, apart from the link to TMDB.

## Screens

### On the movie page

**Built** (`web/src/components/TitleCredits.tsx`, between **Mine** and **About**; the series page has the same section over all the series' seasons, with its creators in place of the directors on **Main**, the actors' episodes beside their characters, and `GET /api/series/{id}/credits` for the full lists; a season has the same section over its own episodes, below the episode list, with its full list at `/series/:id/seasons/:n/credits`): one section **Cast & crew** (*Актёры и съёмочная группа*) with tabs over one row of portrait cards (a photo, a name and what they did), like mdblist.com shows it. The prototype was approved on 2026-12-01.

- **Main** (*Главное*, the default): the directors (their key jobs, in the accent color), then the first actors with their characters, 10 cards in all, ending with *All N →* to the full list.
- **Cast N** (*Актёры*): every actor in billing order. The full credits (`GET /api/movies/{id}/credits`, read from the catalog) are fetched only when this tab or **Crew** is first opened; until then the first 12 from the movie's own answer are shown.
- **Crew N** (*Съёмочная группа*): the key crew first (**one card per person** with all of their key jobs: "Director, screenplay, producer"), and above the row the departments as buttons with their counts; choosing one shows its people.
- A tab with nothing in it is hidden; a link under the row opens the full list. Key jobs, in this order: director → screenplay (Screenplay, Writer) → story and the source (Story, Novel: "Novel") → composer (Original Music Composer) → director of photography → producer.

The key jobs and their order are a table in the code (`internal/catalog`), not in the database, so they can change without a migration. The ~20 most common job names (and the departments) are translated in the web app (`web/src/lib/jobs.ts`); others show as TMDB names them.

### An episode's people

**Built**: an episode's page (the website's `/series/:id/seasons/:n/episodes/:e`, the episode screen on Android) shows who directed it and who wrote it ("Directed by", "Written by", "Story by"), each linking to the person's page, and its **Cast & crew** as the season's: the directors lead Main, then the **guest stars** with their characters (*Ricken · Guest star*), then the season's regular cast with their episodes in the season; Crew has the episode's whole crew by department, and the full list is at `…/episodes/:e/credits`. One request brings them all (`GET /api/series/{id}/seasons/{n}/episodes/{e}/credits`, from the catalog).

### Full list: `/movies/:id/credits`, `/series/:id/credits` and `/series/:id/seasons/:n/credits`

**Built** (`web/src/pages/CreditsPage.tsx`; tabs below 720px wide; a series' actors also with their episodes). Every row links to the person's page. A page of its own, so a long list doesn't weigh down the movie page, has its own address and works with Back.

- **Actors** in billing order, with their characters.
- **Crew** grouped by department in a fixed order: directing, writing, production, sound and music, camera, editing, art, costume and make-up, visual effects, then the rest (lighting, crew, …). A person with several jobs in one department is listed once with all of them.
- Wide screens show the two side by side; on a phone they are two tabs.

### A person: `/people/:id`

**Built** (`web/src/pages/PersonPage.tsx`; the cards and rows of a movie's people link to it). The first open of a person waits for the import (a status line "Loading the person…"); errors read as a movie's do.

- Photo, name (and the original spelling when the language differs), what they are known for (acting, directing, …).
- Born (date and age; for someone who died, the date of death and the age at death), place of birth, how many of their movies and series are in the user's library. A fact TMDB doesn't have is left out.
- Biography in the account's language (English when TMDB has none in it); one longer than 800 characters is cut with a "Show all" button.
- Links to TMDB and IMDb. The page's link to Open Library for an author (`openLibraryUrl`) comes with the books' web pull request.
- An author's **books** ([books.md](books.md#authors)): the server gives them with the page (`books`); the web app shows them with the books' pull request.
- **Filmography**, all of it, movies and series together, grouped by job (actor, director, screenplay, producer, …), newest first (a series by its first episode): year, poster, title, character or job, and the user's status for titles in their library. A series is marked as one, has how many of its episodes the person is in (TMDB's count) and, for an actor of a series in the catalog, in how many of its seasons ("19 episodes · 2 seasons"), and opens the series page. Titles not yet in the catalog are shown too: they have a public id like a search result, and opening or adding one imports it.

### For the administrator (built)

The administrator's **Catalog** page has a **People** section (`/catalog/people`, chosen in the navigation: sidebar, rail or drawer; the page has no tabs and is titled *Catalog · People*; `GET /api/admin/people`): every person in the catalog, newest first, with a search by name in any language, how many catalog movies they are credited in, and whether their own page has been opened (**page loaded**) or they are known only from movies' credits. A row opens the person's page. It never shows who opened what.

## Storage

New tables (migrations `0011_people_credits.sql` and `0012_person_filmography.sql`; described in [Database](database.md)), all built:

| Table | Rows | Columns |
|---|---|---|
| `people` | one per person | `id`, `public_id` (unique), `tmdb_id` (unique; `NULL` for an author TMDB doesn't know), `openlibrary_id`, `wikidata_id`, `books_at` (an author's, see [books.md](books.md#authors)), `anilist_id` and `manga_at` (a maker of manga's, see [manga.md](manga.md#makers)), `profile_path`, `known_for` (TMDB department), `birthday`, `deathday`, `place_of_birth`, `imdb_id`, `details_at` (when the person's own page data was fetched; `NULL` until the page is first opened), `created_at` |
| `person_texts` | per person and language | `person_id`, `lang`, `name`, `biography` |
| `credits` | one per credit TMDB lists: an actor can have several (two roles in one movie, each with its own character and billing), a crew member one per job; a series also has its seasons' and episodes' own credits (`season_id`, `episode_id`, migration `0038_season_credits.sql`) | `id`, `title_id` → `titles`, `season_id`, `episode_id`, `person_id` → `people`, `kind` (`cast` or `crew`), `department`, `job` (`Actor` for cast, `Guest Star` for an episode's guest star), `position` (TMDB's billing `order` for cast; the order in TMDB's list for crew), `episodes` |
| `credit_texts` | per credit and language | `credit_id`, `lang`, `character` (cast only; TMDB translates characters too: "Пол Атрейдес") |
| `person_filmography` | per person and language | `person_id`, `lang`, `items` (JSON: the type — movie or series —, TMDB id, title, date, poster, character or job, department, a series' episode count), `fetched_at` |

- **Who comes first** is `position`: TMDB's billing order for actors (0 is the lead). Crew have no billing on TMDB, so the key-jobs table above decides their order on the movie page, and departments decide it in the full list.
- **Names are per language**, like movie titles: TMDB answers "Тимоти Шаламе" in Russian and "Timothée Chalamet" in English.
- The filmography is a **snapshot** taken when the person's page is first opened: it lists titles that may not be in the catalog, so it can't be rows of `credits`. Titles that *are* in the catalog get the user's status at read time, and an actor's seasons of a series in the catalog are counted from `credits` then.
- `titles.directors` and `title_texts.directors` go away: directors are credits now. The search index kept the directors' names (from `credits`) until `0040`: since then a title is found by its own names and a person by theirs (`people_fts`).
- Deleting a title deletes its credits; a person stays (they may be on other movies, or on nothing yet after the page was opened): `credits.person_id` is `ON DELETE RESTRICT`, so a person with credits can't be deleted from under them.

## Import and refresh

- **Built: a movie's import** (first open, add to library, catalog refresh) stores its credits from the answers it already gets, one per language: people are upserted by `tmdb_id`, the movie's credits are replaced as a whole.
- **Built: movies already in the catalog** got no credits when they were imported. The catalog refresh ([catalog-refresh.md](catalog-refresh.md)) fills them in, one title at a time; until then such a movie's page simply has no cast rows. It never runs while a page is waiting.
- **Built: a series' import** stores its own credits (TMDB's `aggregate_credits` over all seasons and its creators), each season's (`/tv/{id}/season/{n}/aggregate_credits`: one more request per season and language, four at a time, since TMDB can't append it to the series' request) and each episode's guest stars and crew (in the season answers the import already gets). The catalog refresh replaces all of them; series imported before were made due for it.
- **Built: a person's page** the first time anyone opens it: `/person/{id}?append_to_response=combined_credits` per language (TMDB's combined answer: the details with the movies and series), stored in `people`, `person_texts` and `person_filmography`, shared by everyone. The page waits for this import and then shows what was stored, exactly as a movie's first open does (the same one-import-at-a-time guard; the same TMDB error answers when TMDB can't be reached). Later opens read the database and never wait.
- **Built: makers of manga** come from AniList and are the same people too, but AniList gives no other ids, so they are never tied to a person from TMDB or Open Library ([manga.md](manga.md#makers)); their page lists their manga with their role, and its first open fetches the person from AniList.
- **Built: authors** of books come from Open Library and are the same people, tied to a person from TMDB only by the same Wikidata or IMDb id ([books.md](books.md#authors)). A person's page first open also imports what the other source has: an author's books, a TMDB person's movies.
- **Photos**: TMDB's `profile_path`, served through `/api/images` like posters, which gains the profile sizes (`w185` for cards and lists, `h632` for the person page).

## API

`GET /api/movies/{id}` and `GET /api/movies/{id}/credits` are built (pull request 2; `directors` left the movie's answer: the directors are the makers with the job `Director`). `cast` has `character` `null` when TMDB gives none, `profilePath` is `null` without a photo. `/api/images` accepts the sizes `w185` and `h632`. `GET /api/people/{id}` is pull request 4 (built).

| | |
|---|---|
| `GET /api/movies/{id}` | gains `cast` (the first 12: `person` {`id`, `name`, `profilePath`}, `character`), `makers` (key crew merged per person: `person`, `jobs` [job names in order]), `castCount` and `crewCount` (distinct people) |
| `GET /api/movies/{id}/credits` | the full lists: `cast` in billing order; `crew` as `departments` in the fixed order, each with its people and their jobs |
| `GET /api/people/{id}` | a person's page: details and the whole filmography (movies and series, each item a `title` with its `type`, a series' `episodes` and `seasons`), imported on the first open (see [A person](#a-person-peopleid) and [Import and refresh](#import-and-refresh)); the fields are in [`api/openapi.yaml`](../api/openapi.yaml) |
| `GET /api/series/{id}/seasons/{n}` | gains a season's `cast` (the first 12, with their episodes in the season), `makers`, `castCount`, `crewCount`, as a series has them |
| `GET /api/series/{id}/seasons/{n}/credits` | a season's full lists, shaped as a series' |
| `GET /api/series/{id}/seasons/{n}/episodes/{e}/credits` | an episode's people: the season's `cast`, its `guestStars`, `makers` (who directed and wrote it) and its crew by department |

Everything follows the API's conventions (`docs/development.md`): `?lang`, fields always present (`null` when unknown), the movie's `entry` shape. All of it is in `api/openapi.yaml` with the pull request that builds it.

## Tests

- **Store and catalog**: credits stored per language and replaced on refresh, people shared between movies, key crew merged per person and ordered by the table, departments in order, the backfill task filling movies one by one and stopping when none is missing.
- **API** (`httptest`, the fake TMDB, answers checked against the spec): the new fields of a movie, the full credits, a person's page imported once and then read locally, filmography with catalog and non-catalog movies and the user's status, unknown ids.
- **The fake TMDB** gains credits for its movies (several cast and crew, one person in two movies and with two jobs, translated names and characters) and `/person/{id}`.
- **UI**: the movie page's Cast & crew section and its tabs, the full list (both sections, tabs on a narrow screen), a person's page and opening a movie from it, Russian.

## Pull requests

1. **This design** (`docs/people.md`, roadmap link).
2. **People and credits, API** (done): the migration, import of credits, the backfill task, `cast`/`makers` in a movie's answer, `GET /api/movies/{id}/credits`, profile sizes in `/api/images`, `directors` replaced; tests; `api/openapi.yaml`, `docs/database.md`.
3. **The movie page and the full list** (done): the two rows and `/movies/:id/credits`, with UI tests.
4. **A person's page** (done): `GET /api/people/{id}` with its import (`catalog.Service.Person`, one import of a person at a time), `/people/:id`, the links from the cards and rows, with API and UI tests.
5. **The administrator's people list** (done): the People section of the Catalog page and `GET /api/admin/people`, with API, store and UI tests.

## Later

- Refreshing a person's filmography and a movie's credits now and then (new movies, corrected credits), in the background.
- *Known for*: a few of a person's best-known movies above the filmography.
- The cast in MCP's `get_movie`, and a tool to look a person up.
