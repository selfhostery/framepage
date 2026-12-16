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
- **Simple to host.** One Docker container with a built-in database. Nothing else to run.
- **Shared.** Invite family and friends to your server. Each person keeps a private library.
- **Your way.** Use Framepage in the browser, in the Android app, through the API or with an AI assistant over MCP. iOS and desktop apps are planned, and plugins for tools like Obsidian are welcome. You choose how it fits into your day.
- **Open.** Read and audit the code, fork it, open an issue, suggest a feature or send a pull request.
- **Built with AI.** Developed with AI from day one, and pull requests made with AI are welcome. [See below](#built-with-ai).

## Built with AI

Framepage is written with AI coding assistants, mainly Claude, and that is on purpose. New media servers and tools appear faster than one person can follow, and AI lets the project keep up without losing its core. The author decides what to build, approves the designs and checks every step in the running app. The code, tests and docs are largely written by AI.

Pull requests made with AI are welcome. They go through the same tests and review as any other change.

## Status

Early development. Movies come first; the code is being published here step by step. So far: accounts, the web app in English and Russian with light and dark themes, searching for movies, putting them in your library, and a page for every movie with your status and half-star rating. AI assistants can connect through MCP to work with your library ([docs/mcp.md](docs/mcp.md)). An Android app has started: it signs in, shows what you are watching on its Home, searches, shows your movies and series and a page for every title with your status, rating and episodes ([docs/android.md](docs/android.md)).

**Plex:** connect your Plex account or your Plex Home profile in Settings → Media servers with a short code entered on plex.tv/link (Framepage never gets your password). Framepage then shows which titles are on your servers, Plex's rating and progress beside yours, and the history of what you played. What Plex would change in your library — a movie watched, episodes ticked, a rating — comes as a suggestion you accept or decline; Plex never changes your library by itself, and Framepage never writes to Plex. Details: [docs/media-servers.md](docs/media-servers.md).

To run it on your own server with Docker, see [docs/self-hosting.md](docs/self-hosting.md). To run it for development, `docker compose up` is all you need; see [docs/development.md](docs/development.md).

## Plans

1. **Movies** — search, your library with statuses and ratings, a page for every movie.
2. **Easy self-hosting** — a Docker image and a short setup guide.
3. **Media servers** — Plex works; linking unmatched items by hand and Jellyfin come later.
4. **Series and anime**, then **books and manga**.
5. **More ways in** — an Android app, a Telegram bot, and access for AI assistants.

The details are in the [roadmap](docs/roadmap.md).

## License

Framepage is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, change and share it; if you let other people use a modified version — including over a network — you must share your changes under the same license.
