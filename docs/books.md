# Books

> **Status: in progress.** Built: the server and the API, the background refresh of books and the MCP tools, and the web app (this file's three pull requests). Next: Android on the same API.

A **book** is a title type beside movies and series. It is a **work** on [Open Library](https://openlibrary.org) — the book as written, not one of its editions: a user marks *The Shining*, not a 2012 paperback of it. Each pull request that builds a part updates this file and moves what it built into [database.md](database.md), [development.md](development.md) and `api/openapi.yaml`.

## Principles

- **One source: Open Library.** It needs no key. Works, authors, covers and the search come from it; nothing else is asked about a book.
- **The work only, no editions.** Nothing about editions (ISBN, publishers, pages, translations) is stored. Nothing closes that path either: an edition would be a table of its own pointing at the book's row.
- **No reading progress.** A book in the library has a status and a rating (half stars), like a movie.
- **Pages never wait on Open Library**, except the first open of a book or an author the catalog doesn't have yet, like a movie's first open. Every later open reads the database.
- **An author is a person** — the same entity as the people of movies and series, with one page. An author and a person from TMDB are **tied only by the same Wikidata or IMDb id, never by name**: two pages for one person are better than one page for two.
- **Open Library's limits are respected.** It asks clients that send no contact e-mail for one request a second; every request of the server to its API waits its turn on one limiter (a burst of three, so a book's import goes at once). Covers and photos come from its cover service, once each, through the image cache. The server introduces itself as `Framepage/<version> (+https://github.com/selfhostery/framepage)` and sends no administrator's e-mail.

## What a book has

| Field | From Open Library |
|---|---|
| Title | the work's `title` (English as Open Library has it; there are no translations) |
| Year | `first_publish_year` of the search index (`search.json?q=key:"/works/OL…W"`): the work's own dates are often an edition's |
| Cover | the search index's `cover_i`, else the work's first cover; stored as `/olcover-<id>.jpg` |
| Description | the work's `description` (a string or `{value}`), without the editors' tail below a `----------` rule (links to collections) |
| Subjects | the work's `subjects` as given; the page shows at most ten: without marks of records and lists (`nyt:…`, BISAC's `FICTION / Horror`, lists with commas, "Accessible book", "Protected DAISY", "In library", …), without repeats (`catalog.ShownSubjects`) |
| Authors | the work's authors in its order (at most ten), each a person |
| Category | from the subjects, see below |

A work Open Library merged into another (`/type/redirect`) is saved as that one: its old id opens the book under the new one.

## Statuses

A book has the series' five statuses with the same codes, named for reading by the clients: `planning` *Want to read*, `watching` *Reading*, `paused` *Paused*, `completed` *Read*, `dropped` *Dropped*. One set of codes keeps the API, the filters and the counts the same for every type; the names are the clients'.

## Categories

Books have their own set ([title-categories.md](title-categories.md)): **fiction**, **non-fiction** and **light novel**. The automatic rule reads the work's subjects (`store.BookCategories`):

1. A subject with "light novel" (or ライトノベル) → `light_novel`.
2. Otherwise a subject that marks fiction — containing "fiction" (not "non-fiction"), "comics", "graphic novel" or "manga", or one of "novel", "novels", "short stories", "poetry", "drama", "fairy tales" → `fiction`.
3. Otherwise → `non_fiction`.

An administrator edits them like a movie's, and a manual choice is kept.

## Authors

- **Import with a book.** A book's authors are saved with it: their name (English), Open Library id, photo and Wikidata and IMDb ids from `remote_ids`. An author whose Wikidata or IMDb id is a person's already in the catalog **is** that person (their name stays TMDB's); else a new person with only the Open Library id.
- **The author's page.** Its first open fetches the author's record (birth and death dates read from Open Library's free text, `21 September 1947` → `1947-09-21`; a bare year is dropped; the biography when the person has none from TMDB) and their books (`search.json?author=OL…A&sort=editions`, the 100 with most editions) into `person_books`. With a TMDB key, an author not tied to TMDB yet is looked up there (`/find` by Wikidata, then IMDb id): one match ties them, and the page then shows their movies and series too. No key or TMDB in trouble: the page shows the books, and the tie comes later.
- **The other way round.** The first open of a person's page from TMDB brings their Wikidata id (`external_ids`); an author already in the catalog with that id or the same IMDb id becomes the same person: the author's credits move to TMDB's row, and the author's row goes. Both public ids keep opening the person.
- **The books on the page**: Open Library's list and the catalog's books by them, newest first (no year last). A book not in the catalog is imported when opened, like a movie in a filmography.

## Search

- **The catalog's search** (`GET /api/search`, the *All* tab and the Books tab) finds the catalog's books by title and authors' names, without any outside request.
- **Open Library's search** (`GET /api/search/openlibrary`) runs only on the Books tab, on an explicit search: 20 works with their authors, year, cover and the user's entry. *All* asks TMDB only (it may offer to search Open Library).

## API

- `GET /api/books/{id}` — a book's page (imports it on the first open).
- `GET /api/search/openlibrary?q=` — Open Library's search.
- `GET /api/search?type=book` — the catalog's books, each with its authors' names (`authors`).
- `POST /api/library`, `PATCH`/`DELETE /api/library/{id}`, `GET /api/library?type=book` — the user's books (a book item has its authors' names). Books are a library type: off for a new account until turned on (`PATCH /api/me`).
- `GET /api/people/{id}` — a person's page with `books`, `openLibraryUrl` and `inLibrary` by kind (`moviesAndSeries`, `books`) (`tmdbId` is `null` for an author TMDB doesn't know); an author's Open Library id is a person id too.
- `GET /api/admin/people` — each person's `books` (catalog books they wrote) apart from `movies` (catalog movies and series).
- `GET /api/admin/catalog?type=book`, `PUT`/`DELETE /api/admin/catalog/{id}/categories` — the administrator's catalog.
- Covers and photos come from `GET /api/images/{size}/olcover-<id>.jpg` and `olphoto-<id>.jpg`: downloaded once from `FRAMEPAGE_OPENLIBRARY_COVERS_URL` (`-M` for `w92`/`w185`, `-L` for the bigger sizes; Open Library redirects to the Internet Archive, followed over HTTPS only), then served from disk.
- Errors: `book_not_found` (404), `openlibrary_rate_limited` (429), `openlibrary_unavailable` (502).

The fields are in [`api/openapi.yaml`](../api/openapi.yaml).

## Storage

`titles` with `type = 'book'` and `openlibrary_id` (its `tmdb_id` is `NULL`), `books` (the subjects), `credits` with the job `Author` (department `Writing`), `people.openlibrary_id`, `wikidata_id`, `books_at`, and `person_books`. See [database.md](database.md) (migration 39).

## Web

- **Library type.** Books is a checkbox in Settings → Library and in the first-run question (only Manga is still *Soon*); a new account has it off. With it on, the menu, the rail and the phone's bottom bar get **Books** (`/books`); with it off, `/books` offers to turn it on.
- **Statuses** are named for reading: *Want to read*, *Reading*, *Paused*, *Read*, *Dropped*.
- **Search.** A **Books** tab (only while books are on) shows the catalog's books and, when the typing pauses, Open Library's works with their authors; *All* never asks Open Library. A result opens the book page, or is added with *+ Add* as *Want to read*.
- **The book page** (`/books/:id`): the cover, title, authors (links to their pages), year, categories, subjects, the description and a link to Open Library, with the user's status, half-star rating (none while *Want to read*) and *Add to library* / *Remove* beside them. The first open waits for Open Library like a movie waits for TMDB.
- **My books** (`/books`): covers with the authors' names, filters by status and category (fiction, non-fiction, light novel) with counts, and the usual sorts. Books being read are in **Continue watching** on Home.
- **An author's page** has the author's *Books*, a link to Open Library and, only when TMDB knows them, the link to TMDB and the filmography; *In your library* has a line for movies and series and one for books (`inLibrary.moviesAndSeries`, `inLibrary.books`). On a phone the book page has the action bar of a movie's (status, *Rate* in a bottom sheet, or *Add to library*).
- **The administrator's catalog** has a **Books** section (`/catalog/books`: the list, the category filter, *Refresh from Open Library now* on each row); categories are edited on the book's page like a movie's; the People section tells how many catalog books a person wrote.

## Pull requests

1. **Server and API**: the Open Library client and its fake, the migration, import of books and authors, ties with TMDB's people, search, library, categories, people's pages, the administrator's catalog, covers. Books are left out of the catalog refresh for now.
2. **Refresh and MCP**: books in the background refresh (a book first published this year or the last again in a week, any other in a month, at Open Library's pace); MCP tools for books on par with movies (`search_books`, `get_book`, `list_my_books`, `update_my_book`; `add_to_library` and `remove_from_library` take book ids; the book tools are offered only when the user's library holds books).
3. **Web** (this one): the Books tab in search, the book page, My books with filters and sorting, reading books in Continue watching on Home, books on a person's page, books in the administrator's catalog.
