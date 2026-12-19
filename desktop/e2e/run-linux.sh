#!/bin/sh
# The Linux run of desktop/compose.yaml: builds the app and runs its UI tests
# under Xvfb, against the test stand's server. Screenshots: e2e/screenshots.
set -eu

# Files made here belong to the owner of the working copy, not to root.
owner=$(stat -c %u:%g /src)
trap 'chown -R "$owner" dist src-tauri/gen src-tauri/permissions e2e/screenshots 2>/dev/null || true' EXIT

npm ci --no-audit --no-fund
npx tauri build --no-bundle
export APP_PATH="$CARGO_TARGET_DIR/release/Framepage"
# A first start every time: no settings and no cookies left from a run before.
rm -rf "$HOME/.config/io.github.selfhostery.framepage" "$HOME/.local/share/io.github.selfhostery.framepage" "$HOME/.config/autostart/Framepage.desktop"
rm -rf e2e/screenshots
# The system's browser: a stand-in that writes down what the app hands it.
fake=$(mktemp -d)
export OPENED_LOG="$fake/opened.log"
printf '#!/bin/sh\necho "$@" >> "%s"\n' "$OPENED_LOG" > "$fake/xdg-open"
chmod +x "$fake/xdg-open"
export PATH="$fake:$PATH"
# A D-Bus session of its own: the app's tray icon and notifications go there,
# to the tests' stand-ins for a desktop's (e2e/dbus-fakes.mjs).
dbus-run-session -- xvfb-run -a -s "-screen 0 1440x960x24" npm run test:e2e
