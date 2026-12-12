<p align="center">
  <img src="docs/assets/logo.svg" width="96" height="96" alt="Framepage logo">
</p>

<h1 align="center">Framepage</h1>

<p align="center">
  <b>Your own log of everything you watch and read — on your own server</b>
</p>

---

Framepage keeps track of the movies and series you have watched and want to watch: find a movie or a series, put it in your library, rate it. It runs on your own server, so your library and your habits stay with you. A family or a small group can share one server, each with a private library.

Movie data comes from [TMDB](https://www.themoviedb.org/).

## Why

- **Private.** No account at someone else's service, no tracking, no ads.
- **Fast.** Pages open from a local database, never waiting on an outside service.
- **Simple to host.** One small program with a built-in database; nothing else to run.

## Status

Early development. Movies come first; the code is being published here step by step. So far: accounts, the web app in English and Russian with light and dark themes, searching for movies, putting them in your library, and a page for every movie with your status and half-star rating. AI assistants can connect through MCP to work with your library ([docs/mcp.md](docs/mcp.md)). An Android app has started: it signs in, shows what you are watching on its Home, searches, shows your movies and series and a page for every title with your status, rating and episodes ([docs/android.md](docs/android.md)).

**Plex:** connect your Plex account or your Plex Home profile in Settings → Media servers with a short code entered on plex.tv/link (Framepage never gets your password). Framepage then shows which titles are on your servers, Plex's rating and progress beside yours, and the history of what you played. What Plex would change in your library — a movie watched, episodes ticked, a rating — comes as a suggestion you accept or decline; Plex never changes your library by itself, and Framepage never writes to Plex. Details: [docs/media-servers.md](docs/media-servers.md).

To run it on your own server with Docker, see [docs/self-hosting.md](docs/self-hosting.md) (for now you build the image yourself). To run it for development, `docker compose up` is all you need; see [docs/development.md](docs/development.md).

## Plans

1. **Movies** — search, your library with statuses and ratings, a page for every movie.
2. **Easy self-hosting** — a Docker image and a short setup guide.
3. **Media servers** — Plex works; linking unmatched items by hand and Jellyfin come later.
4. **Series and anime**, then **books and manga**.
5. **More ways in** — an Android app, a Telegram bot, and access for AI assistants.

The details are in the [roadmap](docs/roadmap.md).

## Built with AI

Framepage is developed with AI coding assistants based on large language models (mainly Claude). The author decides what to build, approves designs and checks every step in the running app; the code, tests and docs are largely written by the AI. Every change goes through tests and a pull request, and commits made with AI carry a `Co-Authored-By` line.

## License

Framepage is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, change and share it; if you let other people use a modified version — including over a network — you must share your changes under the same license.
