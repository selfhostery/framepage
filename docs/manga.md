# Manga

> **Status: built.** The server and the API, the background refresh of manga and the MCP tools, the web app and the Android app ([android.md](android.md)).

A **manga** is a title type beside movies, series and books: a manga, a manhwa, a manhua and the like, from [AniList](https://anilist.co). Each pull request that builds a part updates this file and moves what it built into [database.md](database.md), [development.md](development.md) and `api/openapi.yaml`.

## Principles

- **One source: AniList** (its GraphQL API, no key). Manga, their makers, covers and the search come from it.
- **Manga and one-shots only.** AniList's formats `MANGA` and `ONE_SHOT`; a light novel (`NOVEL`) is a book, and its id is not a manga's (404).
- **No reading progress.** A manga in the library has a status and a rating (half stars), like a book. Chapters, volumes and whether it is still coming out are facts on its page.
- **Pages never wait on AniList**, except the first open of a manga or a person the catalog doesn't have yet. Every later open reads the database.
- **A maker is a person**: the author and the artist are the same entity as the people of movies and books, with one page. AniList gives its people no other ids (no Wikidata, no IMDb), so a person from AniList is **never tied** to one of TMDB or Open Library, and never by name: two pages for one person are better than one page for two.
- **No restrictions on adult content**: no filters, no switches.
- **AniList's limits are respected.** It allows 90 requests a minute, 30 while it runs degraded (as now); every request of the server waits its turn on one limiter (one every two seconds, a burst of three, so a search and a first open go at once). A 429 stops every request for as long as its `Retry-After` says. A user goes first: the background refresh only takes the turns nobody else needs. Covers and photos come from AniList's image server, once each, through the image cache. The server introduces itself as `Framepage/<version> (+https://github.com/selfhostery/framepage)`.

## What a manga has

| Field | From AniList |
|---|---|
| Title | the English title, else the romaji, else the original (`title.english`, `romaji`, `native`); all three are kept and shown |
| Original title | the original (`native`), else the romaji |
| Years | `startDate` (the whole date when AniList has it) and the year of `endDate` |
| Chapters, volumes | `chapters`, `volumes` (none while it is coming out, usually) |
| Publication | `status`: finished, releasing, not yet released, cancelled, hiatus |
| Format | manga or one-shot |
| Cover | `coverImage.extraLarge`, stored as `/alcover-<file>` (AniList's placeholder is no cover) |
| Description | `description` as plain text: line breaks kept, HTML tags and `~!spoilers!~` dropped (`catalog.CleanAniListText`) |
| Genres | `genres` |
| Tags | `tags` without spoilers, the best fitting first, at most ten |
| Makers | `staff` with the roles below |
| Country | `countryOfOrigin`, which gives the category |

## Makers

AniList's roles become three jobs (`catalog.MangaJob`): *Story & Art*; *Story* (also *Original Story* and *Original Creator*); *Art*. A person with both Story and Art is *Story & Art*. Other roles (assistants, translators, letterers) are not makers of the manga and are left out. A maker is saved with the manga (name, photo); their page's first open fetches the rest (birth and death dates when AniList has them whole, the biography as plain text) and their manga, with the person's role on each, into `person_manga`. A manga on the page that is not in the catalog is imported when opened.

## Statuses

A manga has the series' five statuses with the same codes, named for reading by the clients as a book's are: `planning` *Want to read*, `watching` *Reading*, `paused` *Paused*, `completed` *Read*, `dropped` *Dropped*.

## Categories

Manga have their own set ([title-categories.md](title-categories.md)), from AniList's country of origin (`store.MangaCategories`): JP → **manga**, KR → **manhwa**, CN and TW → **manhua**, FR → **manfra**, any other → **OEL manga**. An administrator edits them like a movie's, and a manual choice is kept.

## Search

- **A manga is found by its titles** (English, romaji, original), never by its makers' names: a name finds the person.
- **`GET /api/search/manga`** gives the catalog's manga with AniList's (one request: 20 manga and one-shots and 20 people, ranked by the match and then by AniList's popularity) and the people of the same answer who made manga and whose name matches. A client asks it once per phrase, after a pause in the typing, and adds what it brings below what is shown. In `GET /api/search/sections` manga come from the catalog only.

## Refresh

Manga are in the background refresh ([catalog-refresh.md](catalog-refresh.md)): one still coming out, on a break or not out yet again in a week, any other in a month, at AniList's pace. AniList's trouble stops only the manga of a round.

## API

- `GET /api/manga/{id}` — a manga's page (imports it on the first open).
- `GET /api/search/manga?q=` — the manga with AniList's, and the people who match.
- `GET /api/search/sections?type=manga` — the catalog's manga, each with its makers' names (`authors`).
- `POST /api/library`, `PATCH`/`DELETE /api/library/{id}`, `GET /api/library?type=manga` — the user's manga (an item has its makers' names). Manga is a library type: off for a new account until turned on (`PATCH /api/me`).
- `GET /api/people/{id}` — a person's page with `manga` (each with the person's `role`), `anilistUrl` and `inLibrary.manga`; an AniList person id is a person id too.
- `GET /api/admin/people` — each person's `manga` apart from `movies` and `books`.
- `GET /api/admin/catalog?type=manga`, `PUT`/`DELETE /api/admin/catalog/{id}/categories`, `POST /api/admin/catalog/{id}/refresh` — the administrator's catalog.
- Covers and photos: `GET /api/images/{size}/alcover-<file>` and `alstaff-<file>`, downloaded once from `FRAMEPAGE_ANILIST_IMAGES_URL` (the medium cover for `w92`/`w185`, the large one for the bigger sizes), then served from disk.
- Errors: `manga_not_found` (404), `anilist_rate_limited` (429), `anilist_unavailable` (502).
- MCP: `search_manga`, `get_manga`, `list_my_manga`, `update_my_manga`; `add_to_library` and `remove_from_library` take manga ids; offered only when the user's library holds manga ([mcp.md](mcp.md)).

The fields are in [`api/openapi.yaml`](../api/openapi.yaml).

## Storage

`titles` with `type = 'manga'` and `anilist_id`, `manga` (format, publication, chapters, volumes, the three titles, genres, tags, popularity), `credits` with the jobs *Story*, *Art*, *Story & Art*, `people.anilist_id`, `manga_at`, and `person_manga`. See [database.md](database.md) (migration 41).

## Web

- **Library type.** Manga is a checkbox in Settings → Library and in the first-run question; a new account has it off. With it on, the menu, the rail and the phone's bottom bar get **Manga** (`/manga`); with it off, `/manga` offers to turn it on.
- **Statuses** are named for reading, as a book's: *Want to read*, *Reading*, *Paused*, *Read*, *Dropped*.
- **Search.** A **Manga** tab (All · Movies · Series · Books · Manga · People) shows the catalog's manga and, when the typing pauses, AniList's with their makers; All shows them in its Manga section and People adds the makers. A phrase asks `GET /api/search/manga` once, whichever of these tabs is open. A manga row shows its makers and year; *+ Add* adds it as *Want to read*. A person known only from manga reads **Mangaka**.
- **The manga page** (`/manga/:id`): the cover, the title and the original one (the romaji as a third line when it is neither), the makers as links with their jobs in words (*Story*, *Art*, *Story & Art*), the years (`1999–2023`; `1999–` while it is coming out; one year for a one-shot or when the end is unknown), the facts (one-shot, chapters, volumes, the publication in words), the categories, the genres and the tags as chips, the description and a link to AniList, with the user's status, half-star rating (none while *Want to read*) and *Add to library* / *Remove* beside them; on a phone, the action bar of a book's. The first open waits for AniList.
- **My manga** (`/manga`): covers with the makers' names, filters by status and by category (manga, manhwa, manhua, manfra, OEL manga) with counts, and the usual sorts. Manga being read are in **Continue watching** on Home.
- **A maker's page** has the person's *Manga* with the role on each, a link to AniList and, only when TMDB knows them, the link to TMDB and the filmography; *In your library* has a line of its own for manga (`inLibrary.manga`).
- **The administrator's catalog** has a **Manga** section (`/catalog/manga`: the list, the category filter, *Refresh from AniList now* on each row); categories are edited on the manga's page like a movie's; the People section tells how many catalog manga a person made. The refresh panel names AniList's trouble (`anilist_rate_limited`, `anilist_unavailable`).

## Android

As on the web, with the Android app's own screens ([android.md](android.md)):

- **Library type.** Manga is a checkbox in Settings → Library and in the first-run question; a new account has it off. With it on, the menu's drawer, the Library's section sheet and the Home's buttons get **Manga**; the administrator's Catalog has **Manga** with its count (nothing is *Soon* any more).
- **Search.** The chips are All · Movies · Series · Books · Manga · People; the catalog's manga come in the sections and as the top result, and AniList's `GET /api/search/manga` is asked again each time the phrase or the tab changes on All, Manga and People, after a pause of 700 ms, and merged below what is shown (`mergeLate`). A manga's row shows its makers and the year; *Add* opens the status sheet and saves the status chosen there; a person known only from manga reads **Mangaka**.
- **The manga page** with the makers and their jobs, the years, the facts (one-shot, chapters, volumes, the publication in words), the categories, the genres and the tags, Mine as a book's, About and **AniList ↗**; the first open of a manga the catalog doesn't have waits for the import and says so.
- **My manga**: covers with the makers, the status and category filters with counts, the sorts. Manga being read are in **Continue watching** on Home.
- **A maker's page** has the *Manga* with the role on each, **AniList ↗**, and a line for manga in *In your library*; no link to TMDB for a person known only from AniList.
- **The administrator's Catalog → Manga** (the list, the category filter, *Refresh from AniList now*, the makers' counts in People) and the refresh panel naming AniList's trouble.

## Pull requests

1. **Server, API and MCP**: the AniList client and its fake, the migration, import of manga and their makers, search, library, categories, people's pages, the administrator's catalog, covers, the background refresh, the MCP tools.
2. **Web**: the Manga tab in search, the manga page, My manga with filters and sorting, manga being read in Continue watching on Home, Manga in Settings → Library, manga on a person's page, manga in the administrator's catalog.
3. **Android** (this one): the same in the app: the library type, search with the Manga chip and AniList, the manga page, My manga, Home's Manga block, the maker's page, the administrator's Catalog → Manga.
