# Database

Framepage keeps everything in one SQLite file, `framepage.db` in the data folder (see [Development](development.md#database) for WAL mode, the driver and how migrations run). This page describes what is inside: every table, its columns and how the tables are linked. It is updated together with every migration.

## Diagram

```mermaid
erDiagram
    accounts ||--o{ sessions : "signs in as"
    accounts ||--|{ account_library_types : "library holds"
    accounts ||--o{ access_tokens : "creates"
    accounts ||--o| password_resets : "may reset with"
    accounts ||--o{ library_entries : "keeps in the library"
    accounts ||--o{ media_server_accounts : "links"
    media_server_accounts ||--o{ media_server_access : "opens"
    media_servers ||--o{ media_server_access : "is opened by"
    media_server_accounts |o--o{ media_servers : "owns"
    media_servers ||--o{ media_libraries : "has"
    media_server_access ||--o{ media_library_access : "with"
    media_libraries ||--o{ media_library_access : "opened through"
    media_server_access ||--o{ media_library_choices : "chooses"
    accounts ||--o{ media_item_ignores : "ignores"
    media_server_items ||--o{ media_item_ignores : "is ignored"
    media_libraries ||--o{ media_server_items : "holds"
    media_server_items |o--o{ media_server_items : "series of"
    media_server_accounts ||--o{ media_server_item_states : "did"
    media_server_items ||--o{ media_server_item_states : "done with"
    accounts ||--o{ watch_events : "watched"
    media_servers |o--o{ watch_events : "played on"
    accounts ||--o{ library_removals : "removed"
    titles ||--o{ library_removals : "was removed"
    accounts ||--o{ media_suggestions : "decides"
    titles ||--o{ media_suggestions : "is suggested"
    media_servers |o--o{ media_suggestions : "suggested from"
    accounts ||--o{ notifications : "is told"
    accounts ||--o{ poster_choices : "picks posters"
    accounts ||--o{ episode_watches : "watched"
    episodes ||--o{ episode_watches : "is watched in"
    titles ||--o{ poster_choices : "has own posters"
    titles ||--o{ library_entries : "is in the library of"
    titles ||--o{ title_texts : "has texts in"
    titles ||--|{ title_categories : "is of categories"
    titles ||--|| titles_fts : "is searched by"
    titles ||--o{ title_ratings : "is rated by"
    titles ||--o{ credits : "has"
    titles ||--o{ title_videos : "has videos"
    titles ||--o| series : "is a series with"
    titles ||--o| books : "is a book with"
    people ||--o| person_books : "wrote"
    titles ||--o| manga : "is a manga with"
    people ||--o| person_manga : "made"
    titles ||--o{ seasons : "has"
    titles ||--o{ episodes : "has"
    seasons ||--o{ season_texts : "has texts in"
    episodes ||--o{ episode_texts : "has texts in"
    seasons ||--o{ credits : "has its own"
    episodes ||--o{ credits : "has its own"
    people ||--o{ credits : "appears in"
    people ||--o{ person_texts : "has names in"
    people ||--|| people_fts : "is searched by"
    people ||--o{ person_filmography : "has titles in"
    franchises ||--o{ titles : "groups"
    franchises ||--o{ franchise_texts : "has texts in"
    credits ||--o{ credit_texts : "has characters in"

    accounts {
        INTEGER id PK
        TEXT email UK "lower-case"
        TEXT display_name "'' = not set"
        TEXT password_hash "argon2id"
        TEXT role "admin | user"
        TEXT locale "ru | en | de | NULL = not chosen"
        TEXT theme "system | light | dark"
        INTEGER admin_view "0 | 1"
        TEXT created_at
        TEXT last_sign_in_at "NULL = none recorded"
        TEXT blocked_at "NULL = not blocked"
        INTEGER library_types_chosen "0 | 1"
    }
    account_library_types {
        INTEGER account_id PK,FK
        TEXT type PK "movie | series | book"
    }
    password_resets {
        INTEGER account_id PK,FK
        TEXT token_hash UK "SHA-256 of the token"
        TEXT created_at
        TEXT expires_at
    }
    sessions {
        TEXT id PK "SHA-256 of the cookie token or the app's key"
        INTEGER account_id FK
        TEXT created_at
        TEXT expires_at
        TEXT device "an app's device; NULL for a browser"
    }
    access_tokens {
        INTEGER id PK
        INTEGER account_id FK
        TEXT name
        TEXT token_hash UK "SHA-256 of the token"
        TEXT scopes "JSON array: read, write"
        TEXT created_at
        TEXT expires_at "NULL = never"
        TEXT last_used_at "NULL = never used"
    }
    titles {
        INTEGER id PK
        TEXT public_id UK "the id addresses use"
        TEXT type "movie | series | book | manga"
        INTEGER tmdb_id UK "with type, NULL for a book or a manga"
        INTEGER openlibrary_id UK "with type, a book's work"
        INTEGER anilist_id UK "with type, a manga's"
        TEXT original_title
        TEXT original_language
        TEXT release_date "YYYY-MM-DD or empty"
        INTEGER year "NULL = unknown"
        INTEGER runtime "minutes, NULL = unknown"
        TEXT poster_path "fallback"
        TEXT backdrop_path "fallback"
        REAL vote_average "NULL = no votes"
        INTEGER vote_count
        TEXT countries "JSON array of ISO codes"
        TEXT created_at
        TEXT refreshed_at "last data from TMDB"
        TEXT imdb_id "tt..., NULL = unknown"
        TEXT ratings_fetched_at "NULL = ratings never fetched"
        INTEGER franchise_id FK "NULL = in no franchise"
        TEXT franchise_checked_at "NULL = franchise never looked up"
        INTEGER budget "USD, NULL = unknown"
        INTEGER revenue "USD, NULL = unknown"
        TEXT companies "JSON list of studio names"
        TEXT releases "JSON: country to date and age rating"
        TEXT facts_checked_at "NULL = facts never fetched"
        TEXT videos_checked_at "NULL = videos never fetched"
        TEXT categories_set_at "NULL = categories follow the rule"
        TEXT refresh_due_at "next catalog refresh"
        TEXT refresh_error "'' = last refresh worked"
        TEXT refresh_failed_at "NULL = last refresh worked"
    }
    title_categories {
        INTEGER title_id PK, FK
        TEXT category PK "live_action | animation | anime | documentary | fiction | non_fiction | light_novel"
    }
    series {
        INTEGER title_id PK, FK
        TEXT status "TMDB's: Returning Series, Ended, ..."
        TEXT kind "TMDB's type: Scripted, Miniseries, ..."
        TEXT last_air_date
        TEXT next_air_date "'' = none known"
        INTEGER season_count "regular seasons"
        INTEGER episode_count "regular episodes"
        TEXT networks "JSON list of names"
    }
    seasons {
        INTEGER id PK
        INTEGER title_id FK "unique with number"
        INTEGER number "0 = Specials"
        INTEGER tmdb_id
        TEXT air_date
        INTEGER episode_count
        REAL vote_average
    }
    season_texts {
        INTEGER season_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT name
        TEXT overview
        TEXT poster_path
    }
    episodes {
        INTEGER id PK
        INTEGER title_id FK "unique with season_number, number"
        INTEGER season_number
        INTEGER number
        INTEGER tmdb_id UK
        TEXT air_date "'' = not known yet"
        INTEGER runtime "minutes"
        TEXT still_path
        REAL vote_average
        INTEGER vote_count
        TEXT kind "standard | finale | mid_season"
    }
    episode_texts {
        INTEGER episode_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT name "'' = no name in that language"
        TEXT overview
    }
    title_videos {
        INTEGER title_id PK, FK
        TEXT key PK "YouTube video id"
        TEXT lang "ISO 639-1, empty = none"
        TEXT type "Trailer, Teaser, Clip, ..."
        TEXT name
        INTEGER official "0 or 1"
        TEXT published_at "TMDB timestamp, empty = unknown"
    }
    title_ratings {
        INTEGER title_id PK, FK
        TEXT source PK "imdb | tomatoes | popcorn | metacritic | metacriticuser"
        REAL value
        INTEGER votes "NULL = unknown"
        TEXT url "NULL = unknown"
    }
    title_texts {
        INTEGER title_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT title
        TEXT overview
        TEXT genres "JSON array"
        TEXT poster_path
        TEXT backdrop_path
    }
    titles_fts {
        INTEGER rowid "= titles.id"
        TEXT names "all titles, normalized"
    }
    people_fts {
        INTEGER rowid "= people.id"
        TEXT names "all names, normalized"
    }
    people {
        INTEGER id PK
        TEXT public_id UK "the id addresses use"
        INTEGER tmdb_id UK "NULL for an author TMDB doesn't know"
        INTEGER openlibrary_id UK "an author's, NULL for others"
        INTEGER anilist_id UK "a manga maker's, NULL for others"
        TEXT wikidata_id "ties an author to TMDB"
        TEXT profile_path "photo, empty = none"
        TEXT known_for "TMDB department"
        TEXT birthday "YYYY-MM-DD or empty"
        TEXT deathday "YYYY-MM-DD or empty"
        TEXT place_of_birth
        TEXT imdb_id
        TEXT details_at "NULL until the person's page is opened"
        TEXT books_at "NULL until an author's page is opened"
        TEXT manga_at "NULL until a manga maker's page is opened"
        TEXT created_at
    }
    books {
        INTEGER title_id PK, FK
        TEXT subjects "JSON list, Open Library's"
    }
    person_books {
        INTEGER person_id PK, FK
        TEXT items "JSON list of books"
        TEXT fetched_at
    }
    manga {
        INTEGER title_id PK, FK
        TEXT format "manga | one_shot"
        TEXT publication "finished, releasing, ..."
        INTEGER chapters
        INTEGER volumes
        TEXT title_romaji
        TEXT title_english
        TEXT title_native
        INTEGER end_year
        TEXT genres "JSON list"
        TEXT tags "JSON list"
        INTEGER popularity
    }
    person_manga {
        INTEGER person_id PK, FK
        TEXT items "JSON list of manga"
        TEXT fetched_at
    }
    person_texts {
        INTEGER person_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT name
        TEXT biography
    }
    person_filmography {
        INTEGER person_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT items "JSON list of credits"
        TEXT fetched_at
    }
    franchises {
        INTEGER id PK
        TEXT public_id UK "the id addresses use"
        INTEGER tmdb_id UK "TMDB collection"
        TEXT poster_path
        TEXT backdrop_path
        TEXT fetched_at
    }
    franchise_texts {
        INTEGER franchise_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT name
        TEXT overview
        TEXT parts "JSON list of the movies"
    }
    credits {
        INTEGER id PK
        INTEGER title_id FK
        INTEGER season_id FK "a season's own, else NULL"
        INTEGER episode_id FK "an episode's own, else NULL"
        INTEGER person_id FK
        TEXT kind "cast | crew"
        TEXT department
        TEXT job
        INTEGER position
        INTEGER episodes "series only"
    }
    credit_texts {
        INTEGER credit_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT character
    }
    library_entries {
        INTEGER account_id PK, FK
        INTEGER title_id PK, FK
        TEXT status "planning | watching | paused | completed | dropped"
        INTEGER rating "half points 1-20, NULL = none"
        TEXT added_at
        TEXT updated_at
    }
    episode_watches {
        INTEGER account_id PK, FK
        INTEGER episode_id PK, FK
        TEXT watched_at
    }
    poster_choices {
        INTEGER account_id PK, FK
        INTEGER title_id PK, FK
        TEXT lang PK "ru | en | de"
        TEXT poster_path "TMDB image path"
        TEXT updated_at
    }
    login_attempts {
        TEXT key PK "email:<address> or ip:<address>"
        INTEGER failures
        TEXT window_start
        TEXT locked_until "NULL = not locked"
    }
    media_server_accounts {
        INTEGER id PK
        TEXT kind "plex"
        TEXT external_id "plex.tv user or profile id"
        TEXT name
        INTEGER account_id FK
        TEXT linked_at
        TEXT token_sealed "encrypted"
        TEXT checked_at
        TEXT error "NULL | token_invalid"
        TEXT created_at
        TEXT synced_at
        INTEGER first_read "0 | 1"
        TEXT libraries_chosen_at "NULL = not chosen yet"
    }
    media_servers {
        INTEGER id PK
        TEXT kind "plex"
        TEXT machine_id "unique with kind"
        TEXT name
        INTEGER owner_media_server_account_id FK "NULL = owner not linked"
        TEXT last_seen_at
    }
    media_server_access {
        INTEGER server_id PK, FK
        INTEGER media_server_account_id PK, FK
        TEXT token_sealed "encrypted"
        TEXT connection "the address that answered"
        TEXT connection_type "local | remote | relay"
        TEXT checked_at
        TEXT error "NULL | unreachable | address_not_allowed | wrong_server | token_refused"
        TEXT movie_viewed_cursor "newest lastViewedAt read"
        TEXT episode_viewed_cursor
        TEXT movie_rated_cursor "newest lastRatedAt read"
        TEXT show_rated_cursor
        TEXT history_cursor "newest viewedAt read (owner)"
        TEXT polled_at
        TEXT full_checked_at "the last daily check"
        TEXT error_since "since when error is set"
        TEXT libraries "JSON: every library seen"
    }
    media_libraries {
        INTEGER server_id PK, FK
        TEXT key PK
        TEXT uuid
        TEXT title
        TEXT type "movie | show"
        TEXT scanned_at
        TEXT synced_at "items last read"
    }
    media_library_access {
        INTEGER server_id PK, FK
        TEXT library_key PK, FK
        INTEGER media_server_account_id PK, FK
    }
    media_library_choices {
        INTEGER media_server_account_id PK, FK
        INTEGER server_id PK, FK
        TEXT library_key PK
    }
    media_item_ignores {
        INTEGER account_id PK, FK
        INTEGER item_id PK, FK
        TEXT ignored_at
    }
    media_server_items {
        INTEGER id PK
        INTEGER server_id FK "unique with external_key"
        TEXT library_key FK
        TEXT external_key "Plex ratingKey"
        TEXT type "movie | show | episode"
        TEXT guid
        INTEGER tmdb_id
        TEXT imdb_id
        INTEGER tvdb_id
        TEXT title
        INTEGER year
        TEXT file
        INTEGER show_item_id FK "an episode's series"
        INTEGER season
        INTEGER number
        TEXT match "NULL | ids | found | search | none"
        TEXT match_reason "NULL | no_ids | unknown_id | no_year | several"
        TEXT match_hint "JSON candidates"
        TEXT matched_at
        TEXT added_at
        TEXT seen_at
    }
    media_server_item_states {
        INTEGER media_server_account_id PK, FK
        INTEGER item_id PK, FK
        INTEGER view_count
        TEXT last_viewed_at
        INTEGER view_offset "ms, 0 = none"
        INTEGER duration "ms"
        REAL rating "0-10, NULL = none"
        TEXT rated_at
        TEXT checked_at
        TEXT library_event_at "NULL = nothing new"
        TEXT rating_event_at "NULL = nothing new"
    }
    library_removals {
        INTEGER account_id PK, FK
        INTEGER title_id PK, FK
        TEXT removed_at
    }
    media_suggestions {
        INTEGER id PK
        INTEGER account_id FK
        INTEGER title_id FK
        TEXT kind "library | rating"
        TEXT proposal "JSON"
        INTEGER server_id FK "NULL = unknown or gone"
        TEXT event_at
        INTEGER version
        TEXT state "open | accepted | declined"
        TEXT created_at
        TEXT updated_at
        TEXT decided_at
    }
    notifications {
        INTEGER id PK
        INTEGER account_id FK
        TEXT kind "import_ready | plex_signin | server_down"
        INTEGER ref_id
        TEXT created_at
        TEXT done_at "NULL = waiting"
    }
    watch_events {
        INTEGER id PK
        INTEGER account_id FK
        TEXT title_type "movie | series"
        INTEGER tmdb_id "NULL = not matched yet"
        INTEGER episode_tmdb_id
        INTEGER season
        INTEGER number
        TEXT watched_at
        TEXT source "plex"
        INTEGER server_id FK "NULL = server gone"
        TEXT server_machine_id
        TEXT server_name
        TEXT item_key
        INTEGER play_number
        TEXT external_key "unique with account_id, server_machine_id"
    }
    app_settings {
        TEXT key PK
        TEXT value
        TEXT updated_at
    }
    goose_db_version {
        INTEGER id PK
        INTEGER version_id "migration number"
        INTEGER is_applied
        TIMESTAMP tstamp
    }
```

One account has any number of sessions (one per signed-in browser or app), up to 25 access tokens, at most one password reset link, any number of library entries and any number of own poster choices. The catalog (`titles` with its `title_texts`, its `title_categories` and its row in `titles_fts`) is shared by everyone, and so are the people (`people` with their `person_texts`) and the `credits` that link a title to the people on it; a library entry links one user to one title. A user may link media server accounts (`media_server_accounts`, a plex.tv account each); the servers (`media_servers`) and their libraries (`media_libraries`) are shared, which account can open which server is in `media_server_access`, the libraries its user chose to read in `media_library_choices`, and which of them it reads in `media_library_access`; what is in a library (`media_server_items`: movies, series and episodes with their TMDB ids) is shared too and never part of the catalog. What an account did with an item (`media_server_item_states`: Plex's rating and progress) is that account's; the plays (`watch_events`) are the user's and stay after the account, the item or the server is gone. An item not matched that a user ignored on the import page is in `media_item_ignores`. What Plex would change in a user's library waits as the user's suggestions (`media_suggestions`, for titles in the catalog), with the titles they removed from the library (`library_removals`); other things waiting in the bell are `notifications`. `login_attempts`, `app_settings` and `goose_db_version` stand on their own.

## Conventions

These apply to Framepage's own tables. `goose_db_version` belongs to goose and follows its own format (not `STRICT`, `TIMESTAMP` column, times like `2026-11-29 00:33:30`).

- **Tables are `STRICT`**: SQLite refuses a value of the wrong type instead of storing it anyway.
- **Ids** are `INTEGER PRIMARY KEY` (SQLite's row id), except where noted.
- **Times** are `TEXT` in UTC, ISO 8601 with milliseconds: `2026-11-29T14:05:31.204Z`. Sorting them as text sorts them by time.
- **Foreign keys** are enforced (`PRAGMA foreign_keys = ON`).
- **Empty text instead of NULL** for optional text: `''` means "not set". The exception is a choice that has a different meaning when it was never made, like `accounts.locale` (`NULL` = not chosen yet, the browser's language is used).

## Tables

### `accounts` — users' accounts

The first account, created by `POST /api/setup`, is the administrator.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key, `AUTOINCREMENT` | account id, used in the API; never given to another account after this one is deleted, so a late delete from an old page can't hit a newer account |
| `email` | TEXT | not null, unique | the account name; trimmed and lower-cased before it is stored, so unique regardless of case |
| `display_name` | TEXT | not null, default `''` | the name shown in the interface; `''` = not set, clients show the e-mail |
| `password_hash` | TEXT | not null | argon2id hash in PHC format, with its parameters; never sent to clients |
| `role` | TEXT | not null, `admin` or `user` | what the account may do |
| `locale` | TEXT | nullable, `ru`, `en` or `de` | the interface language the user chose; `NULL` = not chosen yet, clients use the browser's language |
| `theme` | TEXT | not null, default `system`, `system`, `light` or `dark` | the interface theme; `system` follows the device's light or dark setting |
| `admin_view` | INTEGER | not null, default `1`, `0` or `1` | an administrator's choice to see the administration in clients (`1`) or exactly what an ordinary user sees (`0`); only the interface, `role` decides the rights. Sent as `preferences.adminView`, always `false` for an account that is not an administrator (its value is kept, unused, if the role changes) |
| `created_at` | TEXT | not null, default now | when the account was created |
| `last_sign_in_at` | TEXT | | when the account last signed in (setup and sign-up count), written with the new session; `NULL` = none recorded |
| `blocked_at` | TEXT | | when the administrator blocked the account; `NULL` = not blocked. No reason is stored. A blocked account can't sign in, has no sessions (blocking deletes them) and its access tokens are refused; all its data stays |
| `library_types_chosen` | INTEGER | not null, default `0`, `0` or `1` | `1` once the user has answered "What will your library hold?" (`PATCH /api/me` with `libraryTypes`); until then clients ask it before anything else |

`display_name`, `locale`, `theme` and (for an administrator) `admin_view` are changed by `PATCH /api/me`, and so are the library types (`account_library_types`, with `library_types_chosen`). The password is replaced through a reset link (`password_resets`) or by the user (`POST /api/me/password`, which in the same transaction deletes the account's other sessions and its reset link). Blocking and unblocking (the administrator, `POST /api/admin/accounts/{id}/block` and `/unblock`) only set and clear `blocked_at` (blocking also deletes the account's sessions, in the same transaction; administrators are never blocked, decided in the same statement). Deleting an account (the administrator, `DELETE /api/admin/accounts/{id}`) deletes everything that refers to it by the cascades below; the last administrator is never deleted.

Example rows:

| id | email | display_name | password_hash | role | locale | theme | admin_view | created_at | last_sign_in_at | blocked_at | library_types_chosen |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | `admin@example.com` | `''` | `$argon2id$v=19$m=19456,t=2,p=1$c2FsdC4uLg$a2V5Li4u` (shortened) | `admin` | `NULL` | `system` | 0 | `2026-11-29T14:05:31.204Z` | `2026-12-05T09:12:40.118Z` | `NULL` | 1 |
| 2 | `anna@example.com` | `Anna` | `$argon2id$v=19$m=19456,t=2,p=1$c2FsdC4uLg$a2V5Li4u` (shortened) | `user` | `ru` | `dark` | 1 | `2026-11-29T15:12:08.640Z` | `NULL` | `2026-12-08T18:20:11.502Z` | 0 |

### `account_library_types` — the types each user's library holds

A row per type of titles the user's library holds; a type without a row is turned off for that user: the server refuses their library of it and any change to their library entries of it (`not_allowed`; a client turns the type on first), and hides its suggestions from Plex (they stay open, unseen, in `media_suggestions`) and its MCP tools. Searches and the catalog don't read it: they show every type. Nothing of the user's is deleted when a type is turned off. The server never leaves an account without a row (`PATCH /api/me` refuses an empty set). The administrator's catalog screens don't read it.

A new account gets `movie` and `series` from the trigger `accounts_library_types_default` (`AFTER INSERT ON accounts`), whichever way it is made; a type added to the `CHECK` later is not in the trigger, so it starts turned off for everyone.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `type`, → `accounts.id`, `ON DELETE CASCADE` | whose choice; deleting the account deletes it |
| `type` | TEXT | primary key part, `movie`, `series`, `book` or `manga` | a type of titles the user's library holds (`titles.type`) |

`WITHOUT ROWID`. The types are read with the account (`userColumns` in `internal/store/accounts.go`), so every request knows them without another query.

Example rows:

| account_id | type |
|---|---|
| 1 | `movie` |
| 1 | `series` |
| 2 | `series` |

### `sessions` — signed-in browsers and apps

One row per sign-in. The browser keeps a random token in the `framepage_session` cookie; an app (a device session, `POST /api/auth/sessions`) gets the same kind of token in the answer and sends it as `Authorization: Bearer`. The table stores only its SHA-256, so the tokens can't be read from a copy of the database. Both kinds end the same way (signing out, expiry, a password change or reset, blocking, deleting the account).

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | TEXT | primary key | SHA-256 of the cookie token, 64 hex characters |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | whose session it is; deleting the account deletes its sessions |
| `created_at` | TEXT | not null | when the user signed in |
| `expires_at` | TEXT | not null | 30 days after sign-in; an expired session no longer signs anyone in |
| `device` | TEXT | 1–64 characters (`CHECK`) | the name of the device an app signed in on, as the app sent it (`Android · Pixel 8`); `NULL` for a browser's session. Kept for a future list of the user's sessions |

Index `sessions_account_id` on `account_id` — finding all sessions of an account.

Example row:

| id | account_id | created_at | expires_at | device |
|---|---|---|---|---|
| `9f86d081884c7d65…` (64 hex) | 1 | `2026-11-29T14:05:31.311Z` | `2026-12-29T14:05:31.311Z` | `NULL` |
| `3c2e1f0a7b9d4e58…` (64 hex) | 2 | `2026-12-08T18:20:11.502Z` | `2027-01-07T18:20:11.502Z` | `Android · Pixel 8` |

Signing out deletes the row.

### `access_tokens` — personal access tokens

How an assistant (MCP) signs in instead of a browser. The user creates a token in the web app and sees it once; like sessions, the table stores only its SHA-256.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key, `AUTOINCREMENT` | the token's id in the API; never given to another token after this one is deleted, so a late revoke can't hit a newer token |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | whose token it is; deleting the account deletes its tokens |
| `name` | TEXT | not null | what the user calls it ("Claude Code on the laptop"), up to 100 characters |
| `token_hash` | TEXT | not null, unique | SHA-256 of the token (`fpat_` + 43 characters), 64 hex characters |
| `scopes` | TEXT | not null | JSON array: `["read"]` or `["read","write"]` |
| `created_at` | TEXT | not null | when the token was made |
| `expires_at` | TEXT | | when it stops working; `NULL` = never |
| `last_used_at` | TEXT | | when it was last used, rewritten at most once an hour; `NULL` = never used |

Index `access_tokens_account_id` on `account_id` — listing and counting an account's tokens (at most 25 each).

Example row:

| id | account_id | name | token_hash | scopes | created_at | expires_at | last_used_at |
|---|---|---|---|---|---|---|---|
| 1 | 2 | `Claude Code on the laptop` | `e3b0c44298fc1c14…` (64 hex) | `["read","write"]` | `2026-11-30T09:00:00.000Z` | `2027-02-28T09:00:00.000Z` | `2026-11-30T10:15:00.000Z` |

### `password_resets` — links to set a new password

There is no e-mail yet, so the administrator makes a one-time link (`POST /api/admin/accounts/{id}/password-reset`) and gives it to the user. The link is deleted when it is used, replaced by a new one, or when the user changes the password in the settings (`POST /api/me/password`). Like sessions, the table stores only the SHA-256 of the link's token.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key, → `accounts.id`, `ON DELETE CASCADE` | whose password the link resets; one link per account, so a new link replaces the old one |
| `token_hash` | TEXT | not null, unique | SHA-256 of the link's token, 64 hex characters |
| `created_at` | TEXT | not null | when the administrator made the link |
| `expires_at` | TEXT | not null | 24 hours later; an expired link no longer works |

Using the link deletes the row in the same transaction that replaces the password and deletes the account's sessions and access tokens, so a link works once. The hourly cleanup deletes expired links.

Example row:

| account_id | token_hash | created_at | expires_at |
|---|---|---|---|
| 2 | `2c26b46b68ffc68f…` (64 hex) | `2026-12-05T10:00:00.000Z` | `2026-12-06T10:00:00.000Z` |

### `titles` — the shared catalog

One row per title, **shared by everyone** who has it in their library; nobody can tell who added what. A row is a movie, a TV series (`type`), a book (a work on Open Library, [books.md](books.md)), or a manga (from AniList, [manga.md](manga.md)). A book has `openlibrary_id` in place of `tmdb_id`, `original_title` its title, `year` the year of its first publication, `poster_path` its cover (`/olcover-<id>.jpg`, served through `/api/images` like a poster); the other movie columns stay empty or `NULL`. A manga has `anilist_id`, `original_title` its original title (else the romaji), `release_date` and `year` its start, `countries` its country of origin, `poster_path` its cover (`/alcover-<file>`); the rest is in `manga`. Exactly one source id is meant to be set; the `CHECK` asks for at least one. For a series the movie columns mean: `original_title` its original name, `release_date` and `year` the first episode's, `runtime` the usual episode length, `countries` the countries it comes from, `companies` the production companies, `releases` the age ratings by country (`{"US": {"certification": "TV-MA"}}`, no dates); `budget`, `revenue` and the franchise stay `NULL`. A row is created the first time any user opens or adds the movie (the data comes from TMDB, once) and is never deleted while it is in someone's library.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | the title's id in Framepage |
| `public_id` | TEXT | unique; nullable in the schema, but set for every row | the id people and clients see (`/movies/n8q90q3jgz`): 10 characters of lower-case Crockford base32 that **encode** the source, the type and the source's own id (a reversible mix with a fixed key, see `internal/publicid`), so the same movie has the same id on every server, and the server can turn an id back into the TMDB id and give an id to a TMDB movie before it is in the catalog. Written with the row and never changed |
| `type` | TEXT | not null | `movie`, `series`, `book` or `manga` |
| `tmdb_id` | INTEGER | unique together with `type`; `NULL` for a book and a manga | the title's id on TMDB |
| `openlibrary_id` | INTEGER | unique together with `type`; `NULL` but for a book | the number of the book's work on Open Library (`OL81633W` → 81633) |
| `anilist_id` | INTEGER | unique together with `type`; `NULL` but for a manga | the manga's id on AniList |
| `original_title` | TEXT | not null | the title in the original language |
| `original_language` | TEXT | not null, default `''` | the original language code, e.g. `ja` |
| `release_date` | TEXT | not null, default `''` | `YYYY-MM-DD`, or `''` when unknown |
| `year` | INTEGER | nullable | the release year; `NULL` = unknown |
| `runtime` | INTEGER | nullable | minutes; `NULL` = unknown |
| `poster_path` | TEXT | not null, default `''` | a TMDB image path such as `/abc.jpg`; the **fallback** (taken from the English answer) for a language that has none of its own |
| `backdrop_path` | TEXT | not null, default `''` | the same, for the wide picture |
| `vote_average` | REAL | nullable | TMDB's average vote, 0 to 10; `NULL` when nobody voted |
| `vote_count` | INTEGER | nullable | the number of votes |
| `countries` | TEXT | not null, default `'[]'` | JSON array of ISO 3166-1 codes of the production countries (kept, not shown yet) |
| `created_at` | TEXT | not null | when it entered the catalog |
| `refreshed_at` | TEXT | not null | when its data last came from TMDB |
| `imdb_id` | TEXT | nullable | the movie's IMDb id (`tt…`), for the link to IMDb. It comes from TMDB at import; when TMDB has none, the one MDBList gives fills it (and an id already there is never replaced) |
| `ratings_fetched_at` | TEXT | nullable | when the background job last asked MDBList about the movie, even if MDBList knew nothing; `NULL` = never asked, so the movie is next in line. A movie is asked again a week after |
| `franchise_id` | INTEGER | nullable, → `franchises.id`, `ON DELETE SET NULL`, indexed | the movie's franchise; `NULL` = in none (or not looked up yet, see the next column) |
| `franchise_checked_at` | TEXT | nullable | when the movie's franchise was looked up (at import or a refresh); `NULL` = never (the collection request failed, for example), so the next refresh does it. A movie TMDB puts in no collection has a value here and `franchise_id` `NULL` |
| `budget` | INTEGER | nullable | the budget in US dollars; `NULL` = unknown (TMDB's `0`) |
| `revenue` | INTEGER | nullable | the box office in US dollars; `NULL` = unknown |
| `companies` | TEXT | not null, default `'[]'` | a JSON list of the production companies' names, in TMDB's order |
| `releases` | TEXT | not null, default `'{}'` | a JSON object: country code → `{"date": "YYYY-MM-DD", "certification": "16+"}`, either key may be missing. The date is the earliest theatrical release in that country (else limited theatrical, premiere, digital), the certification the first theatrical one (else the first there is) |
| `facts_checked_at` | TEXT | nullable | when the movie was fetched with the four columns above (at import or a refresh); `NULL` = never; a movie with no facts at all has a value here and empty ones |
| `videos_checked_at` | TEXT | nullable | when the movie was fetched with its videos (at import or a refresh); `NULL` = never; a movie with no videos has a value here and no rows in `title_videos`. An import of a movie whose request for the original language's videos failed leaves it `NULL` and the stored videos as they were; a series is saved with its Russian and English videos instead (so its first open has trailers) and the other language's come back with the next refresh, which is due at once |
| `categories_set_at` | TEXT | nullable | when an administrator set the title's categories by hand (`title_categories`); `NULL` = they follow the automatic rule |
| `refresh_due_at` | TEXT | not null, default `''`, indexed | when the catalog refresh fetches the title from TMDB again ([catalog-refresh.md](catalog-refresh.md)): set by the import and every refresh from the title's own data (a movie by its release date, a series by its status and its last and next episodes: in a day, a week or a month). The background job takes the titles whose time has come, earliest first |
| `refresh_error` | TEXT | not null, default `''` | why the last refresh of this title failed: `not_found` (TMDB no longer has it) or `wrong_answer` (TMDB answered about another title); `''` when it worked. The title keeps its data, and `refresh_due_at` is set to its usual interval. A refresh that works clears it |
| `refresh_failed_at` | TEXT | nullable | when that refresh failed; `NULL` when `refresh_error` is `''` |

Example row:

| id | public_id | type | tmdb_id | openlibrary_id | anilist_id | original_title | original_language | release_date | year | runtime | poster_path | backdrop_path | vote_average | vote_count | countries | created_at | refreshed_at | imdb_id | ratings_fetched_at | franchise_id | franchise_checked_at | budget | revenue | companies | releases | facts_checked_at | videos_checked_at | categories_set_at | refresh_due_at | refresh_error | refresh_failed_at |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | `n8q90q3jgz` | `movie` | 100 | `NULL` | `NULL` | `Example movie` | `en` | `2014-11-05` | 2014 | 120 | `/example.jpg` | `/example-bg.jpg` | 8.4 | 1000 | `["US"]` | `2026-11-29T15:20:11.002Z` | `2026-11-29T15:20:11.002Z` | `tt0000001` | `2026-11-29T15:25:00.410Z` | 1 | `2026-12-01T10:00:00.120Z` | 165000000 | 701729206 | `["Example Pictures"]` | `{"US":{"date":"2014-11-05","certification":"PG-13"}}` | `2026-12-01T10:00:00.130Z` | `2026-12-01T10:00:00.140Z` | `NULL` | `2026-12-31T10:00:00.140Z` | `''` | `NULL` |

### `series` — what only a TV series has

One row per series (a `titles` row of the type `series`), written with it in the import's transaction. Deleting the title deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key, → `titles.id`, `ON DELETE CASCADE` | the series |
| `status` | TEXT | not null, default `''` | TMDB's status: `Returning Series`, `Ended`, `Canceled`, `In Production`, `Planned`, `Pilot` |
| `kind` | TEXT | not null, default `''` | TMDB's type: `Scripted`, `Miniseries`, `Documentary`, `Reality`, `Talk Show`, `News`, `Video` |
| `last_air_date` | TEXT | not null, default `''` | the latest aired episode's date, `YYYY-MM-DD` |
| `next_air_date` | TEXT | not null, default `''` | the next episode's date as TMDB knows it; `''` = none known |
| `season_count` | INTEGER | not null, default 0 | regular seasons (Specials not counted) |
| `episode_count` | INTEGER | not null, default 0 | episodes of the regular seasons |
| `networks` | TEXT | not null, default `'[]'` | JSON list of the networks' names, in TMDB's order |

Example row:

| title_id | status | kind | last_air_date | next_air_date | season_count | episode_count | networks |
|---|---|---|---|---|---|---|---|
| 3 | `Returning Series` | `Scripted` | `2025-03-21` | `''` | 2 | 19 | `["Example Network"]` |

### `seasons` — a series' seasons

One row per season, **replaced as a whole** with every import of the series (nothing links to a season's row). Season `0` is TMDB's *Specials*.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | |
| `title_id` | INTEGER | not null, → `titles.id`, `ON DELETE CASCADE`; unique with `number` | the series |
| `number` | INTEGER | not null | the season's number; `0` = Specials |
| `tmdb_id` | INTEGER | not null, default 0 | TMDB's id of the season |
| `air_date` | TEXT | not null, default `''` | the first episode's date |
| `episode_count` | INTEGER | not null, default 0 | how many episodes it has |
| `vote_average` | REAL | nullable | TMDB's average vote; `NULL` when none |

Example row:

| id | title_id | number | tmdb_id | air_date | episode_count | vote_average |
|---|---|---|---|---|---|---|
| 1 | 3 | 1 | 3002 | `2022-02-18` | 9 | 8.2 |

### `season_texts` — a season's name, overview and poster per language

TMDB localizes a season's name and overview and picks its poster per language. A language without a value falls back to English, then the other languages (Russian, German); a season with no poster at all shows the series' poster.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `season_id` | INTEGER | primary key with `lang`, → `seasons.id`, `ON DELETE CASCADE` | the season |
| `lang` | TEXT | primary key with `season_id` | `ru`, `en` or `de` |
| `name` | TEXT | not null, default `''` | `Season 1`, `Specials`, or the season's own name |
| `overview` | TEXT | not null, default `''` | |
| `poster_path` | TEXT | not null, default `''` | a TMDB image path |

Example row:

| season_id | lang | name | overview | poster_path |
|---|---|---|---|---|
| 1 | `en` | `Season 1` | `The first season.` | `/example-s1.jpg` |

### `episodes` — a series' episodes

One row per episode. An import of the series **keeps an episode's row** when TMDB still lists it (matched by `tmdb_id`, even if it got another number or moved to another season), so what will link to episodes (a user's progress) survives a refresh; episodes TMDB no longer lists are deleted.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | |
| `title_id` | INTEGER | not null, → `titles.id`, `ON DELETE CASCADE`; unique with `season_number` and `number` | the series |
| `season_number` | INTEGER | not null | the season it is in (`seasons.number`) |
| `number` | INTEGER | not null | its number in the season |
| `tmdb_id` | INTEGER | not null, unique | TMDB's id of the episode |
| `air_date` | TEXT | not null, default `''` | `YYYY-MM-DD`; `''` = not known yet |
| `runtime` | INTEGER | nullable | minutes |
| `still_path` | TEXT | not null, default `''` | a 16:9 picture from the episode, a TMDB image path |
| `vote_average` | REAL | nullable | TMDB's average vote |
| `vote_count` | INTEGER | nullable | the number of votes |
| `kind` | TEXT | not null, default `''` | TMDB's `episode_type`: `standard`, `finale` or `mid_season` |

Example row:

| id | title_id | season_number | number | tmdb_id | air_date | runtime | still_path | vote_average | vote_count | kind |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 3 | 1 | 1 | 4101 | `2022-02-18` | 57 | `/example-still.jpg` | 8.1 | 120 | `standard` |

### `episode_texts` — an episode's name and overview per language

Replaced with every import of the series. TMDB calls an episode it has no name for in a language "Episode 5" / "Эпизод 5"; such a name is stored as `''`, so the name in the other language is shown instead.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `episode_id` | INTEGER | primary key with `lang`, → `episodes.id`, `ON DELETE CASCADE` | the episode |
| `lang` | TEXT | primary key with `episode_id` | `ru`, `en` or `de` |
| `name` | TEXT | not null, default `''` | `''` = no name in that language |
| `overview` | TEXT | not null, default `''` | |

Example rows:

| episode_id | lang | name | overview |
|---|---|---|---|
| 1 | `en` | `Example episode` | `A short example.` |
| 1 | `ru` | `''` | `''` |

### `title_videos` — a movie's videos

One row per YouTube video of a movie, from TMDB's `videos` (trailers, teasers, clips, featurettes and more). Only `site = YouTube` videos with a key of YouTube's shape (11 letters, digits, `-` and `_`) are kept; Vimeo and the rest are dropped on the way in. A movie's videos are **replaced as a whole** every time it is imported (like its credits), in the same transaction; `titles.videos_checked_at` says it was done. TMDB answers only with the languages the request names, so the import asks for Russian, English and videos with no language, and for a movie whose original language is another one, makes one more request for that language (`GET /movie/{id}/videos`).

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key with `key`, → `titles.id`, `ON DELETE CASCADE` | the movie; deleting a movie deletes its videos |
| `key` | TEXT | primary key with `title_id` | the YouTube video id, also in the player's and thumbnail's addresses |
| `lang` | TEXT | not null, default `''` | the video's language (ISO 639-1); `''` when TMDB gives none. Only videos in the answer's language and the movie's original language are ever shown |
| `type` | TEXT | not null | TMDB's kind: `Trailer`, `Teaser`, `Clip`, `Featurette`, `Behind the Scenes`, `Bloopers`, … |
| `name` | TEXT | not null | the title, as it is on YouTube |
| `official` | INTEGER | not null, default `0` | 1 when TMDB marks it as published by the movie's makers |
| `published_at` | TEXT | not null, default `''` | TMDB's timestamp (`2014-10-01T15:00:07.000Z`); `''` when unknown |

Index `title_videos_key` on `key` — the thumbnail endpoint serves only keys that some movie has.

Example rows:

| title_id | key | lang | type | name | official | published_at |
|---|---|---|---|---|---|---|
| 1 | `aBcDeFgHiJk` | `en` | `Trailer` | `Official Trailer` | 1 | `2014-10-01T15:00:07.000Z` |
| 1 | `kJiHgFeDcBa` | `ru` | `Teaser` | `Тизер` | 0 | `2014-06-10T12:00:00.000Z` |

### `title_ratings` — ratings from IMDb, Rotten Tomatoes and Metacritic

One row per movie and source that has a value for it, fetched from [MDBList](https://mdblist.com) by a background job (see [Development](development.md#movies-the-catalog-and-posters)); TMDB's own vote stays in `titles.vote_average` and `vote_count`. A movie MDBList knows nothing about simply has no rows. A new answer replaces all of a movie's rows in one transaction. Deleting a title deletes its ratings.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key part; references `titles(id)`, deleted with it | the movie |
| `source` | TEXT | primary key part; `imdb`, `tomatoes`, `popcorn`, `metacritic` or `metacriticuser` | `imdb` is IMDb (0 to 10), `tomatoes` the Rotten Tomatoes critics (percent), `popcorn` the Rotten Tomatoes audience (percent), `metacritic` the Metascore (0 to 100), `metacriticuser` the Metacritic users (0 to 10) |
| `value` | REAL | not null | the rating |
| `votes` | INTEGER | nullable | how many votes it is based on; `NULL` = unknown |
| `url` | TEXT | nullable | the movie's page at that source; `NULL` = unknown |

Example rows:

| title_id | source | value | votes | url |
|---|---|---|---|---|
| 1 | `imdb` | 8.8 | 2500000 | `https://www.imdb.com/title/tt0000001/` |
| 1 | `tomatoes` | 87 | 350 | `https://www.rottentomatoes.com/m/example` |
| 1 | `popcorn` | 91 | `NULL` | `NULL` |

### `title_texts` — what is different per language

One row per title and language (`ru`, `en` and `de`). TMDB localizes more than titles: the poster and backdrop it picks depend on the language too (people's names are in `person_texts`), so all of it is kept per language, and a client shows the row of the language of the interface. If a language lacks a value, the server falls back to English, then the other languages (Russian, German), then the `titles` row. Books and manga have only an `en` row (Open Library and AniList give one language).

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key with `lang`, → `titles.id`, `ON DELETE CASCADE` | the title |
| `lang` | TEXT | primary key with `title_id` | `ru`, `en` or `de` |
| `title` | TEXT | not null | the title in that language |
| `overview` | TEXT | not null, default `''` | the short description |
| `genres` | TEXT | not null, default `'[]'` | JSON array of genre names in that language |
| `poster_path` | TEXT | not null, default `''` | the poster TMDB picked for that language |
| `backdrop_path` | TEXT | not null, default `''` | the backdrop picked for it |

Example rows:

| title_id | lang | title | overview | genres | poster_path | backdrop_path |
|---|---|---|---|---|---|---|
| 1 | `en` | `Example movie` | `A short example.` | `["Drama"]` | `/example.jpg` | `/example-bg.jpg` |
| 1 | `ru` | `Пример` | `Короткий пример.` | `["драма"]` | `/example-ru.jpg` | `/example-bg.jpg` |

### `title_categories` — what sort of title it is

One row per title and category — an axis apart from the type (`titles.type`) and from TMDB's genres; a title has one or more of its type's set ([title-categories.md](title-categories.md)). Each title type has its own set (`store.CategoriesOf`); movies and series share **live action**, **animation**, **anime** and **documentary**; books have **fiction**, **non-fiction** and **light novel** (by the book's Open Library subjects in `books.subjects`, see [title-categories.md](title-categories.md)). Unless an administrator set them by hand (`titles.categories_set_at`), they follow a rule over data the title already has (`store.AutoCategories`): the English genre `Animation` (in `title_texts` of `en`) makes it `anime` when `titles.original_language` is `ja`, else `animation`; the genre `Documentary` adds `documentary`; neither makes it `live_action`. The rule never puts `anime` with `animation` or `live_action` with anything; such mixes are set by hand. The rows are written in the transaction that saves the title, so every import and refresh applies the rule again; a title set by hand keeps its rows. Deleting the title deletes them.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key with `category`, → `titles.id`, `ON DELETE CASCADE` | the title |
| `category` | TEXT | primary key with `title_id`; one of `live_action`, `animation`, `anime`, `documentary`, `fiction`, `non_fiction`, `light_novel`, `manga`, `manhwa`, `manhua`, `manfra`, `oel_manga`; indexed with `title_id` (`title_categories_category`) for the filters | the category |

Example rows (an animated documentary):

| title_id | category |
|---|---|
| 5 | `animation` |
| 5 | `documentary` |

### `titles_fts` — the search index

An [FTS5](https://www.sqlite.org/fts5.html) virtual table (so not `STRICT`) with one column, `names`, and `rowid` = `titles.id`. It holds every name of a title (the original and each language) in one text; nothing else, **normalized by the app**: lower case and `ё` written as `е`. The `unicode61` tokenizer removes accents (`remove_diacritics 2`), so `amelie` finds «Amélie». A query matches when **every word is the start of a word** in `names` (`интерст` finds «Интерстеллар»); titles in the user's own library come first. The app writes the row together with the title and its credits, in the same transaction, and writes it again when the title is refreshed.

Example row:

| rowid | names |
|---|---|
| 1 | `example movie example movie пример` (the three titles) |

### `people_fts` — the search index of people

An FTS5 table like `titles_fts` (the same tokenizer), `rowid` = `people.id`, one column `names`: every name of the person in `person_texts`, `ё` written as `е`. Triggers on `person_texts` (`person_texts_search_insert`, `_update`, `_delete`) write the row again whenever a name is written, so the app never writes it itself. Search (`Store.SearchPeople`) matches like the titles' index.

| rowid | names |
|---|---|
| 1 | `example director пример режиссеров` |

### `people` — cast and crew

One row per person, **shared** like `titles`: the same person is one row whichever movies they are on (found by `tmdb_id` when a movie is imported). A row is also a book's author from Open Library (`openlibrary_id`); a person both TMDB and Open Library know is one row with both ids, tied only by the same Wikidata or IMDb id, never by name ([books.md](books.md)). A row is also a manga's author or artist from AniList (`anilist_id`); AniList gives no other ids, so such a person is never tied to TMDB's or Open Library's ([manga.md](manga.md)). When two rows turn out to be one person, the author's credits move to TMDB's row and the author's row is deleted; both public ids keep opening the person, since a public id is looked up by the source id it encodes. Photos are not downloaded in advance: `profile_path` is served through `/api/images` like posters, fetched into the local cache the first time a page shows it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | the person's id in Framepage |
| `public_id` | TEXT | not null, unique | the id people and clients see (`/people/m1t2swwg3y`), made like a movie's from the source, the kind (person) and `tmdb_id` (`internal/publicid`, kind 2) |
| `tmdb_id` | INTEGER | unique; `NULL` for an author TMDB doesn't know | the person's id on TMDB |
| `openlibrary_id` | INTEGER | unique, nullable | an author's number on Open Library (`OL19981A` → 19981) |
| `anilist_id` | INTEGER | unique, nullable | a manga maker's id on AniList |
| `wikidata_id` | TEXT | not null, default `''`, indexed | the person's Wikidata id (`Q39829`), from TMDB's `external_ids` or Open Library's `remote_ids`: with `imdb_id` (also indexed) the only ways an author and a person from TMDB are tied |
| `profile_path` | TEXT | not null, default `''` | a TMDB image path of the photo, or an author's from Open Library (`/olphoto-<id>.jpg`); `''` = none. A later import without a photo keeps the one we have |
| `known_for` | TEXT | not null, default `''` | TMDB's department the person is known for (`Acting`, `Directing`, …) |
| `birthday` | TEXT | not null, default `''` | `YYYY-MM-DD` or `''`; filled when the person's own page is first opened (by the import, `Store.SavePerson`) |
| `deathday` | TEXT | not null, default `''` | the same, `''` = alive or unknown |
| `place_of_birth` | TEXT | not null, default `''` | the same |
| `imdb_id` | TEXT | not null, default `''` | the same, for the link to IMDb |
| `details_at` | TEXT | nullable | when those four and the biography were fetched from TMDB; `NULL` until the page is first opened (and for an author TMDB doesn't know) |
| `books_at` | TEXT | nullable | when an author's record and books were fetched from Open Library (`person_books`); `NULL` until their page is first opened |
| `manga_at` | TEXT | nullable | when a manga maker's record and manga were fetched from AniList (`person_manga`); `NULL` until their page is first opened |
| `created_at` | TEXT | not null | when the person entered the catalog |

Example row:

| id | public_id | tmdb_id | openlibrary_id | anilist_id | wikidata_id | profile_path | known_for | birthday | deathday | place_of_birth | imdb_id | details_at | books_at | manga_at | created_at |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | `m1t2swwg3y` | 525 | `NULL` | `NULL` | `''` | `/example-person.jpg` | `Directing` | `''` | `''` | `''` | `''` | `NULL` | `NULL` | `NULL` | `2026-11-30T09:12:44.310Z` |

### `person_texts` — names per language

One row per person and language: TMDB writes «Тимоти Шаламе» in Russian and «Timothée Chalamet» in English. A client shows the row of its language and falls back to English, then the other languages (Russian, German); TMDB's German names are mostly the English ones. `biography` is filled when the person's own page is first opened (empty until then, and when TMDB has none in that language: the page then shows the English one). The import also fills a language's name again, and keeps the name a movie's credits gave when TMDB sends none.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `person_id` | INTEGER | primary key with `lang`, → `people.id`, `ON DELETE CASCADE` | the person |
| `lang` | TEXT | primary key with `person_id` | `ru`, `en` or `de` |
| `name` | TEXT | not null | the name in that language |
| `biography` | TEXT | not null, default `''` | the biography in that language |

Example rows:

| person_id | lang | name | biography |
|---|---|---|---|
| 1 | `en` | `Example Director` | `''` |
| 1 | `ru` | `Пример Режиссёров` | `''` |

### `person_filmography` — a person's movies and series

One row per person and language: the movies and series TMDB lists for the person (as actor and as crew), taken **once**, when their page is first opened (the import: `/person/{id}?append_to_response=combined_credits`, which also fills the person's details, `details_at` and `person_texts`; see [People](people.md)). It is a **snapshot** and not rows of `credits`, because it lists titles that may not be in the catalog. Opening a person's page afterwards reads this table and never TMDB; which of the titles are in the user's library, and in how many seasons of a series in the catalog an actor is (from `credits`), is looked up at read time. Deleting a person deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `person_id` | INTEGER | primary key with `lang`, → `people.id`, `ON DELETE CASCADE` | the person |
| `lang` | TEXT | primary key with `person_id` | `ru`, `en` or `de` |
| `items` | TEXT | not null | JSON list, one object per credit: `type` (`movie` or `series`), `tmdbId`, `title`, `originalTitle`, `releaseDate` (`YYYY-MM-DD`, a series' first air date, or `""`), `posterPath`, `kind` (`cast` or `crew`), `department`, `job` (`Actor` for cast), `character` (cast only), `episodes` (series only: how many episodes, as TMDB counts them); grouped and ordered when read |
| `fetched_at` | TEXT | not null | when the snapshot was taken |

Example row:

| person_id | lang | items | fetched_at |
|---|---|---|---|
| 1 | `en` | `[{"type":"movie","tmdbId":100,"title":"Example movie","originalTitle":"Example movie","releaseDate":"2014-11-05","posterPath":"/example.jpg","kind":"crew","department":"Directing","job":"Director","character":""},{"type":"series","tmdbId":200,"title":"Example series","originalTitle":"Example series","releaseDate":"2022-02-18","posterPath":"","kind":"crew","department":"Directing","job":"Director","character":"","episodes":9}]` | `2026-11-30T09:20:01.120Z` |

### `books` — what only a book has

One row per book (`titles.type = 'book'`), written with the title by every import (`Store.SaveBook`). Deleting the title deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key, → `titles.id`, `ON DELETE CASCADE` | the book |
| `subjects` | TEXT | not null, default `'[]'` | Open Library's subjects of the work as it gives them (JSON list, English): the automatic category reads them (`store.BookCategories`), and the book page shows the ones worth showing (`catalog.ShownSubjects`) |

Example row:

| title_id | subjects |
|---|---|
| 7 | `["Fiction", "Horror tales", "Hotels"]` |

### `person_books` — an author's books

One row per author: the works Open Library lists for them (its search by author, the 100 with the most editions), taken **once**, when their page is first opened (with the author's record: `people.books_at`, the photo, the dates and the English biography when the person has none from TMDB). A **snapshot** like `person_filmography`, because it lists books that may not be in the catalog; which are in the catalog and the user's library is looked up at read time, and the person's page adds the catalog's books they are an author of. Deleting the person deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `person_id` | INTEGER | primary key, → `people.id`, `ON DELETE CASCADE` | the author |
| `items` | TEXT | not null | JSON list of `{openLibraryId, title, year, coverPath}` (`store.PersonBook`); `coverPath` is in `Store.ReferencedImageFiles` |
| `fetched_at` | TEXT | not null | when it was taken |

Example row:

| person_id | items | fetched_at |
|---|---|---|
| 3 | `[{"openLibraryId":81633,"title":"The Shining","year":1977,"coverPath":"/olcover-12376585.jpg"}]` | `2026-12-15T10:00:00.000Z` |

### `manga` — what only a manga has

One row per manga (`titles.type = 'manga'`), written with the title by every import (`Store.SaveManga`). Deleting the title deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `title_id` | INTEGER | primary key, → `titles.id`, `ON DELETE CASCADE` | the manga |
| `format` | TEXT | not null | `manga` or `one_shot` |
| `publication` | TEXT | not null, default `''` | AniList's status: `finished`, `releasing`, `not_yet_released`, `cancelled`, `hiatus`; `''` when unknown. Sets the refresh interval |
| `chapters`, `volumes` | INTEGER | nullable | `NULL` when AniList doesn't know (usually while it is coming out) |
| `title_romaji`, `title_english`, `title_native` | TEXT | not null, default `''` | AniList's three titles, each in `titles_fts` too |
| `end_year` | INTEGER | nullable | the year it ended |
| `genres` | TEXT | not null, default `'[]'` | AniList's genres (JSON list, English) |
| `tags` | TEXT | not null, default `'[]'` | AniList's tags without spoilers, the best fitting first, at most ten (JSON list, English) |
| `popularity` | INTEGER | not null, default 0 | how many AniList users have it on a list: ranks equal matches of the search |

Example row:

| title_id | format | publication | chapters | volumes | title_romaji | title_english | title_native | end_year | genres | tags | popularity |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 9 | `manga` | `finished` | 201 | 14 | `Cheol Yeonkkot` | `Iron Lotus` | `철 연꽃` | 2023 | `["Action","Fantasy"]` | `["Swordplay"]` | 180000 |

### `person_manga` — a person's manga

One row per maker of manga: the manga AniList lists for them, with their role on each, taken **once**, when their page is first opened (with the person's record: `people.manga_at`, the photo, the dates and the English biography). A **snapshot** like `person_books`; the person's page adds the catalog's manga they made. Deleting the person deletes it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `person_id` | INTEGER | primary key, → `people.id`, `ON DELETE CASCADE` | the person |
| `items` | TEXT | not null | JSON list of `{anilistId, title, originalTitle, year, coverPath, role}` (`store.PersonManga`); `coverPath` is in `Store.ReferencedImageFiles` |
| `fetched_at` | TEXT | not null | when it was taken |

Example row:

| person_id | items | fetched_at |
|---|---|---|
| 4 | `[{"anilistId":910002,"title":"Iron Lotus","originalTitle":"철 연꽃","year":2018,"coverPath":"/alcover-bx910002-GhIjKl.png","role":"Art"}]` | `2026-12-15T10:00:00.000Z` |

### `franchises` — groups of movies

A franchise is what TMDB calls a **collection** (Dune, a trilogy): one row per franchise, **shared** like a movie or a person, found by its TMDB id. It is written when a movie that belongs to a collection is imported (`belongs_to_collection` in the movie's answer; then `/collection/{id}` is asked once per language), or by the background job that looks up the franchise of movies imported earlier; a franchise's page never calls TMDB. A franchise is never deleted.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | the franchise's id in Framepage |
| `public_id` | TEXT | not null, unique | the id addresses and the API use (`/franchises/29ns6r7frj`): the same encoding as a movie's (`internal/publicid`, kind 3 = TMDB collection) |
| `tmdb_id` | INTEGER | not null, unique | the collection's id on TMDB |
| `poster_path` | TEXT | not null, default `''` | a TMDB image path for the collection's poster; `''` = none |
| `backdrop_path` | TEXT | not null, default `''` | the same, for the wide picture (the hero of the franchise's page) |
| `fetched_at` | TEXT | not null | when the data last came from TMDB |

Example row:

| id | public_id | tmdb_id | poster_path | backdrop_path | fetched_at |
|---|---|---|---|---|---|
| 1 | `29ns6r7frj` | 726871 | `/example-collection.jpg` | `/example-collection-bg.jpg` | `2026-12-01T10:00:00.120Z` |

### `franchise_texts` — a franchise's name and movies per language

One row per franchise and language: the name and overview TMDB writes in that language, and the list of its movies. The movies are a **snapshot** (JSON) and not rows of `titles`, because a franchise lists movies that may not be in the catalog (like `person_filmography`). Which of them are in the catalog and in the user's library is looked up when the page is read. Deleting a franchise deletes its texts.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `franchise_id` | INTEGER | primary key with `lang`, → `franchises.id`, `ON DELETE CASCADE` | the franchise |
| `lang` | TEXT | primary key with `franchise_id` | `ru`, `en` or `de` |
| `name` | TEXT | not null | the name in that language |
| `overview` | TEXT | not null, default `''` | the description; `''` = none (the page falls back to English) |
| `parts` | TEXT | not null | JSON list in release order (no date last), one object per movie: `tmdbId`, `title`, `originalTitle`, `releaseDate` (`YYYY-MM-DD` or `""`), `year` (a number or `null`), `posterPath` (`""` when none) |

Example row:

| franchise_id | lang | name | overview | parts |
|---|---|---|---|---|
| 1 | `en` | `Example Collection` | `A short example overview.` | `[{"tmdbId":100,"title":"Example movie","originalTitle":"Example movie","releaseDate":"2014-11-05","year":2014,"posterPath":"/example.jpg"}]` |

### `credits` — who is on a title, a season or an episode

One row per credit: a cast member gets one row for each role they play, a crew member one for each department and job (a person with two jobs on one movie has two rows). A title's credits are **replaced as a whole** every time it is imported or refreshed (TMDB sends all of them in the answer the import already asks for), in the same transaction as the title.

A series has three sets of credits, all with the series' `title_id`: its own (over all seasons; `season_id` and `episode_id` are `NULL`), each **season's** (`season_id`: TMDB's cast and crew over the season's episodes, `/tv/{id}/season/{n}/aggregate_credits`, one more request per season and language at import, since TMDB can't append it to the series' request) and each **episode's** (`episode_id`: its guest stars, cast with the job `Guest Star`, and its crew, from the season's answer the import already gets). A season's regular cast is not repeated on its episodes. The import replaces all three sets; a season's credits go with its row (seasons are written anew by every import) and an episode TMDB drops takes its credits along.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | |
| `title_id` | INTEGER | not null, → `titles.id`, `ON DELETE CASCADE` | the title (for a season's or an episode's credit, its series); deleting a title deletes its credits |
| `season_id` | INTEGER | nullable, → `seasons.id`, `ON DELETE CASCADE` | a season's own credit; `NULL` otherwise |
| `episode_id` | INTEGER | nullable, → `episodes.id`, `ON DELETE CASCADE` | an episode's own credit (a guest star or its crew); `NULL` otherwise |
| `person_id` | INTEGER | not null, → `people.id`, `ON DELETE RESTRICT` | the person; a person is never deleted from under their credits, and stays when a title is deleted (they may be on other titles) |
| `kind` | TEXT | not null, `cast` or `crew` | an actor or a member of the crew |
| `department` | TEXT | not null | `Acting` for cast; TMDB's department for crew (`Directing`, `Writing`, `Production`, `Sound`, `Camera`, …) |
| `job` | TEXT | not null | `Actor` for cast (`Guest Star` for an episode's guest star); TMDB's English job name for crew (`Director`, `Screenplay`, `Producer`, …) |
| `position` | INTEGER | not null | TMDB's billing `order` for cast (0 is the lead); the place in TMDB's list for crew |
| `episodes` | INTEGER | nullable | a series' or a season's credit: how many episodes (of the series, of the season) the person is in (in that job, for crew); `NULL` for movies and episodes. A series' or a season's cast has one row per actor with all their characters in `credit_texts` joined with " / ", from TMDB's `aggregate_credits`; a series' creators are crew with the job `Creator` |

Indexes: `credits_title` on (`title_id`, `kind`, `position`) — a title's credits in order; `credits_person` on `person_id` — a person's credits; `credits_season` on (`season_id`, `kind`, `position`) and `credits_episode` on (`episode_id`, `kind`, `position`), both only over the rows where that column is set — a season's and an episode's credits in order.

Which crew are the "makers" shown first, and the order of departments in the full list, is a table in the code (`internal/catalog`), not in the database.

Example rows:

| id | title_id | person_id | kind | department | job | position | episodes |
|---|---|---|---|---|---|---|---|
| 1 | 1 | 2 | `cast` | `Acting` | `Actor` | 0 | `NULL` |
| 2 | 1 | 1 | `crew` | `Directing` | `Director` | 0 | `NULL` |
| 3 | 1 | 1 | `crew` | `Writing` | `Screenplay` | 1 | `NULL` |
| 4 | 3 | 2 | `cast` | `Acting` | `Actor` | 0 | 19 |

A season's and an episode's credits (the series is title 3, its season 1 is `seasons.id` 5, an episode of it `episodes.id` 7):

| id | title_id | season_id | episode_id | person_id | kind | department | job | position | episodes |
|---|---|---|---|---|---|---|---|---|---|
| 5 | 3 | 5 | `NULL` | 2 | `cast` | `Acting` | `Actor` | 0 | 9 |
| 6 | 3 | `NULL` | 7 | 4 | `cast` | `Acting` | `Guest Star` | 0 | `NULL` |
| 7 | 3 | `NULL` | 7 | 1 | `crew` | `Directing` | `Director` | 0 | `NULL` |

### `credit_texts` — characters per language

One row per cast credit and language: TMDB translates characters too («Пол Атрейдес»). Crew credits have none.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `credit_id` | INTEGER | primary key with `lang`, → `credits.id`, `ON DELETE CASCADE` | the credit |
| `lang` | TEXT | primary key with `credit_id` | `ru`, `en` or `de` |
| `character` | TEXT | not null, default `''` | the character in that language |

Example rows:

| credit_id | lang | character |
|---|---|---|
| 1 | `en` | `Example Character` |
| 1 | `ru` | `Пример Персонажа` |

### `library_entries` — users' libraries

A user's own library: one row per user and title. **Private**: an answer for a user never includes anyone else's rows.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `title_id`, → `accounts.id`, `ON DELETE CASCADE` | whose library; deleting the account deletes its library |
| `title_id` | INTEGER | primary key with `account_id`, → `titles.id`, `ON DELETE RESTRICT` | the title; a title that is in somebody's library can't be deleted from the catalog |
| `status` | TEXT | not null, one of `planning`, `watching`, `paused`, `completed`, `dropped` (a `CHECK`) | where a title stands: plan to watch, watching now, paused, watched, dropped. Which type may have which is decided by the app (`catalog.StatusesFor`): a movie `planning`, `watching`, `completed` and `dropped`, a series all five. For a series the status also follows its episodes: marking one puts it in the library as `watching` (or moves it there from `planning`, `paused` and `dropped`), and an ended or canceled series becomes `completed` once every known regular episode (Specials don't count) has aired and is watched |
| `rating` | INTEGER | nullable, 1 to 20 | the user's rating in **half points**: 15 means 7.5 out of 10, 1 means 0.5, 20 means 10. Half stars stay exact integers, with no floating-point numbers. The API shows it as 0.5 to 10 in steps of 0.5; `NULL` = none yet. Set on the movie page. **Always `NULL` while `status` is `planning`**: the app refuses a rating for a planned title and clears it when an entry moves to `planning` |
| `added_at` | TEXT | not null | when it was added; My movies and My series show the newest first |
| `updated_at` | TEXT | not null | when the entry last changed |

Removing a title from the library deletes the row; the title stays in the catalog. "Undo" writes the row back with its original `added_at`.

Index `library_entries_account_added` on (`account_id`, `added_at` descending) — a user's library, newest first. Adding a title that is already in the library changes nothing.

Example row:

| account_id | title_id | status | rating | added_at | updated_at |
|---|---|---|---|---|---|
| 2 | 1 | `planning` | `NULL` | `2026-11-29T15:20:11.050Z` | `2026-11-29T15:20:11.050Z` |
| 2 | 2 | `completed` | `15` (7.5 out of 10) | `2026-11-29T15:22:40.310Z` | `2026-11-29T15:31:02.774Z` |

### `episode_watches` — the episodes a user watched

One row per user and watched episode. **Private** like `library_entries`. A user's progress in a series and what is up next are computed from it, counting regular episodes only (not Specials); the watched count of each season, Specials (season 0) included, too. The rows stay when the series is removed from the library, so "Undo" and marking again bring the progress back; deleting the account or the episode deletes them.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `episode_id`, → `accounts.id`, `ON DELETE CASCADE` | who watched |
| `episode_id` | INTEGER | primary key with `account_id`, → `episodes.id`, `ON DELETE CASCADE`, indexed | the episode |
| `watched_at` | TEXT | not null | when it was marked; marking again keeps the first time |

Example row:

| account_id | episode_id | watched_at |
|---|---|---|
| 2 | 1 | `2026-12-02T20:15:00.000Z` |

### `poster_choices` — a user's own posters

A user's own poster for a title, **separately for each language** (the posters TMDB has differ by language). **Private**: nobody else sees it, and the shared catalog is never changed. Chosen on the movie page; the picker lists only posters in the interface language.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `title_id` and `lang`, → `accounts.id`, `ON DELETE CASCADE` | whose choice; deleting the account deletes its choices |
| `title_id` | INTEGER | primary key with `account_id` and `lang`, → `titles.id`, `ON DELETE RESTRICT` | the title |
| `lang` | TEXT | primary key with the two above | `ru`, `en` or `de`: the interface language the choice is for |
| `poster_path` | TEXT | not null | the TMDB image path, e.g. `/abc.jpg` (one file name; the API refuses anything else) |
| `updated_at` | TEXT | not null | when it was chosen |

The row is **not tied to `library_entries`**: removing a title from the library keeps the choice, so "Undo" (and adding the title again) brings the poster back. The choice is **applied only while the title is in the user's library**, in one place (`Store.ApplyPosterChoices`) for the library, search, the details and adding. Choosing the default poster (or going back to it) deletes the row, so a row always means "a poster of my own".

Example rows:

| account_id | title_id | lang | poster_path | updated_at |
|---|---|---|---|---|
| 2 | 1 | `en` | `/example-en-2.jpg` | `2026-11-29T16:05:12.440Z` |
| 2 | 1 | `ru` | `/example-ru-2.jpg` | `2026-11-29T16:05:40.118Z` |

### `login_attempts` — failed sign-ins

Counts failed sign-ins to stop password guessing; the rules are in [Development](development.md#accounts-and-security). One row per counted thing, in the `key` column:

- `email:<e-mail>` — the trimmed, lower-cased e-mail that was typed, also when no account has it, so the answer never reveals whether one exists;
- `ip:<address>` — the client address of the connection (never `X-Forwarded-For`, which anyone can send).

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `key` | TEXT | primary key | what is counted, as above (an e-mail key is cut to 254 characters) |
| `failures` | INTEGER | not null | failed attempts in the current window |
| `window_start` | TEXT | not null | when the first of them happened; failures add up for 15 minutes from here, then the count starts over |
| `locked_until` | TEXT | nullable | sign-in is refused until this time; `NULL` = not locked |

When `failures` reaches the limit (the administrator's `login_max_attempts` for an e-mail, 4 times as many for an address), `locked_until` is set 15 minutes ahead. A successful sign-in deletes the e-mail's row. A row whose window and lock have both passed is useless and is deleted by the hourly cleanup (which also deletes expired sessions and password reset links). The counters live in the database, so restarting the server doesn't reset them.

Example rows (the limit for an e-mail is 5):

| key | failures | window_start | locked_until |
|---|---|---|---|
| `email:anna@example.com` | 5 | `2026-11-29T16:02:10.114Z` | `2026-11-29T16:17:44.902Z` |
| `ip:127.0.0.1` | 6 | `2026-11-29T16:02:10.114Z` | `NULL` |

### `media_server_accounts` — linked media server accounts

An account on a media service — a plex.tv account or a profile of a Plex Home — and the Framepage user who connected it with a code ([media-servers.md](media-servers.md#connecting-plex)). One account belongs to one user: connecting an account or profile another user connected is refused (`plex_account_taken`). The token of the account that entered the code is stored only when it is the one connected; when the user picked another profile of its Plex Home, it was kept in the server's memory only, never here.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key, `AUTOINCREMENT` | the account's id in the API; never given again, so a late "disconnect" can't hit a newer link |
| `kind` | TEXT | not null, `plex` | the kind of service (`jellyfin` later) |
| `external_id` | TEXT | not null, unique with `kind` | the service's id of the account: the plex.tv user id (a Plex Home profile has its own) |
| `name` | TEXT | not null | the name of the Plex Home profile picked; without a choice, the Plex user name (its shown name when it has none) |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | the Framepage account it belongs to; deleting that account deletes the link with its tokens |
| `linked_at` | TEXT | not null | when the user connected it (connecting the same account again keeps it) |
| `token_sealed` | TEXT | not null | the account's (or the profile's) plex.tv token, **encrypted** with `secret.key` like the TMDB key |
| `checked_at` | TEXT | | when its servers and libraries were last read; `NULL` = not yet |
| `error` | TEXT | `NULL` \| `token_invalid` | `token_invalid`: plex.tv refused the token, the user connects again with a new code (cleared by that) |
| `created_at` | TEXT | not null | when the row was made |
| `synced_at` | TEXT | | when its last sync ended (servers, libraries, matching; hourly and "Sync now"); `NULL` = never |
| `first_read` | INTEGER | not null, `0` \| `1`, default `0` | `1` from the first connection (and again when a library is turned on) until the end of the first read of the libraries chosen: meanwhile no suggestions are made for the user; what Plex had by then waits on the import page and the bell says how many titles (`notifications.kind` `import_ready`). Signing in again to the same account keeps it |
| `libraries_chosen_at` | TEXT | | when the user first chose the libraries to read; `NULL` = not yet: only the servers and their libraries are listed, nothing is read ([media-servers.md](media-servers.md#connecting-plex)) |

Indexes: `media_server_accounts_external` (unique) on `kind, external_id`; `media_server_accounts_account` on `account_id`.

The sync reads only accounts with no `error`, of an account that is not blocked (`accounts.blocked_at`).

Example row:

| id | kind | external_id | name | account_id | linked_at | token_sealed | checked_at | error | created_at | synced_at | first_read | libraries_chosen_at |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | `plex` | `1001` | `example_user` | 2 | `2026-12-08T09:00:00.000Z` | `<encrypted, base64>` | `2026-12-08T09:00:02.000Z` | `NULL` | `2026-12-08T09:00:00.000Z` | `2026-12-08T09:00:09.000Z` | 0 | `2026-12-08T09:00:05.000Z` |
| 4 | `plex` | `1003` | `Kid` (a managed profile of user 1001's Plex Home) | 3 | `2026-12-09T18:30:00.000Z` | `<encrypted, base64>` | `2026-12-09T18:30:02.000Z` | `NULL` | `2026-12-09T18:30:00.000Z` | `2026-12-09T18:31:00.000Z` | 0 | `NULL` |

### `media_servers` — media servers

A server any linked account can open; shared, never personal. A server no account can open any more is deleted.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key, `AUTOINCREMENT` | the server's id in the API |
| `kind` | TEXT | not null, `plex` | |
| `machine_id` | TEXT | not null, unique with `kind` | Plex's `machineIdentifier`, the server's stable id |
| `name` | TEXT | not null | its latest name |
| `owner_media_server_account_id` | INTEGER | → `media_server_accounts.id`, `ON DELETE SET NULL` | the linked account that owns it; `NULL` while its owner isn't linked |
| `last_seen_at` | TEXT | | when any account last reached it |

Example row:

| id | kind | machine_id | name | owner_media_server_account_id | last_seen_at |
|---|---|---|---|---|---|
| 3 | `plex` | `<machine id>` (40 hex) | `Example Home` | 1 | `2026-12-08T09:00:02.000Z` |

### `media_server_access` — an account on a server

Which account can open which server, with that server's token for the account and the address that answered. Written when the account's servers are read (after the sign-in, on "Check again" and by every sync); a server the account no longer sees loses its row. A sync that is refused while it reads a library marks `error` too. While `error` is set, the account's libraries there are neither shown nor read nor used.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `server_id` | INTEGER | primary key with `media_server_account_id`, → `media_servers.id`, `ON DELETE CASCADE` | |
| `media_server_account_id` | INTEGER | → `media_server_accounts.id`, `ON DELETE CASCADE` | |
| `token_sealed` | TEXT | | the server's `accessToken` for the account (for a shared server it is not the account's own), **encrypted** like the account's |
| `connection` | TEXT | | the address that answered with the server's own identity; `NULL` while none did. Never shown in the API |
| `connection_type` | TEXT | `local` \| `remote` \| `relay` | where that address is |
| `checked_at` | TEXT | not null | when it was last checked |
| `error` | TEXT | `NULL` \| `unreachable` \| `address_not_allowed` \| `wrong_server` \| `token_refused` | why it can't be read: no address answered; only plain http outside the user's own networks; another server answered; the server refused the token |
| `movie_viewed_cursor`, `episode_viewed_cursor` | TEXT | | the poll's cursors of the movies and of the episodes the account started, finished or marked watched: the newest `lastViewedAt` each read got to, asked again inclusively (`lastViewedAt>=`); `NULL` = never read, so everything is read |
| `movie_rated_cursor`, `show_rated_cursor` | TEXT | | the same for the movies and the series it rated (`lastRatedAt>=`) |
| `history_cursor` | TEXT | | on the server owner's row: the newest `viewedAt` of the server's history read with the owner's token (every account's plays). `NULL` = the whole history is read |
| `polled_at` | TEXT | | when the poll last read the server with this account (it starts every five minutes, and with every sync) |
| `full_checked_at` | TEXT | | when the daily check last read the server with this account (everything again from the beginning, not from the cursors); it is due a day after, so each account's checks keep their own time of day. `NULL` = not yet: the next poll does it |
| `error_since` | TEXT | | since when `error` has its value (kept while the same error stays, started again when it changes; `NULL` with none): a server that can't be reached for more than a day goes to the bell (`notifications.kind` `server_down`) |
| `libraries` | TEXT | valid JSON or `NULL` | every library the account sees on the server when it last answered, read or not and of any kind (music `artist` and `photo` too, which Framepage never reads): `[{"key","uuid","title","type","scannedAt","size","episodes"}]`, `size` its movies, series, tracks or photos and `episodes` a show library's episodes. The settings and the choice of libraries list them. `NULL` until the server answered |

Each read has its own cursor (one read's newest time says nothing of what another missed while it ran). It is sorted by its time, oldest first, and paged from the newest time read, not by an offset (an item that leaves the library while it is read would make an offset skip another): each page starts at that time again and leaves out the items of that time already read. `history_cursor` moves on with every page, so a long first read of the history goes on where it stopped; the others when their read is done. A read that fails leaves its cursor (the history's at the last page stored), while the reads that finished before have moved on; the next poll reads it again from there (what was stored is recognised). An item that can't be stored yet (its library isn't stored) keeps its read's cursor at its time. A poll writes only while the access still has its token and the account is usable (a user blocked while the server was read keeps what was stored before).

Index `media_server_access_media_server_account` on `media_server_account_id`.

Example row:

| server_id | media_server_account_id | token_sealed | connection | connection_type | checked_at | error | movie_viewed_cursor | episode_viewed_cursor | movie_rated_cursor | show_rated_cursor | history_cursor | polled_at |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 3 | 1 | `<encrypted, base64>` | `https://<address>.<hash>.plex.direct:32400` | `local` | `2026-12-08T09:00:02.000Z` | `NULL` | `2026-12-05T22:10:00.000Z` | `2026-12-08T20:41:00.000Z` | `2026-03-02T21:40:00.000Z` | `NULL` | `2026-12-08T20:41:00.000Z` | `2026-12-08T21:00:00.000Z` |

`libraries` of that row: `[{"key":"1","uuid":"f1c1a0de-0001-4000-8000-000000000001","title":"Movies","type":"movie","scannedAt":"2026-12-08T08:30:00Z","size":412,"episodes":0},{"key":"4","uuid":"f1c1a0de-0004-4000-8000-000000000004","title":"Music","type":"artist","scannedAt":"2026-12-08T08:30:00Z","size":1240,"episodes":0}]`.

### `media_libraries` — libraries of a server

The libraries of movies and series on a server (Framepage reads no other kind) that some account reads (chose and can open); one no account reads is deleted, with its items.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `server_id` | INTEGER | primary key with `key`, → `media_servers.id`, `ON DELETE CASCADE` | |
| `key` | TEXT | not null | the server's id of the library (`1`) |
| `uuid` | TEXT | not null | its stable id |
| `title` | TEXT | not null | `Movies` |
| `type` | TEXT | not null, `movie` \| `show` | `show` is Plex's word for a library of series |
| `scanned_at` | TEXT | | when the server last scanned it |
| `synced_at` | TEXT | | when Framepage last read all its items; `NULL` = not yet |

Example row:

| server_id | key | uuid | title | type | scanned_at | synced_at |
|---|---|---|---|---|---|---|
| 3 | `1` | `f1c1a0de-0001-4000-8000-000000000001` | `Movies` | `movie` | `2026-12-08T08:30:00.000Z` | `2026-12-08T09:00:05.000Z` |

### `media_library_access` — a library an account can open

Written only from an exact source: the libraries the server lists for the account's own token, and only for the libraries the user chose to read (`media_library_choices`). No row, no access: a library that is off is not read, polled, matched or suggested from. When a server doesn't answer, the rows from its last answer stay (unused while the server has a problem); when it refuses the token, they are deleted.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `server_id` | INTEGER | primary key with `library_key` and `media_server_account_id` | |
| `library_key` | TEXT | (`server_id`, `library_key`) → `media_libraries`, `ON DELETE CASCADE` | |
| `media_server_account_id` | INTEGER | (`server_id`, `media_server_account_id`) → `media_server_access`, `ON DELETE CASCADE` | |

Index `media_library_access_media_server_account` on `media_server_account_id`.

Example row:

| server_id | library_key | media_server_account_id |
|---|---|---|
| 3 | `1` | 1 |

### `media_library_choices` — the libraries a user reads with an account

The libraries the user chose to read with a media server account ([media-servers.md](media-servers.md#connecting-plex)): one row per library that is on. Written by `PUT /api/me/media/server-accounts/{id}/libraries`, which replaces them all; `media_library_access` follows them (a library turned off loses its access row at once; a library turned on gets it when the server lists it for the account). Kept while the server doesn't answer; goes with the account's access to the server. **Private.**

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `server_id` | INTEGER | not null; (`server_id`, `media_server_account_id`) → `media_server_access`, `ON DELETE CASCADE` | |
| `media_server_account_id` | INTEGER | not null, primary key with `server_id` and `library_key` | |
| `library_key` | TEXT | not null | the server's id of the library (a `media_libraries` row comes when it is read) |

Example row:

| server_id | media_server_account_id | library_key |
|---|---|---|
| 3 | 1 | `1` |

### `media_item_ignores` — items not matched that a user ignored

An item not matched (`media_server_items.match` `none`) that the user ignored on the import page (`PUT /api/me/media/items/{id}/ignore`): the page and the count of items not matched leave it out; *Show ignored* lists it again, and `DELETE` brings it back. **Private**: another user of the same library still sees it.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `item_id`, → `accounts.id`, `ON DELETE CASCADE` | |
| `item_id` | INTEGER | not null, → `media_server_items.id`, `ON DELETE CASCADE` | gone with the item |
| `ignored_at` | TEXT | not null | |

Index `media_item_ignores_item` on `item_id`.

Example row:

| account_id | item_id | ignored_at |
|---|---|---|
| 2 | 31 | `2026-12-10T19:00:00.000Z` |

### `media_server_items` — what is on the servers

Every movie, series and episode of the libraries Framepage reads, with the ids the server gave it and how it was matched to TMDB ([media-servers.md](media-servers.md#sync-rules)). Shared, never personal: who can open an item comes from `media_library_access`. The sync reads each library in pages of 500, one transaction per page: new items are added, the others updated and marked seen; when the whole library was read, the items it didn't see (`seen_at` older than the scan) are deleted (an episode with its series), unless the library changed while it was read (its total moved between pages, or the pages ended before it: an item may have been missed, so nothing is deleted until the next scan). The catalog is not touched: an item keeps its TMDB id.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | the item's id in the API |
| `server_id` | INTEGER | not null, unique with `external_key`; (`server_id`, `library_key`) → `media_libraries`, `ON DELETE CASCADE` | |
| `library_key` | TEXT | not null | the library it is in |
| `external_key` | TEXT | not null | the server's id of the item (Plex `ratingKey`); a new one when the item is removed and added again |
| `type` | TEXT | not null, `movie` \| `show` \| `episode` | `show` is Plex's word for a series |
| `guid` | TEXT | not null | the server's own id of what it is (`plex://movie/…`, `local://3` when Plex couldn't match it) |
| `tmdb_id` | INTEGER | | TMDB's id: the server's (`match` = `ids`) or the one matching found; for an episode, TMDB's id of the episode as the server gave it |
| `imdb_id`, `tvdb_id` | TEXT, INTEGER | | the server's other ids |
| `title`, `year` | TEXT, INTEGER | `title` not null | as the server gives them; `year` `NULL` when unknown |
| `file` | TEXT | | a movie's file on the server (shown when it is not matched) |
| `show_item_id` | INTEGER | → `media_server_items.id`, `ON DELETE CASCADE` | an episode's series; `NULL` for a movie or a series |
| `season` | INTEGER | | an episode's season; `NULL` for a movie or a series |
| `number` | INTEGER | | an episode's number in its season; `NULL` for a movie or a series |
| `match` | TEXT | `NULL` \| `ids` \| `found` \| `search` \| `none` | how a movie or series was matched: the server's TMDB id; its IMDb or TVDB id through TMDB's `find`; a TMDB search by title and type, linked only when exactly one title fits its year (±1); not matched. `NULL`: not tried yet (no TMDB key, TMDB down), and always for an episode |
| `match_reason` | TEXT | `NULL` \| `no_ids` \| `unknown_id` \| `no_year` \| `several` | why it is not matched: no ids and nothing by its title; TMDB doesn't know its ids; no year (nothing is linked without one); several titles fit |
| `match_hint` | TEXT | | TMDB's candidates, JSON (`[{"title": "Solaris", "year": 1972}, …]`, up to 5) |
| `matched_at` | TEXT | | when it was matched |
| `added_at` | TEXT | | when it was added on the server |
| `seen_at` | TEXT | not null | the start of the last scan that saw it |

When the server says something new about an item (its guid, ids, title or year), its match is dropped and done again; otherwise an item is matched once and TMDB is not asked again.

Indexes: `media_server_items_library` on `server_id, library_key`; `media_server_items_show` on `show_item_id` (episodes only); `media_server_items_to_match` on `id` where `match` is `NULL` and the item is not an episode; `media_server_items_tmdb` on `type, tmdb_id` where `tmdb_id` is not `NULL`.

**"On your server"** is read from this table and nothing else: a title is on a server for a user when a movie or series item with its TMDB id (`titles.tmdb_id`; a series is a `show` item) and `match` `ids`, `found` or `search` sits in a library the user can open now. That is a library with a `media_library_access` row for a usable account of the user (connected, no `token_invalid`, a user who isn't blocked) on a server whose `media_server_access.error` is `NULL`. A server that didn't answer, refused the token (`token_refused` also forgets the access rows), or was never read gives no label; so does an item that is not matched. The same title twice on one server counts once; the link opens the lowest `media_server_items.id`.

Example rows:

| id | server_id | library_key | external_key | type | guid | tmdb_id | imdb_id | tvdb_id | title | year | file | show_item_id | season | number | match | match_reason | match_hint | matched_at | added_at | seen_at |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 7 | 3 | `1` | `7` | `movie` | `local://7` | 861 | `NULL` | `NULL` | `Total Recall` | 1990 | `/media/movies/Total Recall (1990)/Total Recall.mkv` | `NULL` | `NULL` | `NULL` | `search` | `NULL` | `NULL` | `2026-12-08T09:00:06.000Z` | `2026-12-08T08:00:00.000Z` | `2026-12-08T09:00:03.000Z` |
| 6 | 3 | `1` | `6` | `movie` | `local://6` | `NULL` | `NULL` | `NULL` | `Solaris` | `NULL` | `/media/movies/Solaris/Solaris.mkv` | `NULL` | `NULL` | `NULL` | `none` | `no_year` | `[{"title":"Solaris","year":1972},{"title":"Solaris","year":2002}]` | `2026-12-08T09:00:06.000Z` | `2026-12-08T08:00:00.000Z` | `2026-12-08T09:00:03.000Z` |
| 12 | 3 | `3` | `12` | `episode` | `plex://episode/…` | 62085 | `NULL` | 349232 | `Pilot` | `NULL` | `NULL` | 11 | 1 | 1 | `NULL` | `NULL` | `NULL` | `NULL` | `2026-12-08T08:00:00.000Z` | `2026-12-08T09:00:04.000Z` |

### `media_server_item_states` — what an account did with an item

One account's state of one item, as the server last said it (Plex's `viewCount`, `lastViewedAt`, `viewOffset`, `userRating`, `lastRatedAt`). Information only: it is shown beside the user's own data (Plex's rating and progress on a title's page) and never changes the library. Written by the poll — every five minutes and with every sync ("Sync now" and the hourly one), each usable account asks each server it can read what it started, finished, marked watched (`lastViewedAt>=` the cursor) or rated (`lastRatedAt>=`) since — in batches of a page: the states of the stored items in one transaction; an item the poll meets before the library scan saw it (in the state or in the history) is then stored in `media_server_items` (an episode with its series), and its state in another transaction. An item whose library isn't stored yet waits: the cursor stays at its time, so the next poll reads it again from there. Since a removed rating or a play marked unwatched leaves no time to ask by, the hourly sync reads again the items whose state still has a rating or a progress (many keys in one request) and clears what is gone; an item the server no longer lists for the account loses its rating and progress too. Goes with the account (disconnecting) and with the item.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `media_server_account_id` | INTEGER | primary key with `item_id`, → `media_server_accounts.id`, `ON DELETE CASCADE` | |
| `item_id` | INTEGER | → `media_server_items.id`, `ON DELETE CASCADE` | a movie, an episode, or a series (only its rating) |
| `view_count` | INTEGER | not null, default 0 | how many times it counts as watched (Plex's own threshold); back to 0 when marked unwatched |
| `last_viewed_at` | TEXT | | the last play, finished or not, or mark |
| `view_offset` | INTEGER | not null, default 0 | where a play in progress stopped, in ms; 0 when none |
| `duration` | INTEGER | | the item's length in ms, `NULL` when the server didn't say |
| `rating` | REAL | | the account's rating, 0 to 10, halves kept; `NULL` when none |
| `rated_at` | TEXT | | when it was rated |
| `checked_at` | TEXT | not null | when the server last said it |
| `library_event_at` | TEXT | | something new for the suggestions of the library: a play, a start or a mark (`last_viewed_at` moved on, `view_count` grew, a progress began) of a movie or an episode, at its time; `NULL` when nothing waits. Marking unwatched is no event |
| `rating_event_at` | TEXT | | something new for the rating suggestions: a movie's or a series' rating set, changed (at `rated_at`) or removed (when Framepage saw it: a removal has no time of its own); `NULL` when nothing waits |

The two event columns are set by the poll in the same writes (a newer event keeps the later time) and cleared, each only if it is still the value read, once `catalog.Service` made the title's suggestions. They stay while the item (an episode: its series) is not matched, while the title can't be imported into the catalog yet (no TMDB key, TMDB down), and, for a rating, while the user's status allows none (it waits for one).

**Plex's rating** of a title for a user is the rating of a matched movie or series item (by `type` and `tmdb_id`, as "On your server") over the user's usable accounts that can open its library now (a server that refused the token shows nothing), the one rated last. **Plex's progress** is, under the same condition, the newest state with `view_offset` > 0 and a known `duration` of such a movie, or of an episode of such a series (`show_item_id`); for a season's episodes, the newest per episode number.

Indexes: `media_server_item_states_item` on `item_id`; `media_server_item_states_to_check` on `media_server_account_id` where `rating` is not `NULL` or `view_offset` > 0 (the hourly check); `media_server_item_states_events` on `media_server_account_id` where an event column is not `NULL` (the suggestions to make).

Example rows:

| media_server_account_id | item_id | view_count | last_viewed_at | view_offset | duration | rating | rated_at | checked_at | library_event_at | rating_event_at |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 5 | 3 | `2026-12-05T22:10:00.000Z` | 4260000 | 10140000 | 9 | `2026-03-02T21:40:00.000Z` | `2026-12-08T21:00:01.000Z` | `NULL` | `NULL` |
| 1 | 12 | 1 | `2026-12-02T20:15:00.000Z` | 0 | 3480000 | `NULL` | `NULL` | `2026-12-08T21:00:01.000Z` | `2026-12-02T20:15:00.000Z` | `NULL` |

### `watch_events` — the watch history

One row per play a media server reported, from every server together; a title's counter is the number of its rows. Written by the poll; never by hand yet (`source` is `plex`). A title is kept by its TMDB id, not as a catalog row: a title watched in Plex need not be in the catalog, and the poll never asks TMDB; a title's page finds its plays by its own `tmdb_id`. The server's name is copied, so the row stays readable after the item or the server is gone, and it stays when the user disconnects (the user's rows go only with the user).

How plays are found ([media-servers.md](media-servers.md#sync-rules)), so that one play is one row whatever reads it, and however often:

- **from the history:** the server owner's token reads the server's history (`/status/sessions/history/all`, every account; the first time all of it). A row belongs to the user whose usable account it names (`accountID` `1` is the owner, the others are plex.tv ids = `media_server_accounts.external_id`); other accounts, blocked users and rows whose item is gone are left out. Its key is `h:<history row id>`. A row that was already counted from that account's state (an `rk:` row of the same item at or after it, the oldest first; a minute's slack) becomes this row: it takes the key and the time.
- **from the state:** when an item's `view_count` grows, the plays it counts are added at `last_viewed_at` with the key `rk:<ratingKey>:<viewCount>` and that number in `play_number` — except the ones the history already brought since the state was last read (`h:` rows of the item after the stored `last_viewed_at`, a minute's slack). That leaves manual marks (the history doesn't list them) and accounts without the owner's history. A `play_number` that is already stored (marked unwatched and watched again) is not added again.
- **a history cleared on the server:** only the count and the last date are known, so that many plays are stored, all at that date.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | |
| `title_type` | TEXT | not null, `movie` \| `series` | |
| `tmdb_id` | INTEGER | | the movie's or the series' TMDB id; `NULL` while the item (an episode: its series) is not matched — filled when it is |
| `episode_tmdb_id` | INTEGER | | an episode's TMDB id, when the server gave one |
| `season`, `number` | INTEGER | | an episode's season and number; `NULL` for a movie |
| `watched_at` | TEXT | not null | when it was played |
| `source` | TEXT | not null, `plex` | |
| `server_id` | INTEGER | → `media_servers.id`, `ON DELETE SET NULL` | |
| `server_machine_id` | TEXT | not null | the server's machine id, so a server that is read again under a new id (the user disconnected and connected again) doesn't count its plays twice |
| `server_name` | TEXT | not null | the server's name then |
| `item_key` | TEXT | | the item's key on the server when it was read |
| `play_number` | INTEGER | | counted from the state: the `viewCount` this play reached; `NULL` for a play read only from the history |
| `external_key` | TEXT | not null, unique with `account_id` and `server_machine_id` | `h:<history row id>` or `rk:<ratingKey>:<viewCount>` |

Indexes: `watch_events_title` on `account_id, title_type, tmdb_id, watched_at` (a title's page); `watch_events_item` on `account_id, server_machine_id, item_key, play_number`; `watch_events_unmatched` on `server_machine_id, item_key` where `tmdb_id` is `NULL`.

Example rows:

| id | account_id | title_type | tmdb_id | episode_tmdb_id | season | number | watched_at | source | server_id | server_machine_id | server_name | item_key | play_number | external_key |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 1 | `movie` | 157336 | `NULL` | `NULL` | `NULL` | `2025-03-12T20:15:00.000Z` | `plex` | 3 | `ce4f17…` | `Example Home` | `5` | 2 | `h:41` |
| 2 | 1 | `series` | 1396 | 62085 | 1 | 1 | `2026-12-02T20:15:00.000Z` | `plex` | 3 | `ce4f17…` | `Example Home` | `12` | 1 | `rk:12:1` |

### `library_removals` — titles a user removed from their library

One row per user and title they removed from their library, with when (the newest removal). **Private.** A play in Plex newer than the removal suggests adding the title again; older plays never bring it back ([media-servers.md](media-servers.md#sync-rules)). Written with the removal in one transaction; deleted by Undo, by adding the title again (also by ticking an episode, which adds a series, and by accepting a suggestion that adds it). Goes with the user and the title.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `account_id` | INTEGER | primary key with `title_id`, → `accounts.id`, `ON DELETE CASCADE` | |
| `title_id` | INTEGER | → `titles.id`, `ON DELETE CASCADE` | |
| `removed_at` | TEXT | not null | when it was removed |

Example row:

| account_id | title_id | removed_at |
|---|---|---|
| 1 | 7 | `2026-12-01T18:00:00.000Z` |

### `media_suggestions` — what Plex would change

One change a media server suggests for one title in the catalog: Plex never changes a library by itself, the user accepts or declines ([media-servers.md](media-servers.md#sync-rules)). **Private.** `catalog.Service` makes them from what the poll found new (`media_server_item_states.library_event_at`, `rating_event_at`), importing a title the catalog lacks first, in the background:

- **`library`:** a movie started → *Watching*, finished (Plex's own threshold, `view_count` > 0 or a play in `watch_events`) → *Watched*; a series' episodes watched → tick them, with the status the series' rules give (ticking moves *Plan to watch*, *Paused* and *Dropped* to *Watching*; an ended series with every aired regular episode ticked becomes *Watched*); an episode only started → *Watching*, nothing ticked. A title not in the library is added; one removed is added again only for a play newer than the removal. **Never backwards:** nothing goes from *Watched* to *Watching*, nothing is unticked. A user's other value (*Dropped*, *Paused*) is not hidden: the suggestion shows both.
- **`rating`:** the Plex rating shown (the newest over all servers) when it differs from the user's: copy, change or remove (`null`). It needs a status that allows a rating — the user's, or the one the open `library` suggestion brings; until then it waits (its event stays in `media_server_item_states`).

**At most one open row per user, title and kind:** a new event updates it (the episodes of a *Dropped* series are one row) and raises `version` when the proposal changes; a proposal that is done or would go backwards now (the user changed the library by hand, removed the title) deletes the open row. **Declined stays declined:** a new row opens only for an event newer than the newest decided row's `event_at` (for a rating, not for the same value rated no later). Accepting applies the proposal in one transaction (`Store.ApplySuggestions`: ticks, the status — a finished title never goes back to *Watching* — or the rating, library rows first) and marks the row `accepted`; an answer to another `version` is not applied. Suggestions don't expire. Goes with the user and the title; the server is kept as `NULL` when it is gone.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key, `AUTOINCREMENT` | used in the API; never given again, so a late answer to a suggestion that went can't reach a newer one |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | |
| `title_id` | INTEGER | not null, → `titles.id`, `ON DELETE CASCADE` | |
| `kind` | TEXT | not null, `library` \| `rating` | |
| `proposal` | TEXT | not null, valid JSON | `library`: `{"status": "watching", "episodes": [episode ids]}`; `rating`: `{"rating": 14}` (half points, 1 to 20) or `{"rating": null}` (remove) |
| `server_id` | INTEGER | → `media_servers.id`, `ON DELETE SET NULL` | where the newest event behind it happened |
| `event_at` | TEXT | not null | the newest event behind it (a play, a mark, a rating; a removal: when it was seen) |
| `version` | INTEGER | not null, default 1 | grows when the proposal changes |
| `state` | TEXT | not null, default `open`: `open` \| `accepted` \| `declined` | |
| `created_at`, `updated_at` | TEXT | not null | |
| `decided_at` | TEXT | | when the user accepted or declined it |

Indexes: `media_suggestions_open` unique on (`account_id`, `title_id`, `kind`) where `state` is `open`; `media_suggestions_decided` on (`account_id`, `title_id`, `kind`, `event_at`) where `state` is not `open`.

Example rows:

| id | account_id | title_id | kind | proposal | server_id | event_at | version | state | created_at | updated_at | decided_at |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | 1 | 7 | `library` | `{"status":"watching","episodes":[41,42,43]}` | 3 | `2026-12-03T21:00:00.000Z` | 3 | `open` | `2026-12-01T21:00:04.000Z` | `2026-12-03T21:05:02.000Z` | `NULL` |
| 2 | 1 | 2 | `rating` | `{"rating":18}` | 3 | `2026-03-02T21:40:00.000Z` | 1 | `declined` | `2026-12-01T21:00:04.000Z` | `2026-12-02T08:10:00.000Z` | `2026-12-02T08:10:00.000Z` |

### `notifications` — other things waiting in the bell

Something other than a suggestion that waits for the user in the bell: "Plex is read, N titles are ready to import" (`import_ready`, `ref_id` the media server account), and the problems that last: plex.tv refused the token of the user's account (`plex_signin`, `ref_id` the account; done when plex.tv accepts it again: connecting again with a new code or a successful *Check again*), a server the user reads couldn't be reached for more than a day (`server_down`, `ref_id` the server, which keeps how long). A problem has at most one row not done; it is done by itself when the problem is gone (checked after every round of the sync loop, after reading an account's servers and after disconnecting), and a new row comes if it happens again. **Private.** The bell counts the rows not done (`done_at` `NULL`) beside the titles with open suggestions. `import_ready` is written when an account's first read (or the read of a library turned on) ends with titles waiting on its import page, new or different, and when a read the user asks for imports titles the first read couldn't get (no TMDB key then) and some wait (at most one waits per account), and done when the user opens that page; the bell counts its titles when it is read (of the user's library types) and hides it while none waits, or when the account is gone. Goes with the user.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `id` | INTEGER | primary key | |
| `account_id` | INTEGER | not null, → `accounts.id`, `ON DELETE CASCADE` | |
| `kind` | TEXT | not null, `import_ready` \| `plex_signin` \| `server_down` | |
| `ref_id` | INTEGER | | what it is about (see above) |
| `created_at` | TEXT | not null | |
| `done_at` | TEXT | | when it was answered, seen or the problem was gone; `NULL` while it waits |

Index `notifications_waiting` on (`account_id`, `created_at`) where `done_at` is `NULL`.

Example row:

| id | account_id | kind | ref_id | created_at | done_at |
|---|---|---|---|---|---|
| 1 | 1 | `import_ready` | 1 | `2026-12-01T21:10:00.000Z` | `NULL` |

### `app_settings` — server-wide settings

Key/value pairs for settings of the whole server. A key that has never been set simply has no row, and the server then uses its default.

| Column | Type | Rules | Meaning |
|---|---|---|---|
| `key` | TEXT | primary key | setting name |
| `value` | TEXT | not null | setting value as text |
| `updated_at` | TEXT | not null, default now | when it was last changed |

Known keys:

| Key | Values | Default (no row) | Meaning |
|---|---|---|---|
| `registration_open` | `1` = anyone may sign up, `0` = closed; any other value counts as closed | closed | whether `POST /api/register` accepts new accounts; changed by an administrator with `PUT /api/admin/registration` |
| `tmdb_key` | a JSON object: `sealed` (the key **encrypted** with AES-256-GCM, base64), `format` (`token` or `api_key`), `last4` (last 4 characters, to recognise it), `checkedAt` (when TMDB accepted it) | no key | the server's TMDB key; set by an administrator with `PUT /api/admin/tmdb`, removed with `DELETE`. The key itself is never stored in plain text: the encryption key is the file `secret.key` in the data folder (back it up with the database, never commit it) |
| `mdblist_key` | a JSON object: `sealed` (the key **encrypted** like the TMDB key), `last4`, `checkedAt` (when MDBList accepted it); no `format`, MDBList has one kind of key | no key | the server's MDBList key, for the ratings job; set with `PUT /api/admin/mdblist`, removed with `DELETE`. Sealed with the same `secret.key` as the TMDB key |
| `plex_client_id` | `framepage-` and 32 hex characters | made on first use | this Framepage server's client identifier for Plex (`X-Plex-Client-Identifier`); kept, since plex.tv lists every identifier as a device of the account |
| `login_max_attempts` | a whole number from 3 to 20; anything else counts as the default | `5` | failed sign-ins for one e-mail before it is locked (one client address gets 4 times as many); changed by an administrator with `PUT /api/admin/security` |

Example rows:

| key | value | updated_at |
|---|---|---|
| `registration_open` | `1` | `2026-11-29T14:20:07.518Z` |
| `login_max_attempts` | `8` | `2026-11-29T14:25:41.060Z` |
| `tmdb_key` | `{"sealed":"<encrypted, base64>","format":"token","last4":"wxyz","checkedAt":"2026-11-29T14:30:02.117Z"}` | `2026-11-29T14:30:02.121Z` |
| `mdblist_key` | `{"sealed":"<encrypted, base64>","last4":"wxyz","checkedAt":"2026-11-29T14:32:40.220Z"}` | `2026-11-29T14:32:40.224Z` |

### `goose_db_version` — applied migrations

Created and kept by [goose](https://github.com/pressly/goose), not by Framepage's own migrations. Don't change it by hand.

| Column | Type | Meaning |
|---|---|---|
| `id` | INTEGER | row number (autoincrement) |
| `version_id` | INTEGER | the number in the migration file name: `1` for `0001_base.sql`; `0` is goose's own starting row |
| `is_applied` | INTEGER | `1` = applied |
| `tstamp` | TIMESTAMP | when it was applied (UTC) |

Example rows on a fresh database:

| id | version_id | is_applied | tstamp |
|---|---|---|---|
| 1 | 0 | 1 | `2026-12-16 00:33:30` |
| 2 | 1 | 1 | `2026-12-16 00:33:30` |

## Migrations

| File | What it adds |
|---|---|
| `0001_base.sql` | everything above as of v0.4.0 (every table, index and trigger but what the migrations below add or change), and the mark `PRAGMA user_version = 1` |
| 2 (`migrate_german.go`, in Go) | German: `accounts.locale` accepts `de` (the table is made anew with the new CHECK, the foreign keys off on a connection of its own, every id and the AUTOINCREMENT counter kept, the trigger made again), and every movie and series without a `de` row in `title_texts` is due for the catalog refresh at once (`titles.refresh_due_at`), so the refresh brings its German texts. The mark `user_version` stays `1`: it says the database was made by `0001_base.sql`, and `goose_db_version` says how far it is |
| `0003_plex_import.sql` | Import from Plex: `media_server_accounts.libraries_chosen_at`, `media_server_access.libraries`, the tables `media_library_choices` and `media_item_ignores`; every account whose servers were read keeps reading what it read (its choice is made from `media_library_access`); `notifications` is made anew with `import_ready` instead of `sync_ready` (rows of `sync_ready` become `import_ready`) |

The migrations before v0.4.0 (41 of them, three in Go) were folded into `0001_base.sql` in v0.4.0, when there were no users and no real data yet; the schema they made is the same. A database made by those migrations can't be brought up to date: the server leaves it alone and stops with the error "the database was created by an older version of Framepage (before v0.4.0)…" (`store.ErrOldDatabase`). Move the file aside (or, on the development stand, delete it) and start with a new database. From here on a change is a new migration after `0001_base.sql`; a migration merged into `main` is never edited.