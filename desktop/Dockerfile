# The build environment of the desktop app on Linux: Rust, Node (the Tauri CLI
# and the tests), WebKitGTK with its WebDriver, and Xvfb to run the app without
# a screen. It builds the Linux version only, to check the app's logic; the
# Windows installer is built on GitHub Actions (docs/desktop.md).
# The source code is not copied in: desktop/compose.yaml mounts the working copy.
FROM node:26.13.1-bookworm-slim AS node

FROM rust:1.100.1-bookworm

# Tauri's Linux prerequisites (https://v2.tauri.app/start/prerequisites/),
# WebKitWebDriver for tauri-driver, Xvfb and fonts for the screenshots.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libwebkit2gtk-4.1-dev libxdo-dev libssl-dev librsvg2-dev \
        webkit2gtk-driver xvfb xauth fonts-noto-core dbus-x11 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx

# The formatter and the linter, as in CI.
RUN rustup component add rustfmt clippy

# The WebDriver server for Tauri apps (it starts the app and hands the
# commands to WebKitWebDriver); the same version as in CI.
RUN cargo install tauri-driver --version 2.2.0 --locked

WORKDIR /src/desktop
