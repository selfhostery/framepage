# Media servers — the plan

Framepage learns from your media server what you have and what you watched: Plex first, Jellyfin and others later. This page is the plan: what Plex offers (checked on a test server, or taken from documentation where an account on plex.tv is needed), the data model, the sync rules and suggestions, the background jobs, the screens, the API and the order of the pull requests. Built so far: movies have *Watching*; the clients for Plex and plex.tv with a fake Plex for tests (`internal/mediaserver`, `internal/plextv`); connecting your own Plex in Settings → Media servers (the PIN sign-in, the servers and libraries the account can open, disconnecting; `internal/media`); the library sync with the matching to TMDB, "Sync now" and the user's not-matched list (`internal/media/sync.go`, `media_items`); "On your server" on the movie and series pages and in My list and My series (`catalog.Service`, `store.MediaOnServers`). The test Plex used for this research is described in [development.md](development.md#a-test-plex-server).

## What we want

- **Plex never changes your data by itself.** Whatever Plex would change in your list — adding a title, *Watching* or *Watched*, ticked episodes, your rating — comes as a **suggestion** that you accept or decline. Only information is kept up to date by itself: what is on your servers, Plex's rating and progress shown beside yours, the watch history with its counter, and the match of server items to the catalog. "A new play shows up within five minutes" means that its suggestion is there within five minutes.
- **Link** a Plex account to a Framepage account in two ways: the user signs in to Plex themselves (plex.tv PIN), or the Framepage administrator who owns a Plex server offers to link a Plex account on it to a Framepage user, who accepts or declines. One Plex account belongs to one Framepage user; nothing is counted twice. A user may have several servers.
- **"On your server"** (a neutral label, not "Plex"): a title page says the title is on a server, only for servers and libraries this user can really open. When access can't be known for sure, the label is not shown. It opens the item in Plex's web app on that server; with several servers, a list. My list can be filtered by it.
- **Watching and watched:** what you start or finish in Plex, the episodes you watch there and your ratings there become suggestions; the percentage you reached in Plex is shown; every play Plex reports is kept in the watch history (for an account the administrator linked, finished plays only, see [Sync rules](#sync-rules)).
- **A bell** in the navigation counts what waits for your decision; a **sync screen** shows the suggestions as a preview of the changes, on the first connection and later.
- **Only polling**, no webhooks (they need Plex Pass). Framepage never writes to Plex.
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
- **Playing** is reported by the player with `/:/timeline?ratingKey=…&key=/library/metadata/…&state=playing|paused|stopped&time=…&duration=…&playbackTime=…`. Plex ignores progress when `playbackTime` (how long it really played) is missing ("Ignoring premature play progress"). A position under about one minute was not kept (58 s no, 61 s yes); otherwise `viewOffset` and `lastViewedAt` are set. Past 90 % of the duration (the default of the server's "Video played threshold" setting) Plex counts the play while it still runs: `viewCount` +1, `viewOffset` back to `null`, one row in the history.
- **The most useful filter:** `GET /library/all?type=1&lastViewedAt>=<time>` (and `type=4` for episodes) returns, in one request over every library, each item this account **started, finished or marked watched** since then, with its `viewCount`, `viewOffset` and `librarySectionID`. Filters are written `field>=value` (for Plex the key is `field>`, and the value itself is included); `unwatched=1` lists the unwatched; `userRating>=1` and `lastRatedAt>=…` work too. `viewOffset>=1` did not work; `inProgress=1` did, for episodes. The key may be sent encoded (`lastViewedAt%3E=…`, as Go's `url.Values` writes it), and `>=0` leaves out the items where the field is unset. Unset fields are left out of the answer rather than sent as `null`. `sort=lastViewedAt:asc` and `sort=lastRatedAt:asc` (or `:desc`) sort the answer by that time.
- `GET /status/sessions` shows what plays right now (the player, its address, `userID`).

**Watch history.** `GET /status/sessions/history/all` — one row per play:

```json
{"historyKey": "/status/sessions/history/5", "ratingKey": "97", "key": "/library/metadata/97",
 "librarySectionID": "3", "type": "episode", "title": "Pilot", "grandparentTitle": "Breaking Bad",
 "grandparentKey": "/library/metadata/95", "parentIndex": 1, "index": 1,
 "originallyAvailableAt": "2008-01-20", "viewedAt": 1796746464, "accountID": 1, "deviceID": 2}
```

- Filters that work: `viewedAt>=<time>` (inclusive), `accountID`, `librarySectionID`, `metadataItemID` (a `ratingKey`), `sort=viewedAt:desc`, and paging (`totalSize` only with paging). The number in `historyKey` grows with every row. No external ids in it: those come from the item; an episode's row has `grandparentKey` but no `grandparentRatingKey`.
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

**Servers, accounts and what is on them**

| Table | One row per | Key columns |
|---|---|---|
| `media_accounts` | an account on a media service (a plex.tv account) | `kind`, `server_id` (only for kinds whose accounts live on one server, like Jellyfin; `NULL` for Plex), `external_id` (plex.tv user id). **One account belongs to one user:** two partial unique indexes, (`kind`, `external_id`) where `server_id` is `NULL` (Plex) and (`kind`, `server_id`, `external_id`) where it is not (SQLite lets several `NULL`s through one plain unique key); `name`; `user_id` → `users` (nullable; a user may have several accounts: Plex and Jellyfin, two Jellyfin servers); `link` (`self` \| `admin`); `link_state` (`offered` \| `accepted` \| `declined`; a self link is `accepted`); `offered_by`, `offered_at`, `decided_at`; `token_sealed` (the plex.tv token of a self link, encrypted like the TMDB key; `NULL` for an administrator's link); `error` (`token_invalid`…) |
| `media_servers` | a server (shared, never personal) | `kind`, `machine_id` — unique together; `name` (the latest; history keeps its own copy); `owner_account_id` → `media_accounts` when the owner is linked; `last_seen_at`, `error` |
| `media_server_access` | an account on a server | `server_id`, `account_id` — primary key; `token_sealed` (that server's `accessToken`; `NULL` for an administrator's link); `connection` (the address that answered); `local_account_id` (the id in the server's history); sync cursors (one per read: `movie_viewed_cursor`, `episode_viewed_cursor`, `movie_rated_cursor`, `show_rated_cursor`, `history_cursor`); `last_sync_at`, `error` |
| `media_libraries` | a library of a server | `server_id`, `key`; `uuid`, `title`, `type` (`movie` \| `show`), `scanned_at` |
| `media_library_access` | a library an account can open | `server_id`, `library_key`, `account_id`. Written only from an exact source: the account's own token, or the owner's sharing list. No row, no label |
| `media_items` | a movie, show or episode on a server | `server_id`, `external_key` (Plex `ratingKey`) — unique together; `library_key`; `type` (`movie` \| `show` \| `episode`); `guid`; `tmdb_id`, `imdb_id`, `tvdb_id`; `title`, `year`; for an episode `show_item_id`, `season`, `number`; `match` (`ids` \| `found` \| `search` \| `none`) and `match_hint` (why not); `added_at`, `seen_at` (last scan that saw it) |
| `media_item_states` | what one account did with one item, as the server last said | `account_id`, `item_id` — primary key; `view_count`, `last_viewed_at`, `view_offset`, `duration`, `rating`, `rated_at`, `checked_at`. Shows Plex's rating and progress, and tells what changed since the last poll |

**Information kept by itself**

| Table | One row per | Key columns |
|---|---|---|
| `watch_events` | one play | `id`; `user_id`; the title by its TMDB id, not a catalog row (`title_type` `movie` \| `series`, `tmdb_id`; for an episode `episode_tmdb_id`, `season`, `number`): a title watched in Plex need not be in the catalog, and the poll never asks TMDB. An item that is not matched yet keeps `tmdb_id` `NULL` with its `item_key` and gets the id when it is matched; `watched_at`; `source` (`plex`, later `jellyfin`, `manual`); `server_id` (nullable, `ON DELETE SET NULL`); `server_machine_id`; `server_name` (copied, stays after the server or item is gone); `play_number` (the `viewCount` a play counted from the state reached); `external_key` (`h:<history row id>` or `rk:<ratingKey>:<viewCount>`) — unique with `server_machine_id` and `user_id`, so a play read twice is stored once, also after the server was connected again |
| `list_removals` | a title the user removed from their list | `user_id`, `title_id` — primary key; `removed_at`. Written when an entry is removed, deleted by Undo and by adding the title again |

**Decisions waiting for the user**

| Table | One row per | Key columns |
|---|---|---|
| `media_suggestions` | one change Plex suggests for one title | `id`; `user_id`; `title_id` → `titles`; `kind` (`list`: add the title, add it again or change its status, with the episodes to tick; `rating`: copy, change or remove the rating); `proposal` (JSON: the status, the episode ids, the rating or `null` for "remove"); `server_id` and `event_at` (the newest Plex event behind it: a play, a mark, a rating); `version` (grows with every change of the row); `state` (`open` \| `accepted` \| `declined`); `decided_at`. **At most one open row per user, title and kind** (a partial unique index): a new event updates the open row, so the episodes 3–5 of season 2 are one suggestion, not three |
| `notifications` | something else that waits for the user | `id`; `user_id`; `kind` (`link_offer`, `sync_ready` — the first connection's suggestions are ready; connection problems and more later); `ref_id` (the `media_accounts` row of an offer, the server of a sync); `created_at`; `done_at` |

Changes to existing tables:

- `list_entries`: `status` allows `watching` for movies too (the `CHECK` already has it; `catalog.MovieStatuses` gains it; movies get no *Paused*). Nothing else: a rating in the list is always the user's own.
- `titles` and `episodes` stay as they are. **What is on a server is not in the catalog:** `media_items` keeps TMDB ids, and the label is looked up by `(type, tmdb_id)`. A title enters the shared catalog when a suggestion needs it (so the suggestion can show its poster and name, and accepting it needs no TMDB request) or when someone opens it.

**For Jellyfin and others** the same tables work: a Jellyfin user is a `media_accounts` row whose `external_id` is the server's user id (Jellyfin has no central account, so the row belongs to one server), items have `ProviderIds` (`Tmdb`, `Imdb`, `Tvdb`), and the user state has `PlayCount`, `LastPlayedDate`, `PlaybackPositionTicks` (Jellyfin has favourites, not ratings). The Go side is one interface per kind (`internal/mediaserver`): list libraries, list items of a library (paged), list item states changed since a time, list plays since a time (when the kind has a history), and build a link to an item. Plex is `internal/mediaserver/plex`, plex.tv sign-in `internal/plextv`, suggestions `internal/catalog` (they change the list through the same rules as the web app).

## Sync rules

**Matching an item to the catalog** (only titles; episodes follow their show), by itself:

1. a `tmdb://` id;
2. else an `imdb://` or `tvdb://` id through TMDB's `/find/{id}?external_source=imdb_id|tvdb_id`;
3. else a TMDB search by title, type and year (±1): linked only when exactly one result fits;
4. else **not matched**: listed for the user (their libraries) and the administrator (every server), with the reason (no ids, no year, several candidates with their names). Linking by hand comes later.

An episode is found by its TMDB episode id in our `episodes`, else by season and number in its show. Matching asks TMDB in the background only, and caches the answer on the item.

*Built* (`media.Service.matchItem`): step 2 links when TMDB's `find` gives exactly one title of the item's type (IMDb first, then TVDB); step 3 searches TMDB's movies or series by the server's title and keeps the results within a year of the item's; when several fit, the one with exactly that title (ignoring case and punctuation) still wins, otherwise nothing is linked. Without a year nothing is linked by search. A not-matched item keeps its reason (`no_ids`, `unknown_id`, `no_year`, `several`) and up to five candidates; it is tried again only when the server says something new about it (another guid, ids, title or year: "Fix Match" in Plex). Items wait unmatched (`match` `NULL`, counted as pending) while the server has no TMDB key or TMDB doesn't answer. Nothing is imported into the catalog by the sync: items keep their TMDB ids. Episodes are stored with their show, season, number and TMDB episode id; linking them to the catalog's `episodes` comes with the step that uses it.

**Information, updated by itself:**

- **On your server:** from the hourly library scan and the access of each account. *Built:* a title is on a server for a user when a matched movie or show item with its TMDB id is in a library the user can open now (`store.MediaOnServers`; [database.md](database.md#media_items--what-is-on-the-servers) has the exact rule). A server that didn't answer, refused the token or was never read gives no label. Only the local database is read.
- **Plex's rating** ("Plex ★ 8" beside the user's own rating): it always mirrors Plex — changed there, changed here; removed there, gone here. With several servers, the one rated last (`lastRatedAt`) is shown. Plex's 0–10 is shown as it is (half points are kept).
- **Plex's progress:** the percentage of a movie or an episode started in Plex and not finished (`viewOffset` ÷ `duration`), gone when it is finished or unmarked.
- **The watch history and its counter** (below).

**Suggestions — what Plex would change.** Plex is believed on what counts as watched (its own threshold, a setting of the server; Framepage has none of its own). For each title the newest Plex events make one `list` suggestion and one `rating` suggestion at most:

- a movie started → *Watching*; finished → *Watched*; a title not in the list → add it with that status; an episode started (not finished) → its series *Watching*, with nothing ticked;
- episodes watched → tick them, and the series' status by the rules series already have (ticking moves *Plan to watch*, *Paused* and *Dropped* to *Watching*; an ended series with every aired regular episode ticked becomes *Watched*); the row says which episodes ("episodes 1–5 of season 1");
- **never backwards:** nothing suggests *Watched* → *Watching*, unticking an episode or removing a play (marking unwatched in Plex only changes the information);
- **a different value of the user's** (*Dropped*, *Paused*, another status) is shown with both values, never hidden: the user decides. Episodes of a *Dropped* or *Paused* series are one row, "Dark: Dropped → Watching, episodes 3–5 of season 2": accepting ticks them and changes the status, as ticking by hand does;
- **ratings:** "In Plex you rated it 8. Copy?", "Changed in Plex 7 → 9. Update?", "Removed in Plex. Remove here too?" — *Copy* or *No thanks*. A rating is suggested only when it differs from the user's; while a title is *Plan to watch* (no rating allowed) it waits until the status allows one, or comes with the `list` suggestion that changes the status;
- **a title the user removed from the list:** a play newer than the removal (`list_removals`) suggests adding it again; older plays never bring it back;
- **declined stays declined:** a declined suggestion comes back only when something new happens in Plex for that title (a newer play, a newer rating, a removed rating: an event newer than the declined row's `event_at`). A removal has no time of its own in Plex (`lastRatedAt` goes back to `null`), so its event time is when Framepage saw it. Rating suggestions follow the Plex rating Framepage shows (the newest over all servers): when that value changes — a new rating, or a removal that brings back another server's older rating or leaves none — and differs from the user's, it is suggested; a removal that doesn't change the shown value suggests nothing. Accepting applies the change in one transaction through the usual rules of the list (a movie on *Plan to watch* has no rating, and so on) and marks the row `accepted`.

**The first connection:** everything Plex has — every movie and episode watched or started, every rating — goes to the sync screen as suggestions, nothing ticked by default. First Framepage reads the servers, matches the items and imports the titles it needs into the catalog (a few TMDB requests per title, in the background); meanwhile the settings show the progress ("Reading Plex: 1,200 of 3,400") and the user may leave the page. When it is done the bell says so, and the sync screen opens complete: a stable list with its totals, never filling up while the user looks at it. What the user leaves unticked is declined and does not come back by itself (only with a new event). The watch history is taken whole, by itself (it is information). If the history was cleared on the server, the plays before that are gone; Framepage then knows only `viewCount` and the last date, and stores that many plays, all at that date.

**Watch history:** one `watch_events` row per play, from every server together; the counter is the number of rows, so the same play read twice (history and state, two polls, two links of the same account) is one row. How plays are found:

- from the **account's own state**: when `viewCount` of an item grows by N, N plays are added, the newest at `lastViewedAt`;
- the **server owner** also reads the history, which gives each play its own time (also older ones on the first connection): those times are used for the plays counted from the state, so nothing is added twice;
- an **administrator's link** (no token of the user) reads the owner's history filtered by `accountID`: plays only, no progress, ratings or manual marks (unless the friend's server token from plex.tv works — to be checked);
- marking unwatched and then watched again in Plex is not a new play: `viewCount` goes back to where it was and the key `rk:<ratingKey>:<viewCount>` is one already stored. For the server owner a real replay after such a reset still counts (it is a history row); for an account without the owner's history it is missed. Accepted.

On screen: "Watched 12 March 2025 on Example Home · 3 times". The server's name is copied into the row, so it stays after the item or the server is gone.

**Links:**

- The user's own link (PIN) is accepted at once. It replaces an administrator's link of the same Plex account (plays already stored stay, nothing is counted again).
- An administrator's link is an **offer**: the user gets it in the bell with *Accept* and *Decline*. Nothing is read for it until it is accepted.
- A declined offer, or a link the user turned off, stays in the user's settings as *Declined* with *Accept*; the administrator can't offer it again. Nothing is sent to the administrator.
- Unlinking deletes the tokens; the list, ratings and plays stay.

**Tokens:** encrypted at rest with `secret.key` (`internal/secret`), never in logs, error messages, API answers or job arguments: background jobs take ids and read the token from the database.

**Connections:** `https` wherever a server offers it (the `*.plex.direct` addresses from `resources`, local first, then remote and relay); plain `http` only to addresses of the user's own networks — loopback, private ranges (`10/8`, `172.16/12`, `192.168/16`), link-local, `100.64/10` (Tailscale and other carrier-grade NAT) and IPv6 unique local (`fc00::/7`) — never over the internet. The address that answered is remembered. `mediaserver.AllowedURL` checks an address first, `plex.Candidates` orders and filters a server's connections, and the HTTP client of `mediaserver.NewHTTPClient` checks again when it connects (a plain http request reaches only a local address, whatever a name resolved to, and no redirect is followed). `plex.Client.Identity` asks `/identity` without a token; the code that picks a connection calls it first and compares its `MachineID` with the server it expects before any request that carries the token. Over plain `http` that is not enough — on a home network an address can pass to another device, and nothing like a certificate tells them apart — so a client for an `http` address with a token needs the expected machine id (`plex.Options.MachineID`), and every new connection it opens first asks `/identity` over that very connection, without the token (`mediaserver.NewHTTPClientVerified`); when another machine answers, the connection is closed before the token is sent and the server shows "another server answers at this address" (`mediaserver.ErrWrongServer`). **Accepted risk:** this guards against another device taking the address, not against an attacker on the same network — `/identity` is open without a token, so a device there can repeat the expected machine id and then read the token in plain text. That is why plain `http` is allowed only within the user's own networks; `https` is used wherever a server offers it. The Framepage container needs DNS that resolves plex.tv and `plex.direct` (some resolvers refuse `plex.direct` names that point at private addresses).

## Background jobs

One loop (`mediaserver.SyncLoop`, started in `cmd/framepage` like the ratings job), one server at a time, nothing at page open:

| When | What | Requests |
|---|---|---|
| every five minutes, and "Sync now" | for each accepted link with a token on each server: `GET /library/all?type=1&lastViewedAt>=<cursor>` and `type=4` (plays, progress, marks), `type=1&lastRatedAt>=<cursor>` and `type=2` (ratings); for each owned server: `/status/sessions/history/all?viewedAt>=<cursor>` (all accounts). Updates the information and the suggestions | 4 per account and server, +1 per owned server |
| every hour, and "Sync now" | libraries and access (`/library/sections` per token; plex.tv `resources` for names, tokens and addresses), then every library in pages of 500 with `includeGuids=1`: new items in, changed ones updated, missing ones deleted (`seen_at` older than this scan); then matching of new items | a few per library |
| every hour, and "Sync now" | **what disappeared:** the items whose stored state still has a rating or a progress are read again (`/library/metadata/{key1,key2,…}`, many keys in one request: checked, the keys that are gone are left out, 404 only when none is there); a rating or a progress that is gone is cleared from the information, and a removed rating can make a suggestion (its event time is now). The five-minute poll can't see these: a removal clears `lastRatedAt`, and unmarking clears `lastViewedAt` | one per account and server for up to a few hundred items |
| once a day | full check of watch state and ratings: every watched, started or rated item of every account, to catch what the five-minute poll missed (a server that was down, a changed cursor) | like the hourly scan |

- **Blocked users are skipped:** the loop does nothing for an account the administrator has blocked (`users.blocked_at`): no reading of its servers, no suggestions; the link and what was stored stay, and the work resumes when the account is unblocked. Whoever starts a user's job checks this first.
- Writes are done in batches, one transaction per batch.
- The cursor is the newest `lastViewedAt` / `lastRatedAt` / `viewedAt` seen, asked again inclusively; what was already stored is recognised by `media_item_states`, `watch_events` and `media_suggestions`.
- A server that doesn't answer is marked (`error`, shown in the settings) and tried again next time; a plex.tv token that is refused marks the link as needing a new sign-in.
- "Sync now" (the user's own servers) and the administrator's "Sync now" (a server) only nudge the loop.

*Built so far:* the hourly library scan and "Sync now". The loop is `media.Service.SyncLoop` (started in `cmd/framepage`): every five minutes it syncs the accounts whose last sync (`media_accounts.synced_at`) is an hour old, and "Sync now" or a new link wakes it for that user at once (asking again while it waits or runs changes nothing). An account's sync reads its servers again (plex.tv `resources` and each server, as *Check again* does), then every library it can open on a server that answered it, in pages of 500 (shows first, then their episodes), one transaction per page; a library several accounts open is read once per round. A server that refuses the token while it is read gets `token_refused` and the account's access to its libraries is forgotten; one that stops answering gets `unreachable`, and its libraries are not read or used until it answers again. Then the new movies and shows are matched, in batches of 50 answers per transaction. Accounts of blocked users, accounts plex.tv refused (`token_invalid`) and administrators' links are skipped. Tokens are opened only to ask; the loop works with ids.

*Built in step 6:* the poll (`media.Service.PollDue` and `pollAccount`, `internal/media/watch.go`) runs in the same loop: every five minutes for each server an account can read that wasn't read in the last two and a half minutes, and in every account's sync (hourly and "Sync now") right after the scan and the matching, with the hourly check of what disappeared. The four reads (`viewed` movies and episodes, `rated` movies and shows) and, with the owner's token, the history, each from its own cursor, go page by page into `media_item_states` and `watch_events`, each sorted by its time and paged from the newest time read (`sort=lastViewedAt:asc`, `lastRatedAt:asc`, `viewedAt:asc`; checked on the test server), not by an offset; an item the scan hasn't seen yet is stored first, an episode with its show. The history's cursor moves on with every page, the others when their read is done; one poll of a server stops after five minutes and the next goes on. A refused token marks the server `token_refused` as the scan does; other trouble is logged and read again next time. Nothing in the list changes, and TMDB is not asked.

## Screens

No design yet: prototypes come first, then the code.

- **The bell** in the navigation, at every size (the sidebar or the top bar; on a phone too), with the number of things waiting: the open suggestions (counted per title) and the notifications (an administrator's offer to link a Plex account, "your Plex is read, the suggestions are ready"; later connection problems and more). A click opens the list: "Plex: 12 suggestions" (opens the sync screen) and each notification with its buttons (*Accept* / *Decline* for an offer). No banner over the pages; no e-mail or push.
- **The sync screen** — one screen for the first connection and for what gathered later (from the bell). A preview of the changes, one row per title: "Inception (2010) — not in your list → Watched", "Dark — Plan to watch → Watching, episodes 1–5 of season 1", "Rating: none → 8". Groups: *add to the list*, *status*, *episodes*, *ratings*, each with "select the group"; filters: movies / series, server and library, search; a tick on every row, *Select all* / *Clear all*, **nothing ticked by default**; a row where the user has another value (*Dropped*, a different rating) shows both. The bottom line sums up: "Add 5, change 3, ratings 7 — Sync". *Decline* declines the ticked rows; *Decline all* clears the screen. On the first connection the rows left unticked are declined by *Sync*; later they stay open. **Suggestions don't expire:** they wait until accepted or declined.
- **A title's page:** in Mine, an open suggestion for this title with *Accept* / *No thanks*; "Plex ★ 8" beside the user's rating; the percentage in Plex for a movie or an episode in progress; the history line ("Watched 12 March 2025 on Example Home · 3 times"; a few plays unfolded); the label **"On your server"** (opens the item on app.plex.tv; with several servers a small list of server names). Movies get *Watching* in the status menu. *Built:* the label is the first thing in the Mine card, with or without an entry: one link when the title is on one server, a button that opens the list of names when on several. Then Plex's progress (under the status; "In Plex: 40% · stopped at 0:48 of 2:00", "Rewatching in Plex", for a series the episode), "Plex ★ 8" (a chip beside the user's stars, its server and date in the hint) and the history line ("Watched 12 March 2025 on Example Home · 3 times", for a series the last episode), which unfolds the last 20 plays (`components/WatchBits.tsx`). A season's episodes show their progress in Plex. All of it is shown also when the title is not in the list.
- **My list and My series:** the *Watching* filter for movies; a filter **on my server / not on my server**. *Built:* a segmented control beside the status filters (`?server=yes|no` in the address), shown only to someone who can open a library on a server; the status counts follow it; a small server mark on the posters of what is on a server.
- **Settings → Media servers** (every user): "Connect Plex" (opens plex.tv's sign-in in a new tab, then shows the linked account and opens the sync screen), the servers and libraries Framepage sees for the user, the last sync and problems, "Sync now", "Disconnect"; an administrator's link with its state (*Accepted* with *Turn off*, *Declined* with *Accept*).
- **Administration → Media servers** (administrators who linked a Plex account that owns a server): the server's Plex accounts with their Framepage user (offer a link, withdraw an offer; *Offered*, *Accepted*, *Declined* shown, a declined or self-linked account can't be offered), the libraries, the last sync and errors, "Sync now".
- **Not matched:** a list per server and library with the reasons and hints (in the user's settings for their libraries, under the administrator's media servers for all). Linking by hand comes later. *Built for the user:* Settings → Media servers shows each account's last sync with "Sync now", each server's last sync, each library's count of movies or series, and "N items aren't matched" with a link to `/settings/media/unmatched` (by server and library: the title and year, the reason with TMDB's candidates, what to do in Plex, a movie's file). The administrator's list for all libraries comes with Administration → Media servers (step 9).

## API and MCP

Sketch of what is still to come; what is built is described in [`api/openapi.yaml`](../api/openapi.yaml) (tag `media`), not here.

| Endpoint | What |
|---|---|
| `POST /api/me/media/accounts/{id}/accept`, `…/decline` | answer an administrator's offer, or turn an accepted administrator's link off (and back on) |
| `GET /api/admin/media/servers`, `…/{id}/accounts`, `PUT`/`DELETE …/{id}/accounts/{accountId}` | the administrator's servers, their accounts, offering a link to a user and withdrawing it |
| `POST /api/admin/media/servers/{id}/sync`, `GET /api/admin/media/unmatched` | the administrator's sync and not-matched list |

*Built:* `GET /api/me/notifications` (the bell), `GET /api/me/media/suggestions` (the sync screen: open suggestions with the current and the suggested values, as of one moment `asOf`, filtered by `type`, `server`, `library`, `group`, `q`; paged), `POST /api/me/media/suggestions/apply` (accept and decline in one transaction, an answer to another `version` left open and listed; `declineRest` with `asOf` declines the rest of what the screen showed), `GET /api/me/media` with each account's `firstRead` progress, and `suggestions` in the movie and series answers. Existing answers grow: what the movie and the series already have from the media servers (`onServers`, `serverRating`, `serverProgress`, `watches`, an episode's `serverProgress`) is in [`api/openapi.yaml`](../api/openapi.yaml). `GET /api/list` takes `onServer=any|yes|no` (*built*; every item says `onServer`, and the answer `hasServers`). `status=watching` is accepted for movies everywhere.

MCP: `list_my_movies` and `update_my_movie` accept `watching`; `get_movie` gets `on_my_servers` (*built*), `server_rating` and `times_watched` / `last_watched_at` (*built*). Suggestions are decided in the web app; no MCP tool for them or for linking a server (it needs a browser).

## Tests

- **A fake Plex** (`internal/mediaserver/plex/plexfake`), like the fake TMDB: the plex.tv part (PINs that are allowed on the first poll, `resources` with two servers, an owned and a shared one, `shared_servers`, `user`) and a server part (`/identity`, `/library/sections`, `/library/all` with the filters above, `/library/metadata/{key}`, `/status/sessions/history/all`, `/accounts`) over a fixed library that mirrors the test Plex: matched movies, the two *Total Recall*, *Solaris* without a year, a movie without ids, a series with seasons, a second movie library not shared with the friend. Test controls change its state (`POST /fake/plex/play`, `/rate`, `/delete`), so a test plays a movie and checks Framepage. Tokens are derived at run time, like the fake TMDB's keys. `cmd/tmdbfake` serves it under `/plextv` (plex.tv), `/plex/home` and `/plex/other` (the servers) and `/fake/plex` (the controls) for the UI test stand; `FRAMEPAGE_PLEX_TV_URL` and `FRAMEPAGE_PLEX_APP_URL` point at it (with `FRAMEPAGE_TMDB_ALLOW_HTTP=1`). Built, with its details in [development.md](development.md#checks-and-tests).
- **Go:** unit tests for the rules (what is suggested, never backwards, merging, declined until a new event, re-adding after a removal, the counting of plays, the matching steps, which `http` addresses are allowed), API tests for every endpoint (tokens never in an answer), store tests for the batches.
- **UI:** connect Plex (the fake allows the PIN) and pick rows on the sync screen; a play in the fake brings the bell's number up and a suggestion on the movie's page; decline it and see it stay away until the next play; Plex's rating and progress beside the user's; the label and the list filter; the history line; an administrator's offer accepted and declined; the not-matched list.
- **By hand:** the test Plex ([development.md](development.md#a-test-plex-server)) for the real API, and the owner's real Plex for what needs plex.tv (the list below).

## Pull requests

Small steps, each useful on its own:

1. **Movies get *Watching*** (set by hand; filter, MCP, docs). Independent of Plex.
2. **The fake Plex and the clients** (`internal/plextv`, `internal/mediaserver/plex`) with their tests and the rule for `http` addresses; no tables yet. *Done.*
3. **Connect your own Plex:** the PIN, the tables for accounts, servers, access and libraries, the settings section, encrypted tokens. *Done:* `media_accounts`, `media_servers`, `media_server_access`, `media_libraries`, `media_library_access` ([database.md](database.md); the sync cursors, `local_account_id`, the offer columns and Jellyfin's `server_id` come with the steps that use them); the endpoints of the sign-in, the list, *Check again* and *Disconnect* are in [`api/openapi.yaml`](../api/openapi.yaml) (tag `media`).
4. **Library scan and matching:** `media_items`, the hourly scan, "Sync now", matching, the not-matched list. *Done:* `media_items` with `media_accounts.synced_at` and `media_libraries.synced_at` ([database.md](database.md)); `POST /api/me/media/sync` and `GET /api/me/media/unmatched` are in [`api/openapi.yaml`](../api/openapi.yaml); the administrator's not-matched list moves to step 9 with its screen.
5. **"On your server"** on the movie and series pages, and the list filter on my server / not on my server. *Done:* `onServers` in the movie and series answers, `onServer` and `hasServers` in `GET /api/list` with the `onServer` filter, `on_my_servers` in `get_movie` ([`api/openapi.yaml`](../api/openapi.yaml), [mcp.md](mcp.md)); the `media_items_tmdb` index ([database.md](database.md)).
6. **What you did in Plex, as information:** the five-minute poll, `media_item_states`, Plex's rating and progress on the pages, `watch_events` and the history line. *Done:* `media_item_states`, `watch_events` and the poll's cursors on `media_server_access` ([database.md](database.md)); `serverRating`, `serverProgress` and `watches` in the movie and series answers and `serverProgress` on episodes ([`api/openapi.yaml`](../api/openapi.yaml)); `server_rating`, `times_watched` and `last_watched_at` in `get_movie` ([mcp.md](mcp.md)). An administrator's link reads nothing yet (step 9).
7. **Suggestions and the bell:** `media_suggestions`, `notifications`, the bell in the navigation, a suggestion on a title's page with *Accept* / *No thanks*, removals and "declined until something new". *Done:* `media_suggestions`, `list_removals`, `notifications` and the event columns of `media_item_states` ([database.md](database.md#media_suggestions--what-plex-would-change)); after every poll `catalog.Service` makes the user's suggestions from what is new, from the catalog only, and a second background job (`catalog.Service.SuggestImportLoop`) imports the titles the catalog lacks and then makes theirs, so the poll never waits for TMDB (after an import that fails for every title — no TMDB key, TMDB down — the round imports nothing more and those titles wait for the next poll; a title TMDB lacks waits alone); a change by hand updates or takes away the open ones. The bell is in the top bar at every size; until the sync screen (step 8) its "Plex: N titles with suggestions" line is not a link: the five newest titles under it open their pages, where the suggestion is answered, and "and N more" counts the rest. Nothing writes `notifications` yet (the first connection's "ready" comes with step 8, the offers with step 9), and on the first connection the suggestions are open at once.
8. **The sync screen:** the preview with groups, filters and ticks, *Decline* and *Decline all*, used for the first connection (with its progress and the bell's "ready") and from the bell. *Done:* `/media/sync` reads `GET /api/me/media/suggestions` from Framepage's database only, as of the moment it opened (`asOf`), every page of what matches the filters, and draws the rows as the window scrolls. A new link is read first (`media_accounts.first_read`): no suggestions are made for the user until its first sync ends (meanwhile the bell doesn't count them and the screen says Plex is still being read; plex.tv not answering or a title failing for a while keeps the first read for the next sync, a missing TMDB key doesn't), the settings show its progress (`firstRead` in `GET /api/me/media`: the libraries' items, matching, what was watched, the suggestions' titles), then the suggestions are made at once and, if that read brought any, one `sync_ready` notification: the bell's "Your Plex is read" opens the screen. While it waits the screen is the first connection's: *Sync* declines what is left unticked; after it (*Sync* or *Decline all*) unticked rows stay open. The bell's "Plex: N titles with suggestions" opens the screen too. *Decline all* asks first. Rows an answer couldn't apply (changed meanwhile) are named above the list and marked in it; ticks hidden by the filters are counted in the bottom line, and *Clear all* takes them away too. A movie started in Plex shows how far ("40% in Plex").
9. **The administrator's offers:** offering links to accounts on their server, *Accept* / *Decline* in the bell, the states in both settings; Administration → Media servers with its "Sync now" and the not-matched list of every library.
10. **The daily check** and the last loose ends; the roadmap and README updated.

Jellyfin comes after, with its own client behind the same interface.

## To check on the real Plex

What needs plex.tv accounts and was taken from documentation ([above](#from-documentation-not-checked-yet)); the owner checks it on their Plex before the pull request that uses it:

- the PIN sign-in, and how long a token stays valid;
- `resources`: the servers of an account, the `accessToken` of a shared server, the connections (`plex.direct`, local, relay);
- `shared_servers`: a friend's libraries and their token for the server, as the owner sees them;
- the owner's history: plays of friends and Home users, with their plex.tv ids in `accountID` and in `/accounts`;
- whether a friend's own token is refused the history;
- the app.plex.tv link to an item, for the owner and for a friend.
