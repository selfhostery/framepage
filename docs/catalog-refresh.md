# Catalog refresh — the plan

> **Status: done.** The plan, the server (the refresh job, the schedule, the state per title, the administrator's API) and the panel and catalog rows in the web app. How the shared catalog keeps its movies and series up to date with TMDB in the background: what is refreshed and why, the schedule, how it stays within TMDB's limits, what the administrator sees and can do. The built parts are described in [development.md](development.md#movies-the-catalog-and-posters), [database.md](database.md) (`titles.refresh_*`) and `api/openapi.yaml`.

## Why

A title is imported from TMDB the first time anyone opens it, and pages never wait for TMDB again. But TMDB's data goes on changing after the import, most of all around a release:

| Title | What changes | Matters to a user |
|---|---|---|
| A movie before its release and in the first months after | release dates and age ratings by country, the poster (a teaser gives way to the official one), the **Russian title and overview** (they often appear weeks later), trailers, the cast, the runtime, the IMDb id, TMDB's rating (fast), the box office (every week of the run) | a lot |
| A movie from three months to a year old | its rating, the final box office, digital releases, translations, videos | some |
| An older movie | now and then an editor's fix, another poster; the rating drifts slowly | little |
| A series on the air | new episodes with their names, dates and stills, the next episode, the status, the cast | **the most**: progress and "up next" follow it |
| A series between seasons, announced or in production | the dates of the new season, the status | some |
| A series that ended or was canceled | almost nothing | little |

## What is refreshed

Everything the catalog takes from TMDB, in every catalog language, the same way as at the import: the titles and overviews, genres, posters and backdrops, the release date and the releases by country with their age ratings, TMDB's rating, the runtime, the countries, budget, box office and studios, the cast and crew, the videos, the franchise (a movie's TMDB collection with its parts); for a series also its status, its seasons and episodes (names, overviews, air dates, runtimes, stills, ratings), each season's cast and crew, each episode's guest stars and crew, and its next episode. A series is always fetched **in full**: up to 15 seasons and the Specials it is one request per language anyway.

**Kept as they are:** a user's own poster choice, categories an administrator set by hand, everything personal (lists, ratings, watched episodes). The ratings from IMDb, Rotten Tomatoes and Metacritic come from MDBList on their own weekly schedule, for movies only so far (series get them with the "fresh data" step of [tv-series.md](tv-series.md#pull-requests)). People's pages are not refreshed yet.

**Books** ([books.md](books.md)) are refreshed by the same job from Open Library: the work and its authors, as at the import. A book first published this year or the last is due again in a week, any other in a month (`catalog.BookRefreshInterval`). One book costs 2 requests (the work and its line in the search index) plus one per author, one more when Open Library redirects the work or an author to another, at the Open Library client's pace (one request a second, for the whole server). Open Library needs no key, so books are refreshed without a TMDB key too. A work Open Library has since merged into another keeps its row, id and users' entries, with the other work's data. A `429` or Open Library not answering stops the books of the round only (`openlibrary_rate_limited`, `openlibrary_unavailable`); TMDB's trouble likewise stops only movies and series, and the round goes on with the other source's titles.

**Manga** ([manga.md](manga.md)) are refreshed by the same job from AniList: the manga and its makers, as at the import, in one request. A manga still coming out, on a break or not out yet is due again in a week, any other in a month (`catalog.MangaRefreshInterval`), at the AniList client's pace (one request every two seconds, for the whole server). AniList needs no key either. A `429` or AniList not answering stops the manga of the round only (`anilist_rate_limited`, `anilist_unavailable`).

An episode TMDB has deleted is deleted with the refresh, and the "watched" marks on it with it; the server log says how many marks went. (TMDB keeps an episode's id when it renumbers it, so this is only for episodes really removed.)

## The schedule

Automatic, no settings. When a title is imported or refreshed, its next refresh is set by its own data:

| Title | Next refresh |
|---|---|
| Movie released, or to be released, within three months of today | in a day |
| Movie released three to twelve months ago, or to be released later than three months from now, or with no release date | in a week |
| Movie released more than a year ago | in a month (30 days) |
| Series that ended or was canceled — even with its last episode a day ago (this row comes first) | in a month |
| Series with an episode in the last 30 days or the next one within 30 days | in a day |
| Any other series: between seasons, announced (`Planned`, `Pilot`), in production, or with no status | in a week |

The time counts from the title's own refresh, not from midnight, so refreshes spread over the day by themselves.

**Load:** a movie costs 3 requests (one per language: Russian, English, German) plus one for videos in another original language and 3 for its franchise; a series 3, plus one per 20 seasons beyond the first 15 in each language, one per season and language for the season's cast and crew (TMDB can't append it to the series' request) and one for videos. A catalog of 5,000 titles comes to about 1,500 requests a day (German, the third language, added half again to the 1,000 of two languages).

## TMDB's limits

TMDB has no daily limit; it caps bulk use "somewhere in the 40 requests per second range" and answers `429` above it ([rate limiting](https://developer.themoviedb.org/docs/rate-limiting)). The refresh goes **one title at a time with a 2-second pause** between titles, a few requests per second at most, so it stays far below. A `429`, a rejected key or TMDB not answering stops the movies and series of the round (books go on, from Open Library); the next round, ten minutes later, goes on where it stopped. A problem of one title (TMDB no longer has it, or answers about another one) keeps the saved data, records the error on the title and moves on; that title is tried again at its usual interval. A title saved without a part that takes a request of its own (videos in its original language, its franchise) because TMDB was in trouble stays due and stops the round's movies and series, so the next round brings the rest.

TMDB's change lists (`/movie/changes`, `/tv/changes`: the ids changed in the last day) are not used for now: they give ids only, ~5,700 movies and ~1,800 series a day, and miss the ratings (votes are not edits). They can later let large catalogs touch old movies less often.

## How it runs

- **One background job for movies and series**, in place of the four backfill jobs (credits, franchises, facts, videos) that filled in titles imported before those were kept: a refresh brings all of it. After the update every title is due once, oldest first.
- It runs at start, every ten minutes and when asked; a round takes every title that is due, earliest first. Every refresh of a movie also fetches its franchise again (3 requests), so a new part of a collection reaches the franchise page.
- **A page never waits for it.** Opening a movie or a series whose refresh is overdue puts it first in the queue; the page shows the saved data, and the fresh data is there on the first open after that refresh is done. (Day to day a round clears the queue in minutes, so a title is overdue mostly when the server was off or had no key. Right after the update every title is due at once: a catalog of 5,000 titles then takes a few hours, 2 seconds a title, oldest first, and the panel shows the queue shrinking.)
- **A new catalog language** comes the same way: when German was added (migration 2), every movie and series without German texts was made due at once, so the refresh brings them over the following rounds, oldest due first; until then a page shows English in its place. People's pages keep the languages they were imported in (they are not refreshed yet); a person's name in a title's cast comes with the title's refresh.
- The queue is the database (`titles.refresh_due_at`); the last round and the titles moved first live in the server's memory, so a restart forgets them and the next round starts over from the database.
- The administrator can **refresh one title now** (the request waits for TMDB, a few seconds, and answers with the fresh row) and **run the queue now** (starts a round at once; there is no "refresh everything", which would take hours and help nobody).

## What the administrator sees

The API (`api/openapi.yaml`): `GET /api/admin/refresh` gives the panel (`RefreshStatus`), `POST /api/admin/refresh/run` is **Run now**, `POST /api/admin/catalog/{id}/refresh` is a row's **Refresh now**, and every row of `GET /api/admin/catalog` carries `nextRefreshAt` and `refreshError`.

In **Catalog** (administrators only), above the list of every section (Movies, People, Series, Books and Manga: the panel is about the whole catalog), a **Catalog refresh** panel:

```
Catalog refresh                                           [Run now]
Due now: 12 · next 24 hours: 140 · next 7 days: 820
Last round: 14:05–14:07 — 37 refreshed, 1 failed
⚠ Stopped: TMDB asked to slow down (14:07). The next round tries again.
▸ How the catalog is refreshed
   (the schedule and the "What is refreshed" list above, in short)
```

- **Counts** (`dueNow`, `dueIn24Hours`, `dueIn7Days`; each includes the earlier ones): always shown, `0` too.
- **Running** (`running`): the counts line ends with **Refreshing…** and **Run now** is disabled. While it runs, and for half a minute after **Run now**, the panel asks for the status again every few seconds; otherwise only when the page opens.
- **Last round** (`lastRound`, `null` until a round since the server started did something): start and end times (a running round has no end: "since 14:05"), refreshed and failed. `stoppedBy` adds a warning line: `tmdb_rate_limited` "Stopped: TMDB asked to slow down. The next round tries again.", `tmdb_unavailable` "Stopped: TMDB isn't answering. The next round tries again.", `tmdb_key_rejected` "Stopped: TMDB doesn't accept the key." with the link to server settings, `internal` "Stopped: the server failed; its log says why."
- **No key** (`keySet: false`): "Movies and series are paused: there is no TMDB key. Books and manga are refreshed all the same." with the link to server settings; the last round is shown too, and **Run now** works (for books and manga).
- **Books stopped** (`stoppedBy` `openlibrary_rate_limited`, `openlibrary_unavailable`): "Books stopped: Open Library asked to slow down / isn't answering. The next round tries again."
- **Manga stopped** (`stoppedBy` `anilist_rate_limited`, `anilist_unavailable`): "Manga stopped: AniList asked to slow down / isn't answering. The next round tries again."
- **Failed titles** (`failed` > 0): "3 titles failed their last refresh; their rows say why."
- **Run now**: `POST /api/admin/refresh/run`; a toast "The refresh has started" (or "is already running").
- **How the catalog is refreshed**: a collapsed block with the schedule (the table above in four short lines) and what is and isn't refreshed, as in [What is refreshed](#what-is-refreshed).

Each row of the Movies and Series lists already shows when the title was added and refreshed; it also gets the **next refresh**, the **last error** if any, and a **Refresh now** button (↻):

```
Dune: Part Two (2024)   Added 3 Dec · Refreshed 5 Dec · Next 5 Jan              [↻]
Shōgun (2024–)          Refreshed today 09:12 · Next tomorrow                    [↻]
Some old movie (1999)   ⚠ Not found on TMDB (5 Dec) · Next 5 Jan                 [↻]
```

- **Next** (`nextRefreshAt`): "today 18:30", "tomorrow", or the date; a time already past is "due now".
- **Error** (`refreshError`, `null` when the last refresh worked): `not_found` "Not found on TMDB", `wrong_answer` "TMDB answered about another title", with the date (`at`), in the warning colour, in place of "Refreshed …" (that date is of the last refresh that worked).
- **Refresh now** (↻, an icon button labelled "Refresh from TMDB now"): `POST /api/admin/catalog/{id}/refresh`; a spinner while TMDB answers (a few seconds), then the row is replaced with the answer (new title, poster, dates, or the error) and the panel's counts are asked for again. TMDB-wide trouble is an error answer (`tmdb_key_missing`, `tmdb_key_rejected`, `tmdb_rate_limited`, `tmdb_unavailable`): a toast with the usual text, and the row stays as it was.

## Not now

TMDB's change lists; refreshing only the seasons that change; refreshing people's pages; a schedule the administrator can set; a history of what changed; "refresh everything"; request budgets and `Retry-After`; a page waiting for or polling a refresh; cleaning up old poster files.

## Pull requests

1. This plan.
2. The server: the refresh job in place of the backfills, the schedule, the per-title state in the database, the API for the panel and the buttons, with tests. *(done)*
3. The panel and the catalog rows in the web app (`components/RefreshPanel.tsx`, `pages/CatalogPage.tsx`, `api/admin-catalog.ts`), with UI tests (`e2e/tests/catalog-refresh.spec.ts`). *(done)*
