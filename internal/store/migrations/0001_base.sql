-- +goose Up
-- The whole database as of v0.4.0, when the migrations before it were folded
-- into this one (docs/database.md describes every table). Later changes are
-- new migrations after it.

-- Settings of the instance (the TMDB key, sealed, and the like), one row per key.
CREATE TABLE app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
) STRICT;

-- Accounts. The first account is the administrator (created by the setup request).
CREATE TABLE accounts (
    -- AUTOINCREMENT: an id is never given again after its account is deleted,
    -- so a late "delete" from an old page can't hit a newer account.
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    email                TEXT NOT NULL UNIQUE,          -- stored lower-case
    display_name         TEXT NOT NULL DEFAULT '',      -- optional; '' = not set (clients show the e-mail)
    password_hash        TEXT NOT NULL,                 -- argon2id, PHC string
    role                 TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    created_at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    -- Interface preferences, so they follow the user to any device. locale
    -- NULL = not chosen yet (the browser language is used).
    locale               TEXT CHECK (locale IN ('ru', 'en')),
    theme                TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('system', 'light', 'dark')),
    last_sign_in_at      TEXT,                          -- NULL = never signed in
    -- NULL = not blocked; otherwise when the administrator blocked it. A
    -- blocked account keeps everything but can't sign in, and its tokens stop
    -- working until it is unblocked.
    blocked_at           TEXT,
    -- 0 until the user has answered which types of titles the library holds
    -- (after sign-up, or at the first sign-in of an account made otherwise).
    library_types_chosen INTEGER NOT NULL DEFAULT 0 CHECK (library_types_chosen IN (0, 1)),
    -- An administrator may look at the app as an ordinary user sees it; this
    -- changes only what clients show: the role and its rights stay.
    admin_view           INTEGER NOT NULL DEFAULT 1 CHECK (admin_view IN (0, 1))
) STRICT;

-- The types of titles an account's library holds.
CREATE TABLE account_library_types (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    type       TEXT NOT NULL CHECK (type IN ('movie', 'series', 'book', 'manga')),
    PRIMARY KEY (account_id, type)
) STRICT, WITHOUT ROWID;

-- A new account's library holds Movies and Series until it chooses. A type
-- added later is not in this list, so it starts turned off for everyone.
-- +goose StatementBegin
CREATE TRIGGER accounts_library_types_default AFTER INSERT ON accounts
BEGIN
    INSERT INTO account_library_types (account_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
-- +goose StatementEnd

-- Signed-in browsers and apps. device: the name an app sends when it signs
-- in (docs/development.md, "Sessions"); NULL for a browser's session.
CREATE TABLE sessions (
    id         TEXT PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    device     TEXT CHECK (device IS NULL OR length(device) BETWEEN 1 AND 64)
) STRICT;
CREATE INDEX sessions_account_id ON sessions (account_id);

-- Failed sign-ins per key, for the lockout.
CREATE TABLE login_attempts (
    key          TEXT PRIMARY KEY,
    failures     INTEGER NOT NULL,              -- failures in the current window
    window_start TEXT NOT NULL,                 -- when the first of them happened
    locked_until TEXT                           -- NULL = not locked
) STRICT;

-- Personal access tokens (stored as a hash).
CREATE TABLE access_tokens (
    -- AUTOINCREMENT: an id is never given again after its token is deleted,
    -- so a late "revoke" can't hit a newer token of the same user.
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id   INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    scopes       TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT
) STRICT;
CREATE INDEX access_tokens_account_id ON access_tokens (account_id);

-- One-time links an administrator makes to reset a password (stored as a hash).
CREATE TABLE password_resets (
    account_id INTEGER PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;

-- The shared catalog: one row per work (a movie, a series, a book or a
-- manga), shared by everyone who has it in their library.
CREATE TABLE titles (
    id                   INTEGER PRIMARY KEY,
    public_id            TEXT,                       -- unique, set for every row (internal/publicid)
    type                 TEXT NOT NULL,              -- 'movie', 'series', 'book' or 'manga'
    tmdb_id              INTEGER,                    -- movies and series
    openlibrary_id       INTEGER,                    -- books: the number of the Open Library work (OL81633W → 81633)
    anilist_id           INTEGER,                    -- manga: its id on AniList
    original_title       TEXT NOT NULL,
    original_language    TEXT NOT NULL DEFAULT '',
    release_date         TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD or ''
    year                 INTEGER,
    runtime              INTEGER,                    -- minutes
    -- Fallbacks (the English answer) for when title_texts has no value for a language.
    poster_path          TEXT NOT NULL DEFAULT '',   -- TMDB image path, e.g. /abc.jpg; a book's cover /olcover-123.jpg; a manga's /alcover-….jpg
    backdrop_path        TEXT NOT NULL DEFAULT '',
    vote_average         REAL,
    vote_count           INTEGER,
    countries            TEXT NOT NULL DEFAULT '[]', -- JSON array of ISO 3166-1 codes
    created_at           TEXT NOT NULL,
    refreshed_at         TEXT NOT NULL,              -- last time data came from the source
    -- imdb_id comes from TMDB at import (MDBList's fills it when TMDB had
    -- none); ratings_fetched_at is NULL until the ratings job asked about it.
    imdb_id              TEXT,
    ratings_fetched_at   TEXT,
    -- franchise_checked_at is NULL until the franchise was looked up; after
    -- that franchise_id NULL means "in no franchise".
    franchise_id         INTEGER REFERENCES franchises (id) ON DELETE SET NULL,
    franchise_checked_at TEXT,
    -- budget and revenue are US dollars, NULL when unknown. companies: JSON
    -- list of studio names in TMDB order. releases: JSON object, country code
    -- -> {"date": "YYYY-MM-DD", "certification": "16+"}. facts_checked_at is
    -- NULL until the movie was fetched with these fields.
    budget               INTEGER,
    revenue              INTEGER,
    companies            TEXT NOT NULL DEFAULT '[]',
    releases             TEXT NOT NULL DEFAULT '{}',
    facts_checked_at     TEXT,
    videos_checked_at    TEXT,                       -- NULL until fetched with its videos
    categories_set_at    TEXT,                       -- set when an administrator chose the categories by hand
    -- When the title is next refreshed from its source; the problem of the
    -- last refresh ('not_found', 'wrong_answer'), '' when it worked.
    refresh_due_at       TEXT NOT NULL DEFAULT '',
    refresh_error        TEXT NOT NULL DEFAULT '',
    refresh_failed_at    TEXT,                       -- NULL when refresh_error is ''
    UNIQUE (type, tmdb_id),
    UNIQUE (type, openlibrary_id),
    UNIQUE (type, anilist_id),
    CHECK (tmdb_id IS NOT NULL OR openlibrary_id IS NOT NULL OR anilist_id IS NOT NULL)
) STRICT;
CREATE UNIQUE INDEX titles_public_id ON titles (public_id);
CREATE INDEX titles_franchise ON titles (franchise_id);
CREATE INDEX titles_refresh_due ON titles (refresh_due_at);

-- What a title is called and says in each language.
CREATE TABLE title_texts (
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    lang          TEXT NOT NULL,
    title         TEXT NOT NULL,
    overview      TEXT NOT NULL DEFAULT '',
    genres        TEXT NOT NULL DEFAULT '[]',     -- JSON array of names
    poster_path   TEXT NOT NULL DEFAULT '',
    backdrop_path TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (title_id, lang)
) STRICT;

-- A title's categories (docs/title-categories.md): one or more of its type's set.
CREATE TABLE title_categories (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('live_action', 'animation', 'anime', 'documentary', 'fiction', 'non_fiction',
        'light_novel', 'manga', 'manhwa', 'manhua', 'manfra', 'oel_manga')),
    PRIMARY KEY (title_id, category)
) STRICT, WITHOUT ROWID;
CREATE INDEX title_categories_category ON title_categories (category, title_id);

-- Titles are found by their names (the original and each language's),
-- written by the app as it saves a title (ё as е). rowid = titles.id.
CREATE VIRTUAL TABLE titles_fts USING fts5 (
    names,
    tokenize = 'unicode61 remove_diacritics 2'
);

-- Each user's own choice of a title's poster, per language.
CREATE TABLE poster_choices (
    account_id  INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    title_id    INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    lang        TEXT NOT NULL,                  -- 'ru' or 'en'
    poster_path TEXT NOT NULL,                  -- TMDB image path, e.g. /abc.jpg
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (account_id, title_id, lang)
) STRICT;

-- Ratings from other sources (IMDb, Rotten Tomatoes, Metacritic), fetched
-- from MDBList by a background job.
CREATE TABLE title_ratings (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    source   TEXT NOT NULL CHECK (source IN ('imdb', 'tomatoes', 'popcorn', 'metacritic', 'metacriticuser')),
    value    REAL NOT NULL,                      -- imdb and metacriticuser 0-10, the others 0-100
    votes    INTEGER,                            -- NULL when unknown
    url      TEXT,                               -- the movie's page at the source, NULL when unknown
    PRIMARY KEY (title_id, source)
) STRICT;

-- TMDB collections a movie belongs to, with a snapshot of their movies.
CREATE TABLE franchises (
    id            INTEGER PRIMARY KEY,
    public_id     TEXT NOT NULL UNIQUE,          -- the id addresses and the API use (internal/publicid)
    tmdb_id       INTEGER NOT NULL UNIQUE,
    poster_path   TEXT NOT NULL DEFAULT '',      -- TMDB image path, '' if none
    backdrop_path TEXT NOT NULL DEFAULT '',
    fetched_at    TEXT NOT NULL
) STRICT;

CREATE TABLE franchise_texts (
    franchise_id INTEGER NOT NULL REFERENCES franchises (id) ON DELETE CASCADE,
    lang         TEXT NOT NULL,
    name         TEXT NOT NULL,
    overview     TEXT NOT NULL DEFAULT '',
    parts        TEXT NOT NULL,
    PRIMARY KEY (franchise_id, lang)
) STRICT;

-- Trailers and other videos of a title.
CREATE TABLE title_videos (
    title_id     INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    key          TEXT NOT NULL,
    lang         TEXT NOT NULL DEFAULT '',
    type         TEXT NOT NULL,
    name         TEXT NOT NULL,
    official     INTEGER NOT NULL DEFAULT 0,
    published_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (title_id, key)
) STRICT;
CREATE INDEX title_videos_key ON title_videos (key);

-- What only a series has.
CREATE TABLE series (
    title_id      INTEGER PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    status        TEXT NOT NULL DEFAULT '',   -- TMDB's: Returning Series, Ended, Canceled, In Production, Planned, Pilot
    kind          TEXT NOT NULL DEFAULT '',   -- TMDB's type: Scripted, Miniseries, Documentary, Reality, ...
    last_air_date TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD or ''
    next_air_date TEXT NOT NULL DEFAULT '',   -- the next episode's date, '' = none known
    season_count  INTEGER NOT NULL DEFAULT 0, -- regular seasons (Specials not counted)
    episode_count INTEGER NOT NULL DEFAULT 0, -- regular episodes
    networks      TEXT NOT NULL DEFAULT '[]'  -- JSON list of names
) STRICT;

CREATE TABLE seasons (
    id            INTEGER PRIMARY KEY,
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    number        INTEGER NOT NULL,           -- 0 = Specials
    tmdb_id       INTEGER NOT NULL DEFAULT 0,
    air_date      TEXT NOT NULL DEFAULT '',
    episode_count INTEGER NOT NULL DEFAULT 0,
    vote_average  REAL,
    UNIQUE (title_id, number)
) STRICT;

CREATE TABLE season_texts (
    season_id   INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    lang        TEXT NOT NULL,
    name        TEXT NOT NULL DEFAULT '',
    overview    TEXT NOT NULL DEFAULT '',
    poster_path TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (season_id, lang)
) STRICT;

CREATE TABLE episodes (
    id            INTEGER PRIMARY KEY,
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    number        INTEGER NOT NULL,
    tmdb_id       INTEGER NOT NULL UNIQUE,
    air_date      TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD, '' = not known yet
    runtime       INTEGER,                    -- minutes
    still_path    TEXT NOT NULL DEFAULT '',   -- a 16:9 picture from the episode
    vote_average  REAL,
    vote_count    INTEGER,
    kind          TEXT NOT NULL DEFAULT '',   -- TMDB's episode_type: standard, finale, mid_season
    UNIQUE (title_id, season_number, number)
) STRICT;

CREATE TABLE episode_texts (
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    lang       TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    overview   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (episode_id, lang)
) STRICT;

-- What only a book has: Open Library's subjects, as it gives them. The
-- categories and the subjects a page shows are worked out of them in Go.
CREATE TABLE books (
    title_id INTEGER PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    subjects TEXT NOT NULL DEFAULT '[]'           -- JSON list
) STRICT;

-- What only a manga has, as AniList gives it.
CREATE TABLE manga (
    title_id      INTEGER PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    format        TEXT NOT NULL,                  -- 'manga' or 'one_shot'
    publication   TEXT NOT NULL DEFAULT '',       -- 'finished', 'releasing', 'not_yet_released', 'cancelled', 'hiatus' or ''
    chapters      INTEGER,
    volumes       INTEGER,
    title_romaji  TEXT NOT NULL DEFAULT '',
    title_english TEXT NOT NULL DEFAULT '',
    title_native  TEXT NOT NULL DEFAULT '',
    end_year      INTEGER,
    genres        TEXT NOT NULL DEFAULT '[]',     -- JSON list
    tags          TEXT NOT NULL DEFAULT '[]',     -- JSON list, the best fitting first, without spoilers
    popularity    INTEGER NOT NULL DEFAULT 0      -- AniList's count of users who have it on a list
) STRICT;

-- People are a shared catalog like titles: one row per person, whichever
-- titles they are on.
CREATE TABLE people (
    id             INTEGER PRIMARY KEY,
    public_id      TEXT NOT NULL UNIQUE,          -- the id addresses and the API use (internal/publicid)
    tmdb_id        INTEGER UNIQUE,                -- a person from TMDB
    openlibrary_id INTEGER UNIQUE,                -- an author from Open Library (OL19981A → 19981)
    anilist_id     INTEGER UNIQUE,                -- a manga's author or artist from AniList
    wikidata_id    TEXT NOT NULL DEFAULT '',      -- "Q39829": ties TMDB's person and Open Library's author
    profile_path   TEXT NOT NULL DEFAULT '',      -- TMDB image path of the photo, /olphoto-123.jpg or /alstaff-….jpg; '' if none
    known_for      TEXT NOT NULL DEFAULT '',      -- TMDB department: Acting, Directing...
    -- Filled when the person's own page is first opened (details_at is NULL until then).
    birthday       TEXT NOT NULL DEFAULT '',      -- YYYY-MM-DD or ''
    deathday       TEXT NOT NULL DEFAULT '',
    place_of_birth TEXT NOT NULL DEFAULT '',
    imdb_id        TEXT NOT NULL DEFAULT '',
    details_at     TEXT,                          -- when TMDB's details were fetched
    books_at       TEXT,                          -- when Open Library's author and books were fetched
    manga_at       TEXT,                          -- when AniList's person and their manga were fetched
    created_at     TEXT NOT NULL,
    CHECK (tmdb_id IS NOT NULL OR openlibrary_id IS NOT NULL OR anilist_id IS NOT NULL)
) STRICT;
CREATE INDEX people_wikidata ON people (wikidata_id) WHERE wikidata_id <> '';
CREATE INDEX people_imdb ON people (imdb_id) WHERE imdb_id <> '';

CREATE TABLE person_texts (
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    lang      TEXT NOT NULL,
    name      TEXT NOT NULL,
    biography TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (person_id, lang)
) STRICT;

-- People are searched by their names in every language. The index follows
-- person_texts by itself: its triggers write a person's row again whenever
-- one of their names is added, changed or removed (a person deleted takes
-- their names, and with them the row). rowid = people.id.
CREATE VIRTUAL TABLE people_fts USING fts5 (
    names,
    tokenize = 'unicode61 remove_diacritics 2'
);

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_insert AFTER INSERT ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid = NEW.person_id;
    INSERT INTO people_fts (rowid, names)
    SELECT NEW.person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id = NEW.person_id HAVING count(*) > 0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_update AFTER UPDATE OF name, person_id ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid IN (OLD.person_id, NEW.person_id);
    INSERT INTO people_fts (rowid, names)
    SELECT person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id IN (OLD.person_id, NEW.person_id) GROUP BY person_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_delete AFTER DELETE ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid = OLD.person_id;
    INSERT INTO people_fts (rowid, names)
    SELECT OLD.person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id = OLD.person_id HAVING count(*) > 0;
END;
-- +goose StatementEnd

-- Who is on a title and who made it. A series has three sets, all with the
-- series' title_id: its own (season_id and episode_id NULL), each season's
-- (season_id) and each episode's guest stars and crew (episode_id).
CREATE TABLE credits (
    id         INTEGER PRIMARY KEY,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE RESTRICT,
    kind       TEXT NOT NULL CHECK (kind IN ('cast', 'crew')),
    department TEXT NOT NULL,                     -- Acting for cast; TMDB's department for crew
    job        TEXT NOT NULL,                     -- Actor for cast; TMDB's English job name for crew
    position   INTEGER NOT NULL,                  -- billing order for cast; the order in TMDB's list for crew
    episodes   INTEGER,                           -- how many episodes a person is in (series only; NULL for movies)
    season_id  INTEGER REFERENCES seasons (id) ON DELETE CASCADE,
    episode_id INTEGER REFERENCES episodes (id) ON DELETE CASCADE
) STRICT;
CREATE INDEX credits_title ON credits (title_id, kind, position);
CREATE INDEX credits_person ON credits (person_id);
CREATE INDEX credits_season ON credits (season_id, kind, position) WHERE season_id IS NOT NULL;
CREATE INDEX credits_episode ON credits (episode_id, kind, position) WHERE episode_id IS NOT NULL;

CREATE TABLE credit_texts (
    credit_id INTEGER NOT NULL REFERENCES credits (id) ON DELETE CASCADE,
    lang      TEXT NOT NULL,
    character TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (credit_id, lang)
) STRICT;

-- A person's filmography as TMDB lists it, taken when their page is first
-- opened: a snapshot.
CREATE TABLE person_filmography (
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    lang       TEXT NOT NULL,
    items      TEXT NOT NULL,                     -- JSON list of the credits, see store.FilmographyItem
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (person_id, lang)
) STRICT;

-- An author's books as Open Library lists them, taken when the author's page
-- is first opened: a snapshot, like person_filmography.
CREATE TABLE person_books (
    person_id  INTEGER PRIMARY KEY REFERENCES people (id) ON DELETE CASCADE,
    items      TEXT NOT NULL,                     -- JSON list, see store.PersonBook
    fetched_at TEXT NOT NULL
) STRICT;

-- A person's manga as AniList lists them, taken when their page is first
-- opened: a snapshot, like person_books.
CREATE TABLE person_manga (
    person_id  INTEGER PRIMARY KEY REFERENCES people (id) ON DELETE CASCADE,
    items      TEXT NOT NULL,                     -- JSON list, see store.PersonManga
    fetched_at TEXT NOT NULL
) STRICT;

-- A user's library: one row per title in it.
CREATE TABLE library_entries (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    status     TEXT NOT NULL CHECK (status IN ('planning', 'watching', 'paused', 'completed', 'dropped')),
    rating     INTEGER CHECK (rating BETWEEN 1 AND 20), -- half points: 15 = 7.5 of 10
    added_at   TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (account_id, title_id)
) STRICT;
CREATE INDEX library_entries_account_added ON library_entries (account_id, added_at DESC);

-- The episodes a user has ticked as watched.
CREATE TABLE episode_watches (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    watched_at TEXT NOT NULL,
    PRIMARY KEY (account_id, episode_id)
) STRICT;
CREATE INDEX episode_watches_episode ON episode_watches (episode_id);

-- Media servers (Plex now): the accounts users link, the servers those
-- accounts can open, and the libraries on them each account can open
-- (docs/media-servers.md, "Data model"). Tokens are stored only encrypted
-- with secret.key (internal/secret), like the TMDB key.

-- An account on a media service (a plex.tv account), linked by one user.
CREATE TABLE media_server_accounts (
    -- AUTOINCREMENT: an id is never given again, so a late "disconnect"
    -- from an old page can't hit a newer link.
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    kind         TEXT NOT NULL CHECK (kind IN ('plex')),
    -- The service's id of the account (the plex.tv user id; for a Plex Home
    -- profile, the profile's own id).
    external_id  TEXT NOT NULL,
    name         TEXT NOT NULL,
    account_id   INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    -- When the user connected it (a new sign-in of the same user keeps it).
    linked_at    TEXT NOT NULL,
    -- The account's own token (plex.tv), sealed.
    token_sealed TEXT NOT NULL,
    -- When the servers and libraries were last read with this account.
    checked_at   TEXT,
    -- token_invalid: the service refused the token; sign in again.
    error        TEXT CHECK (error IN ('token_invalid')),
    created_at   TEXT NOT NULL,
    -- When the account's servers and libraries were last read and scanned
    -- (the hourly sync or "Sync now").
    synced_at    TEXT,
    -- 1 while the first read after connecting runs: no suggestion is made
    -- for the user until it ends, then the bell says they are ready.
    first_read   INTEGER NOT NULL DEFAULT 0 CHECK (first_read IN (0, 1))
) STRICT;
CREATE UNIQUE INDEX media_server_accounts_external ON media_server_accounts (kind, external_id);
CREATE INDEX media_server_accounts_account ON media_server_accounts (account_id);

-- A media server some linked account can open.
CREATE TABLE media_servers (
    id                            INTEGER PRIMARY KEY AUTOINCREMENT,
    kind                          TEXT NOT NULL CHECK (kind IN ('plex')),
    -- Plex's machineIdentifier: the server's stable id.
    machine_id                    TEXT NOT NULL,
    name                          TEXT NOT NULL,
    -- The linked account that owns the server, when it is linked.
    owner_media_server_account_id INTEGER REFERENCES media_server_accounts (id) ON DELETE SET NULL,
    -- When any account last reached it.
    last_seen_at                  TEXT,
    UNIQUE (kind, machine_id)
) STRICT;

-- Which linked account can open which server, and how.
CREATE TABLE media_server_access (
    server_id               INTEGER NOT NULL REFERENCES media_servers (id) ON DELETE CASCADE,
    media_server_account_id INTEGER NOT NULL REFERENCES media_server_accounts (id) ON DELETE CASCADE,
    -- The server's accessToken for this account, sealed.
    token_sealed            TEXT,
    -- The address that answered (NULL while none did).
    connection              TEXT,
    connection_type         TEXT CHECK (connection_type IN ('local', 'remote', 'relay')),
    checked_at              TEXT NOT NULL,
    -- Why the server can't be read with this account, NULL when it can.
    error                   TEXT CHECK (error IN ('unreachable', 'address_not_allowed', 'wrong_server', 'token_refused')),
    -- Where the poll goes on from, one per read: the newest lastViewedAt of
    -- the account's movies and of its episodes, the newest lastRatedAt of its
    -- movies and of its shows, and, on the owner's access, the newest
    -- viewedAt of the server's history. NULL: never read, so everything is
    -- read (the whole history on the first poll).
    movie_viewed_cursor     TEXT,
    episode_viewed_cursor   TEXT,
    movie_rated_cursor      TEXT,
    show_rated_cursor       TEXT,
    history_cursor          TEXT,
    polled_at               TEXT,                -- when the poll last read the server with this account
    full_checked_at         TEXT,                -- when the daily check last read it (NULL: not yet)
    error_since             TEXT,                -- since when the access has its error, NULL with none
    PRIMARY KEY (server_id, media_server_account_id)
) STRICT;
CREATE INDEX media_server_access_media_server_account ON media_server_access (media_server_account_id);

-- A library on a server.
CREATE TABLE media_libraries (
    server_id  INTEGER NOT NULL REFERENCES media_servers (id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    uuid       TEXT NOT NULL,
    title      TEXT NOT NULL,
    type       TEXT NOT NULL CHECK (type IN ('movie', 'show')),
    scanned_at TEXT,
    synced_at  TEXT,                              -- when every item of it was last read (a scan that ended)
    PRIMARY KEY (server_id, key)
) STRICT;

-- Which linked account can open which library.
CREATE TABLE media_library_access (
    server_id               INTEGER NOT NULL,
    library_key             TEXT NOT NULL,
    media_server_account_id INTEGER NOT NULL,
    PRIMARY KEY (server_id, library_key, media_server_account_id),
    FOREIGN KEY (server_id, library_key) REFERENCES media_libraries (server_id, key) ON DELETE CASCADE,
    FOREIGN KEY (server_id, media_server_account_id) REFERENCES media_server_access (server_id, media_server_account_id) ON DELETE CASCADE
) STRICT;
CREATE INDEX media_library_access_media_server_account ON media_library_access (media_server_account_id);

-- What is on the media servers: every movie, show and episode of the
-- libraries Framepage reads, with the ids the server gave it and how it was
-- matched to TMDB (docs/media-servers.md, "Data model" and "Sync rules").
-- Nothing here is personal; the catalog (titles) is not touched.
CREATE TABLE media_server_items (
    id           INTEGER PRIMARY KEY,
    server_id    INTEGER NOT NULL,
    library_key  TEXT NOT NULL,
    -- The server's id of the item (Plex's ratingKey); a new one when the
    -- item is removed and added again.
    external_key TEXT NOT NULL,
    type         TEXT NOT NULL CHECK (type IN ('movie', 'show', 'episode')),
    -- The server's own id of what the item is ("plex://movie/…", "local://3").
    guid         TEXT NOT NULL,
    -- TMDB's id: the server's (match 'ids') or the one matching found. For
    -- an episode, TMDB's id of the episode as the server gave it.
    tmdb_id      INTEGER,
    imdb_id      TEXT,
    tvdb_id      INTEGER,
    title        TEXT NOT NULL,
    year         INTEGER,
    -- A movie's file on the server, shown when it is not matched.
    file         TEXT,
    -- An episode: its show (an item of the same server), season and number.
    show_item_id INTEGER REFERENCES media_server_items (id) ON DELETE CASCADE,
    season       INTEGER,
    number       INTEGER,
    -- How a movie or a show was matched: ids (the server's TMDB id), found
    -- (its IMDb or TVDB id through TMDB), search (title, type and year), none
    -- (not matched). NULL: not tried yet (and always for an episode).
    match        TEXT CHECK (match IN ('ids', 'found', 'search', 'none')),
    -- Why it is not matched: no_ids (no ids and nothing found by title),
    -- unknown_id (TMDB doesn't know the ids it has), no_year (found by title,
    -- but without a year nothing is linked), several (several titles fit).
    match_reason TEXT CHECK (match_reason IN ('no_ids', 'unknown_id', 'no_year', 'several')),
    -- The candidates TMDB offered, JSON: [{"title": "Solaris", "year": 1972}].
    match_hint   TEXT,
    matched_at   TEXT,
    added_at     TEXT,
    -- The last scan that saw it; a scan deletes what it didn't see.
    seen_at      TEXT NOT NULL,
    UNIQUE (server_id, external_key),
    FOREIGN KEY (server_id, library_key) REFERENCES media_libraries (server_id, key) ON DELETE CASCADE
) STRICT;
CREATE INDEX media_server_items_library ON media_server_items (server_id, library_key);
CREATE INDEX media_server_items_show ON media_server_items (show_item_id) WHERE show_item_id IS NOT NULL;
CREATE INDEX media_server_items_to_match ON media_server_items (id) WHERE match IS NULL AND type <> 'episode';
CREATE INDEX media_server_items_tmdb ON media_server_items (type, tmdb_id) WHERE tmdb_id IS NOT NULL;

-- What a linked account did with an item.
CREATE TABLE media_server_item_states (
    media_server_account_id INTEGER NOT NULL REFERENCES media_server_accounts (id) ON DELETE CASCADE,
    item_id                 INTEGER NOT NULL REFERENCES media_server_items (id) ON DELETE CASCADE,
    -- How many times it counts as watched (Plex's viewCount).
    view_count              INTEGER NOT NULL DEFAULT 0,
    last_viewed_at          TEXT,
    -- Where a play in progress stopped, in milliseconds; 0 when none.
    view_offset             INTEGER NOT NULL DEFAULT 0,
    -- The item's length in milliseconds, NULL when the server didn't say.
    duration                INTEGER,
    -- The account's rating, 0 to 10 (halves kept); NULL when none.
    rating                  REAL,
    rated_at                TEXT,
    checked_at              TEXT NOT NULL,
    -- When a change for the user's library (a play, progress) or a rating
    -- was seen. Cleared once the title's suggestions are made; kept while
    -- they can't be made yet.
    library_event_at        TEXT,
    rating_event_at         TEXT,
    PRIMARY KEY (media_server_account_id, item_id)
) STRICT;
CREATE INDEX media_server_item_states_item ON media_server_item_states (item_id);
CREATE INDEX media_server_item_states_to_check ON media_server_item_states (media_server_account_id) WHERE rating IS NOT NULL OR view_offset > 0;
CREATE INDEX media_server_item_states_events ON media_server_item_states (media_server_account_id)
    WHERE library_event_at IS NOT NULL OR rating_event_at IS NOT NULL;

-- The user's watch history read from the media servers.
CREATE TABLE watch_events (
    id                INTEGER PRIMARY KEY,
    account_id        INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    title_type        TEXT NOT NULL CHECK (title_type IN ('movie', 'series')),
    -- The movie's or the series' TMDB id; NULL while the item (or an
    -- episode's show) is not matched: filled when it is.
    tmdb_id           INTEGER,
    -- An episode: TMDB's id of the episode (when the server gave one), its
    -- season and number.
    episode_tmdb_id   INTEGER,
    season            INTEGER,
    number            INTEGER,
    watched_at        TEXT NOT NULL,
    source            TEXT NOT NULL CHECK (source IN ('plex')),
    server_id         INTEGER REFERENCES media_servers (id) ON DELETE SET NULL,
    -- Copied, so the row keeps them after the server is gone and comes back
    -- under a new id (a user who disconnects and connects again).
    server_machine_id TEXT NOT NULL,
    server_name       TEXT NOT NULL,
    -- The item's key on the server when the play was read (Plex's ratingKey).
    item_key          TEXT,
    -- Counted from the state: the viewCount this play reached. NULL for a
    -- play read only from the history.
    play_number       INTEGER,
    -- What the play was read as: "h:<history row id>", or
    -- "rk:<ratingKey>:<viewCount>" when counted from the state.
    external_key      TEXT NOT NULL,
    UNIQUE (account_id, server_machine_id, external_key)
) STRICT;
CREATE INDEX watch_events_title ON watch_events (account_id, title_type, tmdb_id, watched_at);
CREATE INDEX watch_events_item ON watch_events (account_id, server_machine_id, item_key, play_number);
CREATE INDEX watch_events_unmatched ON watch_events (server_machine_id, item_key) WHERE tmdb_id IS NULL;

-- Titles the user removed from the library, so a media server doesn't
-- suggest them again for older events.
CREATE TABLE library_removals (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    removed_at TEXT NOT NULL,
    PRIMARY KEY (account_id, title_id)
) STRICT;

-- What waits in the bell besides the suggestions.
CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('sync_ready', 'plex_signin', 'server_down')),
    ref_id     INTEGER,
    created_at TEXT NOT NULL,
    done_at    TEXT
) STRICT;
CREATE INDEX notifications_waiting ON notifications (account_id, created_at) WHERE done_at IS NULL;

-- What a media server would change in a user's library, waiting for the
-- user's answer.
CREATE TABLE media_suggestions (
    -- AUTOINCREMENT: an id is never used again, so an answer to a deleted
    -- suggestion ({id, version}) can never reach a new one.
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    -- library: add the title, add it again or change its status, with the
    -- episodes to tick; rating: copy, change or remove the rating.
    kind       TEXT NOT NULL CHECK (kind IN ('library', 'rating')),
    -- JSON: {"status": "watching", "episodes": [episode ids]} for library,
    -- {"rating": 14} (half points, 1 to 20) or {"rating": null} ("remove")
    -- for rating.
    proposal   TEXT NOT NULL CHECK (json_valid(proposal)),
    server_id  INTEGER REFERENCES media_servers (id) ON DELETE SET NULL,
    event_at   TEXT NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1,
    state      TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'accepted', 'declined')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    decided_at TEXT
) STRICT;
CREATE UNIQUE INDEX media_suggestions_open ON media_suggestions (account_id, title_id, kind) WHERE state = 'open';
CREATE INDEX media_suggestions_decided ON media_suggestions (account_id, title_id, kind, event_at) WHERE state <> 'open';

-- The mark of a database made by this migration: the server refuses a
-- database that has tables but not this mark (one made by the migrations
-- before v0.4.0), see store.checkBaseline.
PRAGMA user_version = 1;
