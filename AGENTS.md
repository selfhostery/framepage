# AGENTS.md

How AI coding agents (Claude Code, Codex, Cursor and others) work in this repository. People are welcome to read it too.

Framepage is a self-hosted personal log of the movies you watch — later series, anime, books and manga. See [README.md](README.md) for what it is and where it is going.

> The code is being published step by step. This file grows with it: commands, the code map and conventions for each part are added together with that part.

## Rules

1. **Docs follow the code.** A change that affects what the project does, how it is run or how it is built updates the matching docs in the same pull request.
   - [README.md](README.md) stays **short and written for people**: what Framepage is, why, its status and plans. Details go to `docs/`, and README only links to them.
   - This file is updated whenever the way of working changes.
2. **Tests are part of the work.** A feature is finished only with its tests, and only when the whole suite passes. Priority: UI tests → API tests → unit tests where the logic is tricky. Tests never call real outside services; they use fakes.
3. **One API for every client.** The web app, and later Android, a Telegram bot and AI assistants, all go through the same API and the same rules. Permissions are decided on the server, never only in a client.
4. **Speed is a requirement.** Opening a page never waits on an outside service. External calls happen only on an explicit user action or in the background.
5. **Nothing secret or personal in the repository.** No API keys, tokens, passwords, databases or data folders, real e-mail addresses, server names or IP addresses — not in code, tests, docs or commit messages.
6. **Stay in scope.** Do what the task asks. Put other ideas in the pull request description or an issue instead of building them.

## Pull requests

- Every change reaches `main` through a pull request; nothing is pushed to `main` directly.
- One pull request is one step that makes sense on its own. Its description says what changed and why, in plain English.
- Commit messages: a short summary line, then what and why.
- Before opening a pull request: the checks and the full test suite pass, and the docs are up to date.
