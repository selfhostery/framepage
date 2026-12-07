# Catalog refresh — the plan

> **Status: planned.** How the shared catalog keeps its movies and series up to date with TMDB in the background: what is refreshed and why, the schedule, how it stays within TMDB's limits, what the administrator sees and can do. The pull request that builds it moves the details into [database.md](database.md), [development.md](development.md) and `api/openapi.yaml`, and marks this file done.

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

Everything the catalog takes from TMDB, in every catalog language, the same way as at the import: the titles and overviews, genres, posters and backdrops, the release date and the releases by country with their age ratings, TMDB's rating, the runtime, the countries, budget, box office and studios, the cast and crew, the videos, the franchise (a movie's TMDB collection with its parts); for a series also its status, its seasons and episodes (names, overviews, air dates, runtimes, stills, ratings) and its next episode. A series is always fetched **in full**: up to 15 seasons and the Specials it is one request per language anyway.

**Kept as they are:** a user's own poster choice, kinds an administrator set by hand, everything personal (lists, ratings, watched episodes). The ratings from IMDb, Rotten Tomatoes and Metacritic come from MDBList on their own weekly schedule, for movies only so far (series get them with the "fresh data" step of [tv-series.md](tv-series.md#pull-requests)). People's pages are not refreshed yet.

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

**Load:** a movie costs 2 requests (one per language) plus one for videos in another original language and 2 for its franchise; a series 2, plus one per 20 seasons beyond the first 15 in each language and one for videos. A catalog of 5,000 titles comes to about 1,000 requests a day.

## TMDB's limits

TMDB has no daily limit; it caps bulk use "somewhere in the 40 requests per second range" and answers `429` above it ([rate limiting](https://developer.themoviedb.org/docs/rate-limiting)). The refresh goes **one title at a time with a 2-second pause** between titles, a few requests per second at most, so it stays far below. A `429`, a rejected key or TMDB not answering stops the round; the next round, ten minutes later, goes on where it stopped. A problem of one title (TMDB no longer has it, or answers about another one) keeps the saved data, records the error on the title and moves on; that title is tried again at its usual interval.

TMDB's change lists (`/movie/changes`, `/tv/changes`: the ids changed in the last day) are not used for now: they give ids only, ~5,700 movies and ~1,800 series a day, and miss the ratings (votes are not edits). They can later let large catalogs touch old movies less often.

## How it runs

- **One background job for movies and series**, in place of the four backfill jobs (credits, franchises, facts, videos) that filled in titles imported before those were kept: a refresh brings all of it. After the update every title is due once, oldest first.
- It runs at start, every ten minutes and when asked; a round takes every title that is due, earliest first.
- **A page never waits for it.** Opening a movie or a series whose refresh is overdue puts it first in the queue; the page shows the saved data, and the fresh data is there on the first open after that refresh is done. (Day to day a round clears the queue in minutes, so a title is overdue mostly when the server was off or had no key. Right after the update every title is due at once: a catalog of 5,000 titles then takes a few hours, 2 seconds a title, oldest first, and the panel shows the queue shrinking.)
- The administrator can **refresh one title now** (the request waits for TMDB, a few seconds, and answers with the fresh row) and **run the queue now** (starts a round at once; there is no "refresh everything", which would take hours and help nobody).

## What the administrator sees

In **Catalog** (administrators only), above the Movies and Series tabs, a **TMDB refresh** panel:

```
TMDB refresh                                              [Run now]
Due now: 12 · next 24 hours: 140 · next 7 days: 820
Last round: 14:05–14:07 — 37 refreshed, 1 failed
⚠ Stopped: TMDB asked to slow down (14:07). The next round tries again.
▸ How the catalog is refreshed
   (the schedule and the "What is refreshed" list above, in short)
```

- While a round runs, the second line says **Refreshing…** and **Run now** is disabled.
- With no TMDB key: "Paused: no TMDB key" with the link to server settings.
- With titles whose last refresh failed: "3 titles failed" — the rows show why.

Each row of the Movies and Series lists already shows when the title was added and refreshed; it also gets the **next refresh**, the **last error** if any, and a **Refresh now** button (↻):

```
Dune: Part Two (2024)   Added 3 Dec · Refreshed 5 Dec · Next 5 Jan              [↻]
Shōgun (2024–)          Refreshed today 09:12 · Next tomorrow                    [↻]
Some old movie (1999)   ⚠ Not found on TMDB (5 Dec) · Next 5 Jan                 [↻]
```

The button turns into a spinner while TMDB answers, then the row shows the new dates (or the error, as a toast for TMDB-wide problems like a rate limit).

## Not now

TMDB's change lists; refreshing only the seasons that change; refreshing people's pages; a schedule the administrator can set; a history of what changed; "refresh everything"; request budgets and `Retry-After`; a page waiting for or polling a refresh; cleaning up old poster files (its own roadmap step).

## Pull requests

1. This plan.
2. The server: the refresh job in place of the backfills, the schedule, the per-title state in the database, the API for the panel and the buttons, with tests.
3. The panel and the catalog rows in the web app, with UI tests.
