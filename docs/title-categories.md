# Categories of titles — the plan

> **Status: built** (all three parts below; later renamed from *kinds* to *categories*, see [the end](#renamed-from-kinds)). How Framepage tells live action, animation, anime and documentaries apart, for movies and series alike: what is stored, the automatic rule, the API, the screens and the order of the pull requests. Each pull request that builds a part updates this file (and moves what it built into the matching docs: [database.md](database.md), [development.md](development.md), `api/openapi.yaml`).

## What a category is

- A **category** says what sort of title it is within its type ([GLOSSARY.md](../GLOSSARY.md)). **Each title type has its own set of categories**; movies and series share one, *what sort of picture* they are: **live action**, **animation**, **anime** or **documentary**. Books have **fiction**, **non-fiction** and **light novel** (`fiction`, `non_fiction`, `light_novel`), set by a rule over their Open Library subjects ([books.md](books.md#categories)); manga have **manga**, **manhwa**, **manhua**, **manfra** and **OEL manga** (`manga`, `manhwa`, `manhua`, `manfra`, `oel_manga`), set by their country of origin on AniList ([manga.md](manga.md#categories)) (in the code, `store.CategoriesOf` gives a type's set). It is a separate axis: not a **type** (`movie`, `series` — what the title *is* and which data it has: seasons, episodes) and not a **genre** (TMDB's list, in each language, as TMDB gives it).
- A title has **one or more** categories. Most have one; a few have two: *Waltz with Bashir* is animation and documentary, *Who Framed Roger Rabbit* live action and animation, *The Animatrix* animation and anime.
- The categories of movies and series are a fixed list, stored as codes:

  | Code | English | Russian |
  |---|---|---|
  | `live_action` | Live action | Игровое |
  | `animation` | Animation | Мультфильм |
  | `anime` | Anime | Аниме |
  | `documentary` | Documentary | Документальное |

  Recorded stage performances (concerts, theatre) are not a category for now.
- **Anime is a category, not a type.** An anime movie is a movie of the category `anime`, an anime series a series of the category `anime`; they live in My movies and My series with the rest and are found with the category filter. Anime catalogs (their own numbering of seasons and episodes, their own ids) come later as one more **source of data** for the same types, not as a type of their own. This replaces the earlier plan of a type `anime` ([roadmap](roadmap.md), [tv-series.md](tv-series.md)).

## The automatic rule

This section is the rule of movies and series; books have theirs in [books.md](books.md#categories), manga in [manga.md](manga.md#categories). Every title gets its categories from data it already has, so nothing is asked of TMDB: the **English genre names** (`title_texts` of `en`; TMDB's names are the same for movies and TV: `Animation`, `Documentary`) and the **original language** (`titles.original_language`).

1. The genre **Animation** and the original language **Japanese** (`ja`) → `anime`.
2. Otherwise the genre **Animation** → `animation`.
3. The genre **Documentary** → `documentary` (added to either of the above).
4. None of these → `live_action`.

| Title | Genres (English) | Language | Categories |
|---|---|---|---|
| Inception | Action, Science Fiction | `en` | live action |
| Aladdin (1992) | Animation, Family, … | `en` | animation |
| Spirited Away | Animation, Family, Fantasy | `ja` | anime |
| Waltz with Bashir | Animation, Documentary, … | `he` | animation, documentary |
| Planet Earth | Documentary | `en` | documentary |
| Attack on Titan | Animation, … | `ja` | anime |

- **Why the language and not the country:** both are stored, but the country lists of co-productions are long (a Japanese–French film lists both) and a series' `origin_country` and a movie's production countries mean different things; the original language is one value with the same meaning for both types. A Japanese-language animation made elsewhere is rare enough for the manual edit.
- **The rule never puts `anime` and `animation` together, nor `live_action` with anything.** Mixed cases (*Roger Rabbit*, *The Animatrix*) are set by an administrator.
- **When it runs:** at import (the first open of a movie or a series) and every time the title's data comes from TMDB again (a refresh), in the same transaction as the title, so a title is never without categories.
- **The titles already in the catalog** get their categories from the migration that adds them, by the same rule over the data they have; no request to TMDB.

## The administrator's edit

- An **administrator** can set a title's categories by hand on its page: any non-empty set of the four.
- A title whose categories were set by hand **keeps them**: imports and refreshes no longer touch them (the rule is not applied to it any more).
- **Back to automatic:** the administrator can drop the manual choice; the rule is applied again at once, from the stored data (no TMDB request).
- Users who are not administrators see the categories, never the control; the server refuses the change from them (rule 3 of `AGENTS.md`).

## Data model

In the database (`internal/store/migrations/0001_base.sql`, described in [Database](database.md)):

| Table / column | What |
|---|---|
| `title_categories` (`title_id` → `titles.id` `ON DELETE CASCADE`, `category`) | one row per title and category; primary key (`title_id`, `category`); `category` is checked against the four codes; an index on (`category`, `title_id`) for the filters |
| `titles.categories_set_at` | `NULL` = the categories follow the rule; a time = an administrator set them then, and the rule leaves them alone |

When the categories were added, a migration filled `title_categories` for every title already in the catalog with the rule above (in SQL, over `title_texts.genres` of `en` and `original_language`); since v0.4.0 the migrations start from `0001_base.sql`, and every title gets its categories when it is saved.

The series' existing `series.kind` (TMDB's type: *Scripted*, *Documentary*, *Reality*…) stays what it is and is not used by the rule; the genre is the signal TMDB keeps for movies and series alike.

## API sketch

| Endpoint | What changes |
|---|---|
| `GET /api/movies/{id}`, `GET /api/series/{id}` | a new field `categories`: the codes in the fixed order (`["animation", "documentary"]`) and `categoriesManual` (true when an administrator set them by hand) |
| `GET /api/library?type=…&category=…` | a new filter `category` (one code; missing = all). Every item carries `categories`. `counts` (by status) count the titles of the chosen category; a new `categoryCounts` (`all` and one per category) counts the whole list of the type, whatever the status and category filters — so a category with nothing in it can show `0`, and an empty category doesn't look like an empty list |
| `GET /api/admin/catalog?type=…&category=…` | the same filter; every item carries `categories`; `total` counts the filtered rows |
| `PUT /api/admin/catalog/{id}/categories` `{"categories": ["live_action", "animation"]}` | administrators only: set the categories of a movie or a series by hand (1 to 4 distinct codes, else 422 `validation_failed` on `categories`); answers with `{"categories": […], "categoriesManual": true}` |
| `DELETE /api/admin/catalog/{id}/categories` | administrators only: back to automatic; answers with the categories the rule gives and `"categoriesManual": false` |

The search (`/api/search/sections`) doesn't change: the categories are not needed there.

## Screens

The screens follow [DESIGN.md](../DESIGN.md) and the existing filters; the owner decided them without a separate prototype.

- **My movies** (`/movies`) and **My series** (`/series`): a **category filter** above the status filter: a segmented control **All · Live action · Animation · Anime · Documentary**, one choice at a time, kept in the address (`?category=anime`) like the status and the sort. The status chips then count within the category. A category the user has nothing of stays in the control (with the count `0` in its label for screen readers); the grid says the category is empty.
- **Movie and series page:** the categories as small labels in the hero, before the genres (`Animation · Documentary`, then the genres), so a page says at once what it is. A title that is only *live action* shows no label — it is the ordinary case and would only add noise.
- **The edit (administrators only):** a small "Edit categories" button next to the labels (a pencil) opens a popover (a sheet on compact) with the four categories as checkboxes, **Save**, and "Back to automatic" when the categories were set by hand; a note under the labels says "Set by hand" to the administrator.
- **Administration → Catalog → Movies / TV Series:** the same segmented category filter above the table, with the search; each row shows its categories (but live action) as small labels.

## Pull requests

One part each, in this order. Every part has its tests and updates the docs and the spec.

1. **This plan.**
2. **Categories in the catalog (API):** `title_categories` and `titles.categories_set_at`, the rule at import and refresh, the migration that fills the existing titles, `categories` in the answers (movie, series, list items, catalog items), the `category` filter of the library and the administrator's catalog, `categoryCounts`, the administrator's `PUT`/`DELETE` of categories. Fake TMDB titles for each case (animation, anime, documentary, animated documentary). No UI.
3. **The screens (web):** the filter in My movies, My series and the administrator's catalog, the labels on the movie and series pages, the administrator's edit; English and Russian; UI tests.

## Open questions (with the default taken)

1. **Anime by language or by country.** *Default:* the original language `ja` (above). The manual edit covers the rest.
2. **Labels for live action.** *Default:* not shown on the page (the ordinary case); still a choice in the filter and in the edit.
3. **Categories in the search and in the AI assistants' tools.** *Default:* not now; the API carries `categories` where the screens need them, the MCP tools can learn them later.
4. **A series' TMDB type `Documentary` without the genre.** *Default:* not used; the genre alone decides, the edit covers the rest.
5. **The "Anime" item in the navigation** (listed as "Soon" since the navigation was designed, when anime was meant to be a type). *Decided:* removed (2026-12-04): anime is found in Movies and TV Series with the category filter.

## Renamed from kinds

Categories were first called **kinds**; they were renamed everywhere before the first release (`0032_title_categories.sql`).
