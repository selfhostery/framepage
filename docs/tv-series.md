# TV series — the plan

> **Status: being built.** Done: the plan and the prototype, series in the catalog (import and read API), series in the library (statuses and progress per episode), the series screens (My series, the series page, the season view), the search over both types with All · Movies · Series, a series opening from the search, and the administrator's catalog of series. Next: fresh data (refresh and MDBList ratings), people and assistants. How Framepage adds TV series next to movies: what comes from TMDB, how it is stored, the API, the screens and the order of the pull requests. Each pull request that builds a part updates this file (and moves what it built into the matching docs: [database.md](database.md), [development.md](development.md), `api/openapi.yaml`). The open questions at the end have a chosen default each; the owner can change any of them before the part that depends on it is built.

Prototype of the series page and the season view: **[interactive prototype](https://claude.ai/artifact/MPw3hsjCZXLAm8b6T1eH76)** (compact, medium and expanded widths, both themes). No series screen is built before the owner approves it.

## What a series is in Framepage

- A **series** is a title of the type `series` in the shared catalog, next to movies. It has **seasons** (season 0 is TMDB's "Specials") and every season has **episodes**.
- A user keeps a series in their library like a movie: a **status**, a **rating** and, new for series, **progress**: which episodes they have watched.
- Data comes from **TMDB's TV API** (`/tv/{id}`). Anime that TMDB lists as TV series opens as a series. Such a series ([title-categories.md](title-categories.md)) gets the **category** `anime` by an automatic rule (TMDB's genre *Animation* and the original language Japanese), and an administrator sets it by hand where the rule doesn't; anime catalogs come later as one more source of data, not as a separate type.
- The rules that hold for movies hold here: pages read only our own database; the one exception is the **first open of a series the catalog does not have yet** — it is imported before it is shown, and after that it never waits on TMDB again. Data then stays fresh through a **background refresh** (below).

## TMDB for TV

| What | Request | Notes |
|---|---|---|
| Details | `GET /tv/{id}?language=…&append_to_response=…` | `name`, `original_name`, `original_language`, `first_air_date`, `last_air_date`, `status` (`Returning Series`, `Ended`, `Canceled`, `In Production`, `Planned`, `Pilot`), `type` (`Scripted`, `Miniseries`, `Documentary`, `Reality`, `Talk Show`, `News`, `Video`), `in_production`, `number_of_seasons`, `number_of_episodes`, `episode_run_time` (often empty now), `genres`, `origin_country`, `production_countries`, `production_companies`, `networks`, `created_by`, `seasons` (a short entry per season), `last_episode_to_air`, `next_episode_to_air`, `vote_average`, `vote_count`, `poster_path`, `backdrop_path`, `overview` |
| Seasons with episodes | appended to the details: `append_to_response=season/1,season/2,…` | the same answer as `GET /tv/{id}/season/{n}`: the season's name, overview, poster, air date and **every episode** (`id`, `episode_number`, `name`, `overview`, `air_date`, `runtime`, `still_path`, `vote_average`, `vote_count`, `episode_type` = `standard`, `finale` or `mid_season`; also each episode's `crew` and `guest_stars`, which we do not keep yet) |
| Cast and crew | `aggregate_credits` | all seasons together: every actor with their `roles` (character and episode count) and `total_episode_count`; crew with `jobs`. Better than `credits`, which is the latest season only |
| Creators | `created_by` in the details | kept as crew credits with the job `Creator` (department `Writing`) — they are the series' key makers |
| A season's cast and crew | `GET /tv/{id}/season/{n}/aggregate_credits` | the season's actors and crew with their episode counts in that season. TMDB can't append it to the series' request (no nested `append_to_response`), so it is one request per season and language, four at a time, at the import and every refresh |
| An episode's guest stars and crew | `guest_stars` and `crew` of each episode in the season's answer | already in the answer the import gets; the season's regular cast is not repeated per episode |
| Age rating | `content_ratings` | one rating per country (`US`: `TV-MA`, `RU`: `18+`), no dates |
| IMDb id | `external_ids` | `imdb_id` (and `tvdb_id`, kept for later: Plex and anime catalogs use it) |
| Videos | `videos` with `include_video_language=ru,en,null` | as for movies; one more `GET /tv/{id}/videos` for another original language |
| Posters for the picker | `GET /tv/{id}/images?include_image_language=…` | only when a user opens the poster picker, as for movies |
| Search | `GET /search/multi` (one request: movies, series and people mixed by TMDB's relevance; people are dropped); `GET /search/tv` when the user picks the "TV Series" chip | the results of `/search/tv` and the `tv` items of `/search/multi` have `name`, `original_name`, `first_air_date`, `origin_country` instead of the movie fields |

**`append_to_response` takes at most 20 items**, and every `season/N` is one of them. So one details request carries `aggregate_credits,content_ratings,external_ids,videos` and the seasons 0 (Specials) to 15; a longer series asks for the rest in requests of 20 seasons each (`/tv/{id}?append_to_response=season/16,…`). TMDB localizes names and overviews of seasons and episodes, so this is done per language (`ru`, `en`), the two languages at the same time.

**Request counts at import:** a series with up to 15 seasons and its Specials (almost all) — **2 requests** (one per language), plus one for videos in another original language. A very long one, like a 36-season animated series, — 3 per language, 6 in all. The answers of long series are big (every episode carries its guest stars): a few megabytes per language, read as a stream and not kept.

**Languages:** TMDB answers `Episode 5` / `Эпизод 5` when an episode has no name in a language. Such a placeholder counts as "no name": the name in the other language is shown instead (the same fallback as for titles: the asked language, then English, then Russian).

## Data model

The series itself is a row of `titles` with `type = 'series'`; what only series have goes into new tables, so the core and the movie code do not change (roadmap: "added with that type, without changing the core").

**`titles` (existing columns, reused):** `original_title` ← `original_name`, `release_date` ← `first_air_date`, `year` — the first year, `runtime` — the usual episode length (`episode_run_time[0]`, else the most common episode runtime), `countries` ← `origin_country`, `companies` ← production companies, `releases` ← `content_ratings` (country → `{"certification": …}`, no date), `imdb_id`, posters, backdrops, votes, `facts_checked_at` and `videos_checked_at` as for movies. `budget`, `revenue` and `franchise_id` stay `NULL` (TMDB has no collections of series).

**New tables** (one migration):

| Table | Key | Columns | Notes |
|---|---|---|---|
| `series` | `title_id` → `titles.id` | `status` (TMDB's), `kind` (TMDB's `type`), `last_air_date`, `next_air_date` (the next episode's date, `''` = none known), `season_count`, `episode_count`, `networks` (JSON list of names), `seasons_checked_at` | one row per series; what the page's facts and the refresh need |
| `seasons` | `id`; unique (`title_id`, `number`) | `number` (0 = Specials), `tmdb_id`, `air_date`, `episode_count`, `vote_average` | |
| `season_texts` | (`season_id`, `lang`) | `name`, `overview`, `poster_path` | TMDB picks a season poster per language |
| `episodes` | `id`; unique (`title_id`, `season_number`, `number`); unique `tmdb_id` | `title_id`, `season_number`, `number`, `tmdb_id`, `air_date`, `runtime`, `still_path`, `vote_average`, `vote_count`, `kind` (`standard`, `finale`, `mid_season`) | |
| `episode_texts` | (`episode_id`, `lang`) | `name`, `overview` | placeholder names are stored as `''` |
| `episode_watches` | (`account_id`, `episode_id`) | `watched_at` | **private** like `library_entries`; deleting the account deletes them |

- **Episodes keep their row id when a series is refreshed:** the refresh upserts by TMDB's episode id, so a watched mark survives renumbering and moves between seasons. An episode TMDB no longer has is deleted, with its marks.
- **Credits** use the existing `credits` table: cast from `aggregate_credits` with the character of the role with most episodes (several characters joined with " / "), crew with one row per job, plus the creators. A new nullable column `credits.episodes` holds the episode count ("62 episodes"); movies leave it `NULL`.
- **Videos** use `title_videos`, **MDBList ratings** `title_ratings` (MDBList knows shows by TMDB id, `media_type=show`), **poster choices** `poster_choices`, the **search index** `titles_fts` (the series' names and its creators' names) — all unchanged.
- **Public ids:** a new kind `tmdb/series` in `internal/publicid` (TMDB's movie and TV ids are separate number ranges). Seasons and episodes have no public id: they are addressed by their numbers inside the series (`/series/{id}/seasons/2`).
- **Images:** season posters and episode stills (16:9) go through the image cache like posters, downloaded the first time a page shows them.

### What is stored when

- **First open (import):** everything above — details, all seasons with all episodes, credits, videos, age ratings, IMDb id — in one transaction. The ratings job is nudged as for movies.
- **Background refresh**: the catalog refresh of movies and series ([catalog-refresh.md](catalog-refresh.md)). A series that ended or was canceled is refreshed monthly, even right after its last episode; one on the air (an episode in the last 30 days or the next one within 30 days) daily; any other (between seasons, announced, in production) weekly. It is always fetched **in full**, every season: up to 15 seasons and the Specials that is one request per language anyway, so fetching only the seasons that can change would save almost nothing.

## Lists, statuses and progress

**Statuses** are per type (`catalog.MovieStatuses` today). A series has five:

| Status | Meaning |
|---|---|
| `planning` | want to watch |
| `watching` | watching now (new) |
| `paused` | started, on hold (new) |
| `completed` | watched all of it |
| `dropped` | stopped, not coming back |

`library_entries.status` gets the two new values with a migration (the table is rebuilt for the new `CHECK`); the server still allows only a type's own statuses (a movie can't be `watching`). The two new statuses need two new color tokens (`status-watch`, `status-pause`) in DESIGN.md.

**Progress** is per episode (`episode_watches`), and drives the status, so a user mostly just ticks episodes:

- ticking an episode of a series that is not in the library adds it as `watching`; of a `planning`, `paused` or `dropped` one moves it to `watching`;
- the status **never becomes `completed` by itself.** When **every known regular episode** of an **ended or canceled** series has aired and is ticked (any way: the next-episode tick, an episode, a season, "watched up to here"), the answer carries `allWatched` and the web shows a toast, *All episodes watched. Mark <title> as Watched?*, with **Mark watched** (sets `completed`) and, after the next-episode tick, **Undo** (takes back the tick only; elsewhere unticking does that). Ignored, the status stays `watching`. A known future episode, or a series still airing, gives no offer; a series still airing shows **"Up to date"** until a new episode airs;
- unticking never changes the status either: when it leaves a **`completed`** series with an aired episode unticked (any way: an episode, a season, Undo), the answer carries `notAllWatched` and the web shows a toast, *Not all episodes are watched now. Mark <title> as Watching?*, with **Mark watching** (sets `watching`; the series is back on Home). Ignored, it stays `completed`; the user can always set any status by hand;
- **Specials (season 0) don't count** toward progress or "completed", but can be ticked.

Quick actions: tick one episode, **tick a whole season**, **"watched up to here"** (every earlier episode too), and **"Mark next watched"** on the series page and in My series. **Up next** is the first unwatched aired regular episode by season and number (Specials left out), so an episode skipped earlier comes up before the later ones.

**Rating:** one rating for the series (half stars, as for movies; not while `planning`). Season and episode ratings are not in the first version (an open question below).

## API sketch

Every answer is read from the database; only `GET /api/series/{id}` may import (first open), like `GET /api/movies/{id}`.

| Endpoint | What |
|---|---|
| `GET /api/series/{id}` | the series for its page: the movie answer's fields that apply (texts, genres, posters, votes, ratings, cast, makers, trailer, videoCount, imdbId, entry) plus `status`, `kind`, `firstAirDate`, `lastAirDate`, `nextEpisode`, `networks`, `seasonCount`, `episodeCount`, `seasons` (number, name, poster, air date, episode count, the user's watched count) and the user's `progress` (`watched`, `aired`, `upNext`) |
| `GET /api/series/{id}/seasons/{n}` | one season with its episodes and the user's `watched` flag (and date) on each |
| `GET /api/series/{id}/credits`, `GET /api/series/{id}/videos` | as for movies; cast with episode counts |
| `PUT` / `DELETE /api/series/{id}/seasons/{n}/episodes/{e}/watched` | tick / untick one episode; answers with the new progress and entry (the status may change, see above) |
| `PUT` / `DELETE /api/series/{id}/seasons/{n}/watched` | tick / untick a whole season |
| `POST /api/series/{id}/watched-up-to` `{"season": 2, "episode": 5}` | tick every regular episode up to this one |
| `POST /api/library`, `PATCH`, `DELETE`, restore | unchanged, they take a series id as well; the status is checked against the title's type |
| `GET /api/library?type=series` | the library of one type (`movie` when missing, so current clients don't change); series items carry their progress and up next |
| `GET /api/search`, `GET /api/search/tmdb` | results of both types, each with `type`; `GET /api/search/tmdb?type=series` searches series only |
| `GET /api/admin/catalog?type=series` | the administrator's catalog of one type |

Until the series screens exist, the movie endpoints (`/api/movies/{id}`, the library, search, the admin catalog) keep answering with movies only, so the current web app never meets a series.

## Screens

The approved movie page is the model: the same hero, rail and action bar, so a series feels like the same app. The prototype shows them at the three size classes.

- **Series page** (`/series/:id`): the full-width hero with the poster on the page's columns; the title; meta: years (`2008–2013`, or `2019–` while airing) · age rating · seasons · network; genres; **Watch the trailer**. The left rail (expanded): **Mine** — status, my rating, a progress bar (`34 of 62 episodes`), **Up next** with "Mark watched", added and remove; **Ratings**; **Facts** — status (`Ended`, `Returning — next episode Jan 12`), first and last aired, created by, networks, countries, language, episode length, studios. The main column: overview, **Seasons** (a row of season poster cards with the user's progress on each), Cast & crew (with episode counts), More videos.
- **Season view** (`/series/:id/seasons/:n`): a header with the season poster, name, year, episode count and progress, "Mark season watched"; season tabs to switch; the **episode list** — still (16:9), number and name, air date and runtime, two lines of overview, a large tick button; future episodes are muted with their air date; a menu per episode with "Watched up to here". An episode opens its **page** (`/series/:id/seasons/:n/episodes/:e`; it replaced the first version's sheet): the still, full overview, date, runtime and TMDB rating, Mine with its tick, its people, and the previous and the next episode (across the regular seasons, Specials among themselves). The page reads the series and the season it already has (`GET /api/series/{id}`, `/seasons/{n}`; at a season's first or last episode also the neighbouring season) and the episode's people, so no new endpoint.
- **Phone action bar:** status · **next episode tick** (`✓ S2 E5`) · trailer.
- **TV Series in the Library** (`/series`): the "Soon" item comes alive; a poster grid like My movies with the five status filters (`Watching` first), each card with the progress (`S2 E5 next · 12 left`) and a quick tick for the next episode.
- **Search:** movies and series together, a small "Series" label on series cards; a result opens the title's page; the type chips under the search (planned in DESIGN.md) narrow to one type.
- **Person page (built):** series in the filmography with the character and episode count (TMDB's `combined_credits`; the snapshot has a type per item), and for an actor of a series in the catalog the number of its seasons they are in.
- **A season's and an episode's people (built):** the season view has its own Cast & crew with a full list (`/series/:id/seasons/:n/credits`); an episode's page shows who directed and wrote it and its Cast & crew — the guest stars, then the season's regular cast — with a full list (`/series/:id/seasons/:n/episodes/:e/credits`; [people.md](people.md)).
- **Administration → Catalog → TV Series:** the catalog table of series.

## Pull requests

One part each, in this order. Every part has its tests (API tests with the fake TMDB; UI tests for every screen) and updates the docs and the spec.

1. **This plan** and the prototype.
2. **Series in the catalog (API):** the TMDB TV client and fake, the `series`, `seasons`, `episodes` tables, the import on first open, `GET /api/series/{id}`, `/seasons/{n}`, `/credits`, `/videos`; the movie endpoints stay movies only. No UI.
3. **Series in the library (API):** the statuses `watching` and `paused`, adding a series to the library, `episode_watches` and the tick endpoints with the status rules, progress and up next, `GET /api/library?type=series`.
4. **The series screens (web)** as approved in the prototype: the series page with its action bar, the season view, and My series behind the TV Series item.
5. **Search with both types and the admin catalog (web + the API parts they need).**
6. **Fresh data:** the background refresh of series (and with it the movie refresh from the roadmap), MDBList ratings for series.
7. **People and assistants:** series in a person's filmography; the MCP tools learn series.

## Open questions (with the default taken)

1. **Anime.** *Decided (2026-12-03):* anime is a category of a movie or a series, not a type: an anime series sits in TV Series and is found with the category filter ([title-categories.md](title-categories.md)). Anime catalogs, with their own numbering, come later as one more source of data.
2. **Ratings of seasons and episodes.** *Default:* only the series is rated in the first version; per-season ratings can come later without changing what is stored now.
3. **Automatic statuses** (ticking moves to `watching`). *Decided (2026-12-11):* `completed` is never automatic; after the last episode of an ended series the user is offered it (above). A user can still set any status by hand.
4. **Specials** (season 0). *Default:* shown last, can be ticked, don't count toward progress or "completed".
5. **Rewatches and watch dates.** *Default:* one mark per episode now (`watched_at` is kept); rewatches come with the roadmap's "watch dates and rewatches" step.
6. **Search over TMDB:** one `/search/multi` request for mixed results. *Default:* yes; a chosen type chip uses `/search/movie` or `/search/tv`.
7. **First open of a very long series** waits for 3 requests per language (a few seconds). *Default:* accepted, as the one allowed wait; to be measured on a real key before building further.
