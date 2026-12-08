# Media servers — the plan

Framepage learns from your media server what you have and what you watched: Plex first, Jellyfin and others later. This page is the plan: what Plex offers (checked on a test server, or taken from documentation where an account on plex.tv is needed), the data model, the sync rules, the background jobs, the screens, the API and the order of the pull requests. Nothing of it is built yet. The test Plex used for this research is described in [development.md](development.md#a-test-plex-server).

## What we want

- **Link** a Plex account to a Framepage account in two ways: the user signs in to Plex themselves (plex.tv PIN), or the Framepage administrator who owns a Plex server matches the Plex accounts on it to Framepage users. The user's own link wins. One Plex account belongs to one Framepage user; nothing is counted twice; the user sees an administrator's link to them and can turn it off. A user may have several servers.
- **"On your server"** (a neutral label, not "Plex"): a title page says the title is on a server, only for servers and libraries this user can really open. When access can't be known for sure, the label is not shown. It opens the item in Plex's web app on that server; with several servers, a list.
- **Watching and watched:** what you start in Plex becomes *Watching*, what you finish becomes *Watched*, episodes get ticked, an episode in progress shows its percentage, every play Plex reports is kept in a watch history. This is complete for accounts linked with their own sign-in; an administrator's link sees only finished plays (see [Sync rules](#sync-rules)).
- **Ratings** come from Plex when Framepage has none of its own. Framepage never writes to Plex.
- **Only polling**, no webhooks (they need Plex Pass): a new play shows up in Framepage within a couple of minutes.
- **Pages read only the local database**, as everywhere in Framepage.

## What Plex offers

### Checked on the test server

Plex Media Server 1.43.5, unclaimed, requests without a token from an allowed network. Requests send `Accept: application/json` (otherwise the answer is XML) and the client headers `X-Plex-Client-Identifier`, `X-Plex-Product`, `X-Plex-Device-Name`. Times are Unix seconds. Values below are from the test server.

**The server.** `GET /identity` → `{"claimed": false, "machineIdentifier": "ce4f17…", "version": "1.43.5.11079-b3b13e506"}`. `machineIdentifier` is the server's stable id (the one plex.tv and app.plex.tv use).

**Libraries.** `GET /library/sections` → one `Directory` per library: `key` (`"1"`), `type` (`movie`, `show`), `title`, `uuid`, `scannedAt`, `updatedAt`, `contentChangedAt` (a counter that grew after every scan that changed something).

**Items with external ids.** `GET /library/sections/{key}/all?includeGuids=1` (movies or shows), `type=4` for episodes; `GET /library/all?type=1|2|4` does the same over every library at once and gives each item its `librarySectionID`. Paging: `X-Plex-Container-Start` and `X-Plex-Container-Size` (query or headers); the answer then carries `totalSize`.

```json
{"ratingKey": "2", "type": "movie", "title": "Dune", "year": 2021,
 "guid": "plex://movie/5d776cac47dd6e001f6ee059",
 "Guid": [{"id": "imdb://tt1160419"}, {"id": "tmdb://438631"}, {"id": "tvdb://6187"}],
 "addedAt": 1796746360, "updatedAt": 1796746395, "librarySectionID": 1}
```

- Every movie and show Plex's agent matched had `tmdb://`, `imdb://` and `tvdb://`. Episodes too: an episode's `tmdb://` is **TMDB's episode id** (Breaking Bad 1×01 → `tmdb://62085`), and it has `parentIndex` (season), `index` (episode), `grandparentRatingKey` (the show).
- Two remakes with the year in the folder name (*Total Recall (1990)*, *(2012)*) were matched to the right movies; `{tmdb-438631}` in the folder name was used as given. *Solaris* without a year was matched to the 1972 one: Plex picks, and when it picks wrong the user fixes it in Plex ("Fix Match"), so Framepage trusts Plex's ids.
- A video Plex can't match (*Framepage Home Video (2019)*) has `guid: "local://3"` and no `Guid` at all.
- `ratingKey` is the item's id on that server only. Keys are not contiguous, and an item that is removed and added again gets a new one.

**Watch state of the account that asks** (on every item, `null` when unset): `viewCount`, `lastViewedAt`, `viewOffset` (ms, a play in progress), `userRating`, `lastRatedAt`; a show also `leafCount` and `viewedLeafCount`.

- **Marking watched** `/:/scrobble?key={ratingKey}&identifier=com.plexapp.plugins.library` → `viewCount` +1, `lastViewedAt` now. **Marking unwatched** `/:/unscrobble` → `viewCount`, `lastViewedAt` and `viewOffset` back to `null`; the history rows stay. Marking a show marks all its episodes; the show's own `lastViewedAt` stayed `null`, its episodes got theirs.
- **Playing** is reported by the player with `/:/timeline?ratingKey=…&key=/library/metadata/…&state=playing|paused|stopped&time=…&duration=…&playbackTime=…`. Plex ignores progress when `playbackTime` (how long it really played) is missing ("Ignoring premature play progress"). A position under about one minute was not kept (58 s no, 61 s yes); otherwise `viewOffset` and `lastViewedAt` are set. Past 90 % of the duration Plex counts the play while it still runs: `viewCount` +1, `viewOffset` back to `null`, one row in the history.
- **The most useful filter:** `GET /library/all?type=1&lastViewedAt>=<time>` (and `type=4` for episodes) returns, in one request over every library, each item this account **started, finished or marked watched** since then, with its `viewCount`, `viewOffset` and `librarySectionID`. Filters are written `field>=value` (for Plex the key is `field>`, and the value itself is included); `unwatched=1` lists the unwatched; `userRating>=1` and `lastRatedAt>=…` work too. `viewOffset>=1` did not work; `inProgress=1` did, for episodes.
- `GET /status/sessions` shows what plays right now (the player, its address, `userID`).

**Watch history.** `GET /status/sessions/history/all` — one row per play:

```json
{"historyKey": "/status/sessions/history/5", "ratingKey": "97", "key": "/library/metadata/97",
 "librarySectionID": "3", "type": "episode", "title": "Pilot", "grandparentTitle": "Breaking Bad",
 "grandparentKey": "/library/metadata/95", "parentIndex": 1, "index": 1,
 "originallyAvailableAt": "2008-01-20", "viewedAt": 1796746464, "accountID": 1, "deviceID": 2}
```

- Filters that work: `viewedAt>=<time>` (inclusive), `accountID`, `librarySectionID`, `metadataItemID` (a `ratingKey`), `sort=viewedAt:desc`, and paging (`totalSize` only with paging). The number in `historyKey` grows with every row. No external ids in it: those come from the item.
- A replay is a new row (Interstellar played twice → two rows; `viewCount` 2).
- **Only real plays are listed.** A manual "mark as watched" makes a row too (`viewType: 1`, visible at `/status/sessions/history/{id}`), but `/all` leaves it out with every filter tried. So manual marks are seen only through `viewCount` and `lastViewedAt`.
- `deviceID` points into `GET /devices` (player names); `accountID` into `GET /accounts` (the unclaimed server has `1` "Administrator").
- **When an item is deleted** from the server the history keeps its rows with `title`, `type`, the date, `viewedAt`, `accountID` and `librarySectionID`, but `ratingKey` and `key` become `null` — what it was can no longer be asked. When the same movie comes back (same agent match) it gets a new `ratingKey`, the old history rows point at it again, and its rating is back (Plex keeps watch state and ratings by the matched `plex://` guid).
- **Moves:** with identical files, deleting one and adding another in the same scan was taken for a move: the new movie got the old one's history and `viewCount`. Real libraries rarely have identical files, but a renamed or moved file keeps its item.

**Ratings.** `PUT /:/rate?key={ratingKey}&identifier=com.plexapp.plugins.library&rating=7` — `userRating` is 0–10 (Plex shows five stars, so 7 = 3.5 stars; `7.5` was kept as is), `lastRatedAt` is when it was set, `rating=-1` removes both. Shows and episodes have ratings of their own. Rating or watching does not change the item's `updatedAt`.

**Library changes.** A scan sets the library's `scannedAt` and raises `contentChangedAt` when something changed. A new item has `addedAt`; a deleted one disappears from `/all` (404 on `/library/metadata/{key}`; the server empties the trash after the scan by default). `updatedAt` changes when the metadata is refreshed, not when someone watches.

### From documentation, not checked yet

These need plex.tv accounts. Sources: Plex's forum post "Authenticating with Plex" and [python-plexapi](https://github.com/pkkid/python-plexapi) (`myplex.py`, `server.py`, `base.py`). To be checked on a real Plex before the pull request that uses them.

- **Sign-in with a PIN:** `POST https://plex.tv/api/v2/pins` with `strong=true` and the client headers → `id`, `code`. The user opens `https://app.plex.tv/auth#?clientID=<client id>&code=<code>&context[device][product]=Framepage` (optionally `&forwardUrl=<our page>`), signs in and allows the app. `GET https://plex.tv/api/v2/pins/{id}` (with `code` and the same client id) has `authToken` once allowed, `null` before. The PIN lives a few minutes. The token is checked with `GET https://plex.tv/api/v2/user` (200 valid, 401 not); the docs say a token is remembered for 14 days unless used (`GET https://plex.tv/api/v2/ping` refreshes it), so the sync keeps it alive by using it.
- **The user's servers:** `GET https://plex.tv/api/v2/resources?includeHttps=1&includeRelay=1` → devices; servers have `provides` containing `server`, `name`, `clientIdentifier` (= `machineIdentifier`), `owned`, `home`, `ownerId`, `accessToken` (the token for **this** server: for a shared server it is not the account's own token) and `connections` (`uri`, `local`, `relay`, `protocol`, `address`, `port`; the https ones are `*.plex.direct` names).
- **What a friend can open:** asking a server with the friend's `accessToken` lists only the libraries shared with them, so for a user who linked their own account access is exact. The owner can also read the sharing from plex.tv: `https://plex.tv/api/servers/{machineId}/shared_servers` lists each friend (`userID`) with their `accessToken` for the server and the `Section`s with `shared="1"`.
- **Plex Home users:** `GET https://plex.tv/api/home/users`; `POST https://plex.tv/api/home/users/{id}/switch` (with `pin` if the user has one) answers `authenticationToken`, which then works like any account's token.
- **The owner sees everyone's history:** with the owner's token `/status/sessions/history/all` lists the plays of every account on the server, and `accountID` filters them. `GET /accounts` maps the ids to names: `1` is the owner, the others are the accounts' plex.tv ids. With a friend's own token the history is expected to be refused (admins only).
- **Opening an item in Plex's web app:** `https://app.plex.tv/desktop/#!/server/{machineIdentifier}/details?key=%2Flibrary%2Fmetadata%2F{ratingKey}` (python-plexapi's `getWebURL`, base `https://app.plex.tv/desktop`). It works for anyone who can open that server.

## Data model

New tables (all `STRICT`; private ones cascade with the user). The names are for every kind of media server; `kind` is `plex` now, `jellyfin` later.

| Table | One row per | Key columns |
|---|---|---|
| `media_accounts` | an account on a media service (a plex.tv account) | `kind`, `server_id` (only for kinds whose accounts live on one server, like Jellyfin; `NULL` for Plex), `external_id` (plex.tv user id). **One account belongs to one user:** two partial unique indexes, (`kind`, `external_id`) where `server_id` is `NULL` (Plex) and (`kind`, `server_id`, `external_id`) where it is not (SQLite lets several `NULL`s through one plain unique key); `name`; `user_id` → `users` (nullable; a user may have several accounts: Plex and Jellyfin, two Jellyfin servers); `link` (`self` \| `admin`); `linked_at`; `token_sealed` (the plex.tv token of a self link, encrypted like the TMDB key; `NULL` for an admin link); `declined_at` (the user turned an admin link off); `error` (`token_invalid`…) |
| `media_servers` | a server (shared, never personal) | `kind`, `machine_id` — unique together; `name` (the latest; history keeps its own copy); `owner_account_id` → `media_accounts` when the owner is linked; `last_seen_at`, `error` |
| `media_server_access` | an account on a server | `server_id`, `account_id` — primary key; `token_sealed` (that server's `accessToken`; `NULL` for an admin link); `connection` (the address that answered); `local_account_id` (the id in the server's history); sync cursors (`state_cursor`, `history_cursor`); `last_sync_at`, `error` |
| `media_libraries` | a library of a server | `server_id`, `key`; `uuid`, `title`, `type` (`movie` \| `show`), `scanned_at` |
| `media_library_access` | a library an account can open | `server_id`, `library_key`, `account_id`. Written only from an exact source: the account's own token, or the owner's sharing list. No row, no label |
| `media_items` | a movie, show or episode on a server | `server_id`, `external_key` (Plex `ratingKey`) — unique together; `library_key`; `type` (`movie` \| `show` \| `episode`); `guid`; `tmdb_id`, `imdb_id`, `tvdb_id`; `title`, `year`; for an episode `show_item_id`, `season`, `number`; `match` (`ids` \| `found` \| `search` \| `none`) and `match_hint` (why not); `added_at`, `seen_at` (last scan that saw it) |
| `media_item_states` | what one account did with one item | `account_id`, `item_id` — primary key; `view_count`, `last_viewed_at`, `view_offset`, `duration`, `rating`, `rated_at`. Needed to see what changed since the last poll |
| `watch_events` | one play | `id`; `user_id`; `title_id` → `titles`; `episode_id` → `episodes` (nullable); `watched_at`; `source` (`plex`, later `jellyfin`, `manual`); `server_id` (nullable, `ON DELETE SET NULL`); `server_name` (copied, stays after the server or item is gone); `external_key` (the history row id or `rk:<ratingKey>:<viewCount>`) — unique with `server_id` and `user_id`, so a play read twice is stored once |
| `list_removals` | a title the user removed from their list | `user_id`, `title_id` — primary key; `removed_at`. Written when an entry is removed, deleted by Undo and by adding the title again; the sync reads it (below) |
| `watch_progress` | a title or episode started and not finished | `user_id`, `title_id`, `episode_id` — one row; `position_ms`, `duration_ms`, `updated_at`, `server_id`. Deleted when it is watched |

Changes to existing tables:

- `list_entries`: `status` allows `watching` for movies too (the `CHECK` already has it; `catalog.MovieStatuses` gains it); new `rating_source` (`NULL` = set in Framepage, `plex`…) and `rating_at` (when the source set it).
- `titles` and `episodes` stay as they are. **What is on a server is not in the catalog:** `media_items` keeps TMDB ids, and the label is looked up by `(type, tmdb_id)`, so a title enters the catalog only when it is watched or started (or someone opens it).

**For Jellyfin and others** the same tables work: a Jellyfin user is a `media_accounts` row whose `external_id` is the server's user id (Jellyfin has no central account, so the row belongs to one server), items have `ProviderIds` (`Tmdb`, `Imdb`, `Tvdb`), and the user state has `PlayCount`, `LastPlayedDate`, `PlaybackPositionTicks` (Jellyfin has favourites, not ratings). The Go side is one interface per kind (`internal/mediaserver`): list libraries, list items of a library (paged), list item states changed since a time, list plays since a time (when the kind has a history), and build a link to an item. Plex is `internal/mediaserver/plex`, plex.tv sign-in `internal/plextv`.

## Sync rules

**Matching an item to the catalog** (only titles; episodes follow their show):

1. a `tmdb://` id;
2. else an `imdb://` or `tvdb://` id through TMDB's `/find/{id}?external_source=imdb_id|tvdb_id`;
3. else a TMDB search by title, type and year (±1): linked only when exactly one result fits;
4. else **not matched**: listed for the user (their libraries) and the administrator (every server), with the reason (no ids, no year, several candidates with their names). Linking by hand comes later.

An episode is found by its TMDB episode id in our `episodes`, else by season and number in its show. Matching asks TMDB in the background only, and caches the answer on the item.

**What goes into the list and the catalog:** only titles watched or started. They are imported into the catalog (the usual import, in the background) and added to the list. Everything else stays in `media_items`, only for the label.

**Statuses** (the order is *Plan to watch* → *Watching* → *Watched*):

- A movie started in Plex (a `viewOffset`) becomes *Watching*; a movie finished (`viewCount` grew) becomes *Watched*. Not in the list → added with that status. *Watching* can also be set by hand on any movie.
- A watched episode is ticked (`episode_watches`, the time from Plex) and its series becomes *Watching*; the series becomes *Watched* by the rule series already have (an ended series with every aired regular episode ticked). An episode in progress shows its percentage.
- **Plex only moves a status forward:** *Plan to watch* → *Watching* → *Watched*, never back. It never changes *Dropped* or *Paused*, which the user set (the play is still kept in the history and the episode ticked). Ticking in Framepage keeps its own rule (it moves *Paused* and *Dropped* to *Watching*), because there the user acts on purpose.
- Plex never takes anything away: marking unwatched in Plex unticks nothing and removes no play.
- A title the user removed from the list comes back only with a play newer than the removal (`list_removals.removed_at`); older plays are still stored in the history but don't add it again.

**Ratings:** Plex's `userRating` (0–10) becomes our half points (`round(rating × 2)`, 1–20) and is applied only when the entry has no rating or its rating came from Plex (`rating_source = 'plex'`). With several servers the one rated last (`lastRatedAt`) wins. The rating says "from Plex" until the user changes it; then it is theirs and Plex no longer touches it. Ratings are never written to Plex. The usual rule stays: no rating while *Plan to watch*.

**Watch history:** one `watch_events` row per play, from every server together; the counter is the number of rows, so the same play read twice (history and state, two polls, a self link and an admin link of the same account) is one row. How plays are found:

- from the **account's own state**: when `viewCount` of an item grows by N, N plays are added, the newest at `lastViewedAt`;
- the **server owner** also reads the history, which gives each play its own time (also older ones on the first import): those times are used for the plays counted from the state, so nothing is added twice;
- an **administrator's link** (no token of the user) reads the owner's history filtered by `accountID`: plays only, no progress or manual marks (unless the friend's server token from plex.tv works — to be checked);
- marking unwatched and then watched again in Plex is not a new play: `viewCount` goes back to where it was and the key `rk:<ratingKey>:<viewCount>` is one already stored. For the server owner a real replay after such a reset still counts (it is a history row); for an account without the owner's history it is missed. Accepted.

On screen: "Watched 12 March 2025 on Living Room Plex · 3 times". The server's name is copied into the row, so it stays after the item or the server is gone.

**Links:** the user's own link replaces an administrator's link of the same Plex account (the plays already stored stay, nothing is counted again). A user who turns an administrator's link off is not linked again by the administrator. Unlinking deletes the tokens; the list, ratings and plays stay.

**Tokens:** encrypted at rest with `secret.key` (`internal/secret`), never in logs, error messages, API answers or job arguments: background jobs take ids and read the token from the database.

## Background jobs

One loop (`mediaserver.SyncLoop`, started in `cmd/framepage` like the ratings job), one server at a time, nothing at page open:

| When | What | Requests |
|---|---|---|
| every minute | for each account with a token on each server: `GET /library/all?type=1&lastViewedAt>=<cursor>` and `type=4` (plays, progress, marks), `type=1&lastRatedAt>=<cursor>` and `type=2` (ratings, also of titles not watched in Plex, applied to entries already in the list); for each owned server: `/status/sessions/history/all?viewedAt>=<cursor>` (all accounts) | 4 per account and server, +1 per owned server |
| every hour, and "Sync now" | libraries and access (`/library/sections` per token; plex.tv `resources` for names, tokens and addresses), then every library in pages of 500 with `includeGuids=1`: new items in, changed ones updated, missing ones deleted (`seen_at` older than this scan); then matching of new items | a few per library |
| once a day | full check of watch state: every watched or started item of every account, to catch what the minute poll missed (a server that was down, a changed cursor) | like the hourly scan |

- Writes are done in batches, one transaction per batch.
- The cursor is the newest `lastViewedAt` / `viewedAt` seen, asked again inclusively; what was already stored is recognised by `media_item_states` and `watch_events`.
- A server that doesn't answer is marked (`error`, shown in the settings) and tried again next time; a plex.tv token that is refused marks the link as needing a new sign-in.
- "Sync now" (the user's own servers) and the administrator's "Sync now" (a server) only nudge the loop.
- Connections: only the `https` addresses from `resources` (`*.plex.direct`, local first, then remote and relay); the one that answered is remembered. Plain `http` is not used (an open question below). The Framepage container needs DNS that resolves plex.tv and `plex.direct` (some resolvers refuse `plex.direct` names that point at private addresses).

## Screens

No design yet: prototypes come first, then the code.

- **Settings → Media servers** (every user): "Connect Plex" (opens plex.tv's sign-in in a new tab, then shows the linked account), the servers and libraries Framepage sees for the user, the last sync and problems, "Sync now", the administrator's link to the user with "Turn off", "Disconnect".
- **Administration → Media servers** (administrators who linked a Plex account that owns a server): the server's Plex accounts with their Framepage user (choose, change, remove; an account the user linked themselves or turned off is shown so and can't be changed), the libraries, the last sync and errors, "Sync now".
- **Not matched:** a list per server and library with the reasons and hints (in the user's settings for their libraries, under the administrator's media servers for all). Linking by hand comes later.
- **The label "On your server"** on a movie's and a series' page (Mine or the hero): opens the item on app.plex.tv; with several servers a small list of server names.
- **Mine** shows *Watching* for movies, a percentage for a title or episode in progress, "from Plex" next to a rating that came from Plex, and the history line ("Watched 12 March 2025 on Living Room Plex · 3 times"; a few plays unfolded).
- My list and My series: the *Watching* filter for movies; later maybe a filter "on my server / not on my server".

## API and MCP

Sketch; the real shapes go into `api/openapi.yaml` with each pull request.

| Endpoint | What |
|---|---|
| `POST /api/me/media/plex/pin` | starts a plex.tv PIN; answers the address to open and the PIN's id (never a token) |
| `GET /api/me/media/plex/pin/{id}` | asks plex.tv once whether the PIN was allowed (an explicit action while the dialog is open); when it was, stores the link and starts a sync |
| `GET /api/me/media` | the user's links, servers, libraries, last sync and errors |
| `DELETE /api/me/media/accounts/{id}` | disconnect a self link, or turn an administrator's link off |
| `POST /api/me/media/sync` | "Sync now" |
| `GET /api/me/media/unmatched` | items of the user's libraries that are not matched |
| `GET /api/admin/media/servers`, `…/{id}/accounts`, `PUT`/`DELETE …/{id}/accounts/{accountId}` | the administrator's servers and the matching of their accounts |
| `POST /api/admin/media/servers/{id}/sync`, `GET /api/admin/media/unmatched` | the administrator's sync and not-matched list |

Existing answers grow: the movie and the series (`GET /api/movies/{id}`, `/api/series/{id}`) get `onServers` (`[{name, kind, url}]`, only what the user can open) and `watches` (`{count, lastAt, lastServer}`); `Entry` gets `ratingSource` and `progress`; episodes get their progress. `status=watching` is accepted for movies everywhere.

MCP: `list_my_movies` and `update_my_movie` accept `watching`; `get_movie` gets `on_my_servers` and `times_watched` / `last_watched_at`. No tool to link a server (it needs a browser).

## Tests

- **A fake Plex** (`internal/mediaserver/plex/plexfake`), like the fake TMDB: the plex.tv part (PINs that are allowed on the first poll, `resources` with two servers, an owned and a shared one, `shared_servers`, `user`) and a server part (`/identity`, `/library/sections`, `/library/all` with the filters above, `/library/metadata/{key}`, `/status/sessions/history/all`, `/accounts`) over a fixed library that mirrors the test Plex: matched movies, the two *Total Recall*, *Solaris* without a year, a movie without ids, a series with seasons, a second movie library not shared with the friend. Test controls change its state (`POST /fake/plex/play`, `/rate`, `/delete`), so a test plays a movie and checks Framepage. Tokens are derived at run time, like the fake TMDB's keys. `cmd/tmdbfake` serves it under `/plex` and `/plextv` for the UI test stand; `FRAMEPAGE_PLEX_TV_URL` and `FRAMEPAGE_PLEX_APP_URL` point at it (with `FRAMEPAGE_TMDB_ALLOW_HTTP=1`).
- **Go:** unit tests for the rules (statuses forward only, ratings, counting plays, matching steps), API tests for every endpoint (tokens never in an answer), store tests for the batches.
- **UI:** connect Plex (the fake allows the PIN), see the servers, a play in the fake moves a movie to *Watching* and then *Watched*, the label on a page, the history line, the administrator's matching, the not-matched list.
- **By hand:** the test Plex ([development.md](development.md#a-test-plex-server)) for the real API, and the owner's real Plex for what needs plex.tv (the list in [From documentation](#from-documentation-not-checked-yet)).

## Pull requests

Small steps, each useful on its own:

1. **Movies get *Watching*** (set by hand; filter, MCP, docs). Independent of Plex.
2. **The fake Plex and the clients** (`internal/plextv`, `internal/mediaserver/plex`) with their tests; no tables yet.
3. **Connect your own Plex:** the PIN, the tables for accounts, servers, access and libraries, the settings section, encrypted tokens.
4. **Library scan and matching:** `media_items`, the hourly scan, "Sync now", matching, the not-matched list.
5. **"On your server"** on the movie and series pages.
6. **Watching from Plex:** the minute poll, statuses, episodes, progress, ratings, `watch_events` and the history line.
7. **The administrator's matching** of accounts on their server, with the user's view and "Turn off".
8. **The daily check** and the last loose ends; the roadmap and README updated.

Jellyfin comes after, with its own client behind the same interface.

## Open questions

With the default this plan takes:

1. A rating that came from Plex and is removed in Plex: remove it in Framepage too? *Default: keep it.*
2. A title the user removed from the list: should a later play in Plex add it again? *Default: yes, only a play newer than the removal.*
3. After a user turned an administrator's link off, may the administrator link it again? *Default: no, until the user turns it back on.*
4. Plex servers reachable only over plain `http` in the home network (no `plex.direct`): allow? The token would travel unencrypted with every request. *Default: no, `https` only; such a server is shown with a problem.*
5. Do movies need *Paused* too, or only *Watching*? *Default: only Watching.*
6. Should the first import take the whole Plex history, or only plays from the link on? *Default: everything (history and watch state).*
7. The filter "on my server / not on my server" in My list: in this work or later? *Default: later.*
8. Plex counts a play at 90 %; Framepage takes Plex's word for it. *Default: yes.*
9. To check on the real Plex: PIN sign-in, `resources` and tokens of a shared server, `shared_servers` with the friend's libraries, whether the owner's history shows friends' and Home users' plays with their plex.tv ids, whether a friend's own token is refused the history, and the app.plex.tv link.
