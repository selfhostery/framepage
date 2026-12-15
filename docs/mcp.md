# MCP: Framepage for AI assistants

> **Status: built.** The endpoint and the ten tools (six for movies, four more for books) work (code: `internal/mcptools` and `internal/server/mcp.go`), and tokens are made on the **Access tokens** screen in Settings (`web/src/components/TokensSection.tsx`).

Framepage speaks the [Model Context Protocol](https://modelcontextprotocol.io) (MCP), so an AI assistant — Claude Code, Claude Desktop, Cursor and others — can work with **your own library** on your server: "what are my highest-rated movies?", "add Arrival to my library", "I watched Dune, 8 out of 10".

## Principles

- **The same rules as the web app.** MCP is one more client of the same server. Its tools call the same service (`internal/catalog`) as the HTTP handlers, so every rule — private libraries, the shared catalog, *a movie you plan to watch has no rating* — holds without being written twice.
- **Your account, nothing more.** An assistant acts as the user whose token it holds: their library only. There are no administrator tools, and an administrator's token is no stronger than anyone else's.
- **Built in.** The MCP endpoint is part of the Framepage server: nothing extra to run or host.
- **Fast.** Like the web app, a tool reads the local database. TMDB is called only where the web app would call it too: searching, and the first time a movie the catalog doesn't have is opened.

## How it connects

| | |
|---|---|
| Endpoint | `POST /mcp` on the Framepage server, e.g. `https://framepage.example.com/mcp` |
| Transport | [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports), **stateless**: every request stands on its own, the server keeps no MCP sessions (the protocol version 2026-07-28 requires it, and nothing in Framepage needs the server to call the client back). Answers are plain JSON. |
| Protocol versions | what the SDK supports: 2026-07-28 and the earlier ones (2025-11-25, 2025-06-18, …) |
| Authentication | `Authorization: Bearer <personal access token>` on every request; nothing else (cookies are ignored) |
| Library | the official Go SDK, [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk) (`mcp`, `auth`) |

`/mcp` is not under `/api/`: it is a different protocol, with its own error format (JSON-RPC). It is not part of `api/openapi.yaml`; this document describes it.

## Personal access tokens

An assistant signs in with a **personal access token** that the user creates in the web app (**Settings → Access tokens**). The screen lists the tokens (name, permissions, created, expires, last used; an expired one is marked), makes a new one (name, *Read only* or *Read and change*, expiry) and revokes one after a question. A new token is shown **once**, in a highlighted box with a *Copy* button and the setup for Claude Code below; it is kept only in the page's memory, never in a cache or storage, and is gone after *Done* or a reload. The same endpoints serve other clients (below).

- **Shown once.** The token is shown only right after it is created; the server keeps only its SHA-256 (like session tokens). A lost token is deleted and a new one made.
- **Format:** `fpat_` + 43 characters (32 random bytes, base64url), e.g. `fpat_3q2-…`. The prefix tells people and secret scanners what it is.
- **Name** (required, up to 100 characters), so the user knows which assistant has which token: "Claude Code on the laptop".
- **Permissions (scopes):** `read` — search, movie details, library; `write` — also add, change and remove entries in my library. A token has `read`, or `read` and `write`.
- **Expiry:** 30 days, 90 days (the default), a year, or never. An expired token stops working and stays listed as expired until deleted.
- **Last used:** the list shows when each token was last used (updated at most once an hour, so using a token doesn't write to the database on every request).
- **Revoke:** deleting a token stops it at once.
- **At most 25 tokens** per account.
- **Only a signed-in browser makes tokens.** The endpoints that create, list and delete tokens need a normal session; a token can't create other tokens.
- Tokens are for MCP now; the Android app and the Telegram bot will use the same tokens later (with the scopes they need).

Endpoints (built; in `api/openapi.yaml`), all for the signed-in user only:

| | |
|---|---|
| `GET /api/me/tokens` | the user's tokens: id, name, scopes, created, expires, last used (never the token or its hash) |
| `POST /api/me/tokens` `{name, scopes, expiresInDays}` | 201 with the token **once**, plus the same fields |
| `DELETE /api/me/tokens/{id}` | revoke |

A request to `/mcp` without a token, or with an unknown, expired or deleted one, gets **401** with `WWW-Authenticate: Bearer` and the server's usual JSON error, code `unauthenticated`. A token's scopes decide which tools exist: a `read`-only token is never shown the write tools (`add_to_library`, `update_my_movie`, `remove_from_library`), so there is nothing to refuse. The user behind the token is read from the database on every request, so a deleted account stops working at once too.

**A blocked account's tokens don't work.** While the administrator has the account blocked, every request with its tokens gets **403** with the server's JSON error, code `account_blocked` ("this account is blocked; contact the administrator"), and no `WWW-Authenticate`: a new token wouldn't help. The tokens are not deleted: after the administrator unblocks the account the same tokens work again. The user's library and everything else stay as they were.

## Tools

Fourteen tools (nine for a `read`-only token): the movie tools, the book tools, the manga tools, and `add_to_library` and `remove_from_library` for all three. Their names are verbs about *my library*, so a model picks the right one without guessing; each description says when to use it and where its ids come from. Every tool answers with **structured content** (a JSON object with a schema) and a short text summary for clients that only show text.

| Tool | Scope | Annotations | What it does |
|---|---|---|---|
| `search_movies` | read | read-only | Finds movies by title, the same way the web app's search does |
| `get_movie` | read | idempotent (imports a new movie into the shared catalog) | Everything about one movie, and my status and rating |
| `list_my_movies` | read | read-only | My library, filtered by status and sorted |
| `add_to_library` | write | not read-only | Puts a movie in my library with a status |
| `update_my_movie` | write | destructive (moving a rated movie to `planning` removes its rating) | Changes the status and/or the rating of a movie in my library |
| `remove_from_library` | write | destructive | Takes a movie, a book or a manga out of my library |
| `search_books` | read | read-only | Finds books by title (Open Library also by author): the catalog, then Open Library |
| `get_book` | read | idempotent (imports a new book into the shared catalog) | Everything about one book, and my status and rating |
| `list_my_books` | read | read-only | My books, filtered by status and sorted |
| `update_my_book` | write | destructive (moving a rated book to `planning` removes its rating) | Changes the status and/or the rating of a book in my library |
| `search_manga` | read | read-only | Finds manga by title (English, romaji or the original): the catalog, then AniList |
| `get_manga` | read | idempotent (imports a new manga into the shared catalog) | Everything about one manga, and my status and rating |
| `list_my_manga` | read | read-only | My manga, filtered by status and sorted |
| `update_my_manga` | write | destructive (moving a rated manga to `planning` removes its rating) | Changes the status and/or the rating of a manga in my library |

`add_to_library` also puts a book or a manga in my library: the id tells which.

**Library types.** The movie tools are there while the user's library holds movies, the book tools while it holds books, the manga tools while it holds manga (Settings → **Library**); `add_to_library` and `remove_from_library` while it holds any of them, and they refuse an id of a type that is turned off, saying so. Their descriptions name only what is on. While the library holds none of them, the server offers **no tools** at all: `tools/list` answers an empty list, a call to any of them is an unknown tool, and the server's `instructions` say why ("The user's library in Framepage holds no movies, books or manga…"), so the assistant can tell the user. The choice is read with the user on every request: turned on again, the tools are back at once, with the user's library as it was. Series have no tools yet.

**Caching.** The list results (`tools/list` and the other results that carry `ttlMs` and `cacheScope`) are marked `cacheScope: "private"`: what they offer depends on the account (library types) and the token (scope), so a shared cache must never serve one user's answer to another. The SDK's default, `public`, is overridden for every result (`privateCache` in `internal/mcptools/tools.go`).

The write tools are not marked idempotent, on purpose: a client may repeat an idempotent call by itself (after a dropped connection, say), and if the library changed in between — the movie added again in the web app — a repeated removal or change would undo that.

### Movie ids

Every movie in a tool result has an **`id`**: the movie's public id, the same one the web app and the API use (`/movies/2cdmka5azc`, see [`internal/publicid`](../internal/publicid/publicid.go)). Tools that act on a movie take that `id`.

A search can return movies that aren't in the catalog yet. Their `id` works all the same: a public id encodes the movie's TMDB id, so `get_movie` or `add_to_library` with it imports the movie, as opening it in the web app does. The model sees one kind of id and no TMDB numbers, and an id never goes stale. A book's `id` works the same way with its Open Library work (`search_books` → `get_book` or `add_to_library` imports it); a movie tool given a book's id, or the other way round, answers that the id is unknown.

### `search_movies`

- **Input:** `query` (string, required), `limit` (1–20, default 10).
- **Output:** `results`: `id`, `title`, `original_title`, `year`, `my_status` (`null` when not in my library). The catalog's matches come first (my own first of all), then TMDB's, without repeats — the order of the web app's search. Without a TMDB key only the catalog is searched; if TMDB can't be reached the catalog's matches are returned with a note in the text.
- **Description (for the model):** "Search for movies by title (any language). Use it to find a movie's id before get_movie or add_to_library. Results include whether each movie is already in the user's library."

### `get_movie`

- **Input:** `id`.
- **Output:** `id`, `title`, `original_title`, `year`, `release_date`, `runtime_minutes`, `directors`, `genres`, `overview`, `tmdb_rating` (0–10) and `tmdb_votes`, `imdb_id` and `ratings` (`imdb`, `rotten_tomatoes_critics`, `rotten_tomatoes_audience`, `metacritic_critics`, `metacritic_users`, each `{value, votes}` or `null`, and `rotten_tomatoes_url`, `metacritic_url`: they are `null` until the server has fetched them, and when a source has none), `page_url` (the movie's page in the web app), `my_entry`: `status`, `rating`, `added_at` (or `null`), and `on_my_servers`: the user's media servers that have the movie (`name`, `kind`, `url` that opens it there), `[]` when none, and also when the server can't be sure the user may open it (the answer says "On the user's server: …" when there is one); `server_rating`: the user's rating in Plex (the newest over their servers) or `null`; `times_watched` and `last_watched_at`: the plays the user's media servers reported (0 and `null` when none). The text says "Rated 8 in Plex." and "Watched 3 time(s) per the user's media servers, last on 2025-03-12." when there are any. They are information only: `my_entry` is the user's own.
- The first time anyone opens a movie the catalog doesn't have yet, it is imported, exactly as in the web app. That is a change to the shared catalog (never to anyone's library), so the tool is not marked read-only; it needs only the `read` scope.

### `list_my_movies`

- **Input:** `status` (`all` (default), `planning`, `watching`, `completed`, `dropped`), `sort` (`added` (default, newest first), `title`, `year`, `rating`, `activity` (the last action first)), `limit` (1–100, default 50), `offset`.
- **Output:** `items` (`id`, `title`, `year`, `status`, `rating`, `added_at`), `total` (matching the filter) and `counts` per status over the whole library — so "how many movies have I watched?" needs no paging.

### `add_to_library`

- **Input:** `id` (a movie's, a book's or a manga's), `status` (`planning` (default), `watching`, `completed`, `dropped`; a book or a manga also `paused`). A status the title's type doesn't have is refused before anything is imported.
- **Output:** the entry (`status`, `rating`, `added_at`) and `added` (`false` if the title was already in the library — it is left as it is, as in the web app).

### `update_my_movie`

- **Input:** `id`, and at least one of `status` and `rating` (0.5 to 10 in steps of 0.5, or `null` to remove it).
- **Output:** the entry after the change.
- The web app's rule holds: a movie on *Plan to watch* (`planning`) has no rating. Rating it is refused with an explanation; moving a rated movie to `planning` removes the rating — the description tells the model to confirm that with the user first, as the web app asks.

### `remove_from_library`

- **Input:** `id` (a movie's, a book's or a manga's).
- **Output:** the removed entry (`status`, `rating`, `added_at`), so the model can tell the user what was removed and put it back with `add_to_library` and `update_my_movie` (a book: `update_my_book`, a manga: `update_my_manga`) if asked. The entry put back gets a new `added_at`: the date the movie was first added can't be restored through MCP (the web app's *Undo* can, right after removing).

### `search_books`

- **Input:** `query` (string, required: a title or an author), `limit` (1–20, default 10).
- **Output:** `results`: `id`, `title`, `authors`, `year` (of first publication), `my_status` (`null` if not in my library). Books of the catalog come first, then Open Library's (one request; without it, the answer says only the catalog was searched).

### `get_book`

- **Input:** `id`.
- **Output:** `id`, `title`, `original_title`, `year`, `authors`, `subjects` (the ones worth showing), `overview`, `page_url` (`/books/{id}` in the web app), `my_entry` (or `null`). The first open of a book the catalog doesn't have imports it from Open Library, as in the web app; later opens read the database.

### `list_my_books`

- **Input:** `status` (`all` (default), `planning`, `watching`, `paused`, `completed`, `dropped`), `sort`, `limit`, `offset` as `list_my_movies`.
- **Output:** `items` (`id`, `title`, `authors`, `year`, `status`, `rating`, `added_at`), `total` and `counts` per status.

### `update_my_book`

- **Input:** `id`, and at least one of `status` (a book's five) and `rating` (0.5 to 10 in steps of 0.5, or `null`).
- **Output:** the entry after the change. As with movies, a book on `planning` (*Want to read*) has no rating.

### `search_manga`

- **Input:** `query` (string, required: a title in English, romaji or the original), `limit` (1–20, default 10).
- **Output:** `results`: `id`, `title`, `creators` (the author and the artist), `year` (it started), `my_status`. The catalog's manga and AniList's as one ranked list (one request; without it, the answer says only the catalog was searched). A light novel is a book, not a manga.

### `get_manga`

- **Input:** `id`.
- **Output:** `id`, `title`, `title_romaji`, `title_native`, `creators` (`name`, `job`: Story, Art or Story & Art), `format`, `publication`, `start_year`, `end_year`, `chapters`, `volumes`, `categories`, `genres`, `tags`, `overview`, `page_url` (`/manga/{id}`), `my_entry` (or `null`). The first open of a manga the catalog doesn't have imports it from AniList.

### `list_my_manga`

- **Input:** as `list_my_books`.
- **Output:** `items` (`id`, `title`, `creators`, `year`, `status`, `rating`, `added_at`), `total` and `counts` per status.

### `update_my_manga`

- **Input:** `id`, and at least one of `status` (a manga's five, as a book's) and `rating`.
- **Output:** the entry after the change. A manga on `planning` (*Plan to read*) has no rating.

### Language, statuses, errors

- **Language:** titles, genres and overviews come in the language of the user's account (**Settings → Language**), English when none is chosen.
- **Statuses** are the API's: `planning` (*Plan to watch*), `watching` (*Watching*), `completed` (*Watched*), `dropped` (*Dropped*); a movie is never `paused`. A book has the series' five codes, named for reading: `planning` (*Want to read*), `watching` (*Reading*), `paused` (*Paused*), `completed` (*Read*), `dropped` (*Dropped*); the book tools' descriptions say so to the model.
- **Errors a model can act on** — an unknown id, a movie not in the library, a rating that isn't allowed, TMDB not reachable — come back as a tool result with `isError: true` and a plain sentence, so the model can explain or try something else. So do arguments that don't fit a tool's schema (a number for `query`, say): the SDK answers them the same way. An unknown tool or invalid protocol parameters are JSON-RPC errors, from the SDK. A request the transport refuses before MCP starts gets the server's usual JSON error with its HTTP status: no or a bad token (`unauthenticated`, `forbidden`), a wrong method (`method_not_allowed`), a body that isn't JSON (`unsupported_media_type`), and a malformed body or an `Accept` without both `application/json` and `text/event-stream` (`bad_request`).

No resources or prompts for now: the tools cover what an assistant needs, and every client supports tools.

## Connecting an assistant

Create a token (**Settings → Access tokens**; *Read and change* lets the assistant change your library), then:

**Claude Code**

```sh
read -rs FRAMEPAGE_TOKEN   # paste the token, press Enter: it is not shown or saved in the shell history
claude mcp add --transport http framepage https://framepage.example.com/mcp \
  --header "Authorization: Bearer $FRAMEPAGE_TOKEN"
unset FRAMEPAGE_TOKEN
```

Claude Code keeps the header in its own MCP configuration. While the command runs, its arguments (the token among them) are visible in the process list to other users of the same computer. On a computer other people use too, use a project's `.mcp.json` instead and let Claude Code take the token from its environment, so it is never on a command line:

```json
{
  "mcpServers": {
    "framepage": {
      "type": "http",
      "url": "https://framepage.example.com/mcp",
      "headers": { "Authorization": "Bearer ${FRAMEPAGE_TOKEN}" }
    }
  }
}
```

`FRAMEPAGE_TOKEN` is then set in the environment Claude Code starts in (for example from a file only you can read).

**Clients with a JSON config** (Cursor, Claude Desktop through [`mcp-remote`](https://www.npmjs.com/package/mcp-remote), and others): the server URL and the header, in the client's own format.

The server must be reachable from where the assistant runs — on the same tailnet, for example. Assistants that connect from the cloud (custom connectors in claude.ai) need a public address and OAuth, which come [later](#later).

## Security

- **Token only in the header**, never in a URL (it would end up in logs and browser history). Logs never contain tokens.
- **Not in the shell history either:** the setup examples read the token into a variable instead of typing it into a command; for a computer shared with others there is a setup that keeps it off the command line too (`.mcp.json` with `${FRAMEPAGE_TOKEN}`).
- **Hashes only** in the database; a stolen database copy holds no working tokens.
- **No cookies on `/mcp`:** it ignores the session cookie, so a web page can't make a signed-in browser call it (CSRF does not apply).
- **Origin check:** a request carrying an `Origin` header whose host isn't the one the request was sent to is refused (403, code `forbidden_origin`), against DNS rebinding. Assistants send no `Origin`. The SDK's own guard (refusing a loopback connection with a non-local `Host`) is off: a reverse proxy on the same machine sends exactly that, and rebinding can't use `/mcp` anyway — it needs a bearer token, never a cookie.
- **Least power:** `read`-only tokens for assistants that only need to look; no administrator tools at all; expiry by default.
- Session binding (`TokenInfo.UserID`) is set for the SDK, though in stateless mode there are no sessions to hijack.

## Tests

- **API tests** for the token endpoints, like every endpoint (`httptest`, a real SQLite database, answers checked against `api/openapi.yaml`).
- **MCP tests** (`internal/server/mcp_test.go`) with the SDK's own client against `httptest.NewServer(server.New(...))` and the fake TMDB: listing tools and their annotations by scope, every tool's success and error results, authentication (no token, wrong, expired, deleted, a session cookie), the Origin check, a public `Host` through a local reverse proxy, the transport's refusals as JSON errors, movie statuses only, the rating rule, that a search result's `id` can be opened and added, that any TMDB movie's id works without a search while changing or removing a movie the catalog lacks imports nothing, the language following the account, that one user's library never shows in another's, and no tools while the user has Movies turned off (`internal/server/librarytypes_test.go`). The book tools (`internal/server/mcp_books_test.go`, with the fake Open Library): which tools each choice of library types and scope offers, search, opening, adding with a book's status, the rating rule, listing, removing, movie and book ids kept apart, and Open Library down.
- **UI tests** for the **Access tokens** screen: create (the token is shown once), list, revoke.

## Pull requests

1. **This design** (`docs/mcp.md`, roadmap link).
2. **Personal access tokens, API:** the table and migration, `/api/me/tokens`, the verifier the MCP endpoint will use, API tests, `api/openapi.yaml`, `docs/database.md`.
3. **The MCP endpoint and its tools** (done): `/mcp`, the six tools, MCP tests, this document updated from *design* to *how it works*.
4. **The Access tokens screen** in Settings, with UI tests (done).

## Later

- **OAuth 2.1** (the MCP authorization spec), so assistants can connect without copying a token — needed for cloud connectors such as claude.ai, and for servers on the public internet.
- **More tools** as Framepage grows: series and episodes, books, watch dates, "what's in Plex".
- **Per-token rate limits**, if a busy assistant turns out to need them.
