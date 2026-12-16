<p align="center">
  <img src="docs/assets/logo.svg" width="96" height="96" alt="Framepage logo">
</p>

<h1 align="center">Framepage</h1>

<p align="center">
  <b>Everything you watch and read, in one place</b>
</p>

---

Framepage keeps track of what you watch and read. Add a title to your library, give it a status and rate it. Connect your media server and Framepage suggests updates from what you watch there. It runs on your own server, so your library stays yours.

## Why

New media servers and new takes on the *arr stack appear almost every day. Trying them is fun, but every move means carrying your history over again. Framepage is meant to be the one simple source of truth for what you watch and read. It does one job well and connects to whatever you run next.

- **Private.** Your library and your habits stay on your server. No tracking, no ads.
- **Fast.** Pages open from your own database. An outside service is asked only once, when a title is new.
- **Simple to host.** One Docker container with a built-in database. Nothing else to run. See [docs/self-hosting.md](docs/self-hosting.md).
- **Shared.** Invite family and friends to your server. Each person keeps a private library.
- **Your way.** Use Framepage in the browser, in the Android app, through the API or with an AI assistant over MCP. iOS and desktop apps are planned, and plugins for tools like Obsidian are welcome. You choose how it fits into your day.
- **Open.** Read and audit the code, fork it, open an issue, suggest a feature or send a pull request.
- **Built with AI.** Developed with AI from day one, and pull requests made with AI are welcome. [See below](#built-with-ai).

## Built with AI

Framepage is written with AI coding assistants, mainly Claude, and that is on purpose. New media servers and tools appear faster than one person can follow, and AI lets the project keep up without losing its core. The author decides what to build, approves the designs and checks every step in the running app. The code, tests and docs are largely written by AI.

Pull requests made with AI are welcome. They go through the same tests and review as any other change.

## Titles: track, follow and discover

A title is anything you watch or read, such as a movie, a series, a book or a manga. Every title gets your status and rating, and every person behind it has a page with all their work.

- **Movies and series** in any category, from live action and animation to anime and documentaries. Cast and crew, trailers, and ratings from IMDb, Rotten Tomatoes and Metacritic. Films of one franchise are gathered on one page.
- **Series** add seasons and episodes, so you tick each episode you have seen and always know what comes next.
- **Books** in fiction, non-fiction and light novels, with their authors.
- **Manga** of every kind, including manhwa and manhua, with chapters, volumes and whether it is still coming out.

Turn off the types you don't need, and Framepage shows just the rest. Nothing is deleted, so you can turn a type back on at any time.

## External integrations

### Where titles come from

- **TMDB.** Movies, series and the people in them. Framepage keeps its own copy, so pages open without waiting for TMDB. **Free API key required.**
- **Open Library.** Books and their authors. **No key needed.**
- **AniList.** Manga and its authors. **No key needed.**
- **MDBList.** Ratings from IMDb, Rotten Tomatoes and Metacritic next to TMDB's. **Optional, free API key required.**

### Media servers

- **Plex.** Framepage sees what you watch there and suggests updates to your library. You accept or decline each one, and Framepage never writes to Plex. **No key needed**, you sign in with a short code on plex.tv. See [docs/media-servers.md](docs/media-servers.md).
- **Jellyfin.** Planned.

## Plans

1. **Movies** — search, your library with statuses and ratings, a page for every movie.
2. **Easy self-hosting** — a Docker image and a short setup guide.
3. **Media servers** — Plex works; linking unmatched items by hand and Jellyfin come later.
4. **Series and anime**, then **books and manga**.
5. **More ways in** — an Android app, a Telegram bot, and access for AI assistants.

The details are in the [roadmap](docs/roadmap.md).

## License

Framepage is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, change and share it; if you let other people use a modified version — including over a network — you must share your changes under the same license.
