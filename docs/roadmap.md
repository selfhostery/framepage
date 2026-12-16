# Roadmap

What Framepage is going to do, roughly in order. It is a plan, not a promise: the order and the details change as we go. What already works is summed up in the [README](../README.md#status); how it is built is in [development.md](development.md).

## Principles that stay

Every step below keeps these:

- **Private libraries, shared catalog.** Each user's statuses, ratings and history are theirs alone. Data about a title is stored once per server and shared, and never shows who added it.
- **Fast.** Pages read only the local database. Outside services (TMDB, Plex and the like) are called in the background or on an explicit action, never while a page opens — except the first open of a movie the catalog doesn't have yet, or of a person's page whose details it doesn't have yet: that one waits for the import, so every page is drawn from our own data.
- **One API.** The web app, the Android app, the Telegram bot and AI assistants all use the same API and the same rules on the server.
- **Simple to host.** One program with a built-in database.
- **Ready for every type of title.** A title has a type (`movie`, `series`, `book` and `manga`) and one or more categories of its type's set (for movies and series live action, animation, anime, documentary: [title-categories.md](title-categories.md)); anime is a category of movie or series, not a type of its own. Things only one type has (seasons and episodes, volumes and chapters, editions) are added with that type, without changing the core.

## 1. Movies — the first version

Done: accounts with an administrator, open or closed registration, English and Russian, light and dark themes, one search over the shared catalog and TMDB that fills the catalog as people open movies (and series, books and people, ranked, with a choice of All · Movies · Series · Books · People), an overview of the catalog for the administrator, adding movies with a status, My movies with filters and sorting, Home with Continue watching (the movies and series being watched, a series' next episode ticked from there), the movie page with half-star ratings and a personal poster, cast and crew on the movie page with the full list and a page for every person with their movies and series ([people.md](people.md)), a season's own cast and crew, and a page for every episode (its tick, director, writers, guest stars and the episodes before and after it), franchises (a strip on the movie page and a page with all the movies of a TMDB collection and your statuses on them), ratings from IMDb, Rotten Tomatoes and Metacritic next to TMDB's on the movie page, fetched in the background from MDBList with a key the administrator adds, the facts about a movie (release date, countries, language, studios, budget, box office) in a column beside it and its age rating in the title block, the movie's trailer (a player that loads from YouTube only on play) and a page with all its videos, user management for the administrator (the list of accounts, a one-time link to set a new password, deleting an account), the administrator’s view (a switch in the top bar, on the website and in the Android app, to see the app exactly as a user does), a footer with "Powered by Framepage", the server's version and the attribution TMDB's terms ask for, the catalog refresh in the background ([catalog-refresh.md](catalog-refresh.md)): movies and series are brought up to date with TMDB by how likely they are to change — new movies and series on the air daily, the rest weekly or monthly — within TMDB's limits, and the administrator sees what is due, when each title is refreshed next and why one failed, and can refresh a title or run the queue by hand; pages never wait for it, and the picture cache cleans itself: once a day the pictures nothing refers to any more (for example after TMDB changed a poster) are deleted; there is no size limit; the keyboard focus ring that stands out in both themes (navy in the light one, amber in the dark one); the personal settings in sections (Profile, Preferences, Security, Media servers, API & MCP), each at its own address, with changing one's own password in Security.

## 2. Easy self-hosting

Done: a Docker image (one small program, amd64 and arm64) and a short setup guide with one `docker compose up` ([self-hosting.md](self-hosting.md)); the image is published on GitHub's registry (`ghcr.io/selfhostery/framepage`): `edge` from `main`, and for every release tag its version and `latest`.

Still to do:

- **Running behind a reverse proxy:** trust forwarded headers (client address, HTTPS) only from the proxy, so sign-in protection keeps working per visitor.
- **Backups:** a guide for backing up the database together with its key file, and what happens if the key file is lost.

## 3. Media servers: Plex, later Jellyfin

The plan — what Plex offers, data, sync rules, screens and the order of the pull requests: [media-servers.md](media-servers.md).

Done for Plex:

- **Plex never changes your library by itself:** what it would change comes as suggestions you accept or decline — on the title's page, behind a bell in the navigation, and on a sync screen that previews the changes (also on the first connection).
- **Connecting:** you get a short code to enter on plex.tv/link, as on a TV; if your profile is in someone else's Plex Home, its owner enters the code for you, and you pick your profile (with its PIN). The owner's sign-in is never kept.
- **What you have:** a title page says when the title is on a server you can open, and opens it there; My movies filters by it — kept up to date by an hourly library scan, never asked while a page opens.
- **What you watched:** plays, episodes and ratings in Plex become suggestions within five minutes (polling, no webhooks); Plex's rating and progress are shown beside yours; every play Plex reports is kept with its date and server (a replay after marking a title unwatched in Plex is seen only when the server's owner is connected). Movies get the *Watching* status, also by hand.
- **Nothing slips through:** once a day each account reads everything again and catches what the five-minute poll missed; problems that last (Plex refused the sign-in, a server down for more than a day) wait in the bell until they are gone.

Still to do:

- **Linking by hand** what Plex couldn't match to a movie or a series: today such items are listed with the reason and what to fix in Plex.
- **Jellyfin**, with its own client behind the same interface (its users live on one server; favourites, no ratings).
- **Checking on a real Plex** what was taken from documentation ([the list](media-servers.md#to-check-on-the-real-plex)).

## 4. History and import

- **Watch dates and rewatches:** every time you watched or read something, not just "watched".
- **Import** from CSV exports of other trackers.

## 5. Series and anime

Seasons and episodes, progress per episode, and the statuses *Watching* and *Paused*. Data from TMDB, later anime catalogs as well. The plan — data, API, screens and the order of the pull requests: [tv-series.md](tv-series.md).

**Categories** of movies and series — live action, animation, anime, documentary — set automatically from TMDB's genres and the original language, with a filter in My movies, My series and the administrator's catalog, labels on the pages and a manual edit for administrators: [title-categories.md](title-categories.md). Anime is one of these categories; anime catalogs come later as one more source of data for movies and series, not as a separate type.

## 6. Books and manga

**Books** (built): works from Open Library, without editions and without reading progress — a status and a rating, like a movie; authors are people with their own pages, tied to TMDB's people by Wikidata or IMDb ids; categories fiction, non-fiction and light novel. The plan and the order of the pull requests: [books.md](books.md).

**Manga** (built): manga, manhwa, manhua and the like from AniList (light novels stay books), without reading progress — a status and a rating, with chapters, volumes and whether it is still coming out shown as facts; authors and artists are people with their own pages, never tied to TMDB's or Open Library's by name; categories manga, manhwa, manhua, manfra and OEL manga, from the country of origin. The plan: [manga.md](manga.md).

Possibly audiobook servers such as Audiobookshelf as a source of "what you have".

## 7. More ways in

- **An Android app**, in eight parts ([android.md](android.md#plan)). Done: the first part — signing in with a device session (the e-mail and password in the app, the session's key sent as `Authorization: Bearer`; [development.md](development.md#accounts-and-security)), the navigation, My movies with its filters, and the settings; the second — search and the movie page (the status, the rating in halves, Plex's data and suggestions); the third — series (My series with the tick of the next episode, the series page, seasons and episodes; after the last episode Watched is only offered, and after unmarking one Watching; ticking an episode moves a series in Plan to watch, Paused or Dropped to Watching, as on the website); the fourth — Home with Continue watching and the library types ("What will your library hold?", Settings → Library; a type turned off leaves the menu, Home and the suggestions, while search and a title's page stay, where Add to library turns the type on); the fifth — the bell and Plex's suggestions; the sixth — the administration; the seventh — people (Cast & crew on the movie and the series page, the full lists and a person's page with the filmography, all in the app); the eighth — releases: a tag makes CI build the signed APK and attach it to the GitHub release ([android.md](android.md#releases)).
- **AI assistants** through MCP on the same server: ask what to watch next, log what you watched. The design: [mcp.md](mcp.md).
- **A Telegram bot.**
- **iOS and desktop apps.** Later, on the same API.
- **Access tokens** for all of these: stored only as hashes, with their own permissions and expiry, revocable at any time.

## Later, when there is e-mail

- Confirming the e-mail address, changing it, and resetting a forgotten password by mail.

## Ideas, not decided yet

- Readable movie addresses with the title in them (`/movies/1423191-resident-evil`), with the old ones still working.
- An API reference page in the app, built from `api/openapi.yaml`.
- Downloading the server log from the administrator's settings, with secrets removed.
- **Search that forgives typos** ("Brat Pit" → Brad Pitt). The catalog matches whole words and word beginnings, and TMDB seemingly does not correct typos; other languages already work (the catalog holds English and Russian titles plus the original one, so other translations are found only through TMDB, which matches alternative names). A possible way: a dictionary of popular titles and names from TMDB's free daily exports (no key needed), searched with typo tolerance, plus typo tolerance in our own catalog. When the query is corrected, show it as Google does: "Showing results for Brad Pitt · Search instead for Brat Pit". Books: Open Library's fuzzy search if it has one, otherwise the catalog only. Why it waits: the exports hold only original titles (typos in Russian are caught by the catalog alone), the dictionary has a size and needs updating, and it is unclear when to correct a query and when to leave it.
