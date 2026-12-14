#!/bin/sh
# Starts a built Framepage image the way docs/compose.example.yaml does (a
# ./data folder next to the compose file) and checks that it works: the
# container becomes healthy, /api/health answers 200, / serves the web app and
# the database appears in ./data. CI runs it for every pull request
# (.github/workflows/image.yml); by hand:
#
#   docker build -t framepage-smoke .
#   scripts/image-smoke-test.sh framepage-smoke
#
#   IMAGE_USER=1000:1000 scripts/image-smoke-test.sh framepage-smoke
#     the same, run as that user with ./data created beforehand
#     (the variant docs/self-hosting.md describes)
#
#   EXPECT_VERSION=0.1.0 scripts/image-smoke-test.sh framepage-smoke
#     also checks the version the program reports when it starts
#
# It uses its own Compose project (one per run unless SMOKE_PROJECT is set)
# and port (SMOKE_PORT) and removes the container and the temporary folder at the end.
set -eu

image=${1:?usage: image-smoke-test.sh <image>}
project=${SMOKE_PROJECT:-framepage-smoke-$$}
port=${SMOKE_PORT:-14080}
repo=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d)

compose() { docker compose -p "$project" -f "$dir/compose.yaml" -f "$dir/override.yaml" "$@"; }

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then compose logs --tail 50 || true; fi
  compose down --volumes --remove-orphans >/dev/null 2>&1 || true
  # Files the container wrote as root can't be deleted by a normal user, and
  # the Framepage image has no shell: remove them with a tiny image that has one.
  docker run --rm -v "$dir:/w" busybox:1.37.0 rm -rf /w/data >/dev/null 2>&1 || true
  rm -rf "$dir"
  exit "$status"
}
trap cleanup EXIT INT TERM

cp "$repo/docs/compose.example.yaml" "$dir/compose.yaml"
{
  echo "services:"
  echo "  framepage:"
  echo "    image: $image"
  echo "    container_name: !reset null"
  echo "    ports: !override"
  echo "      - \"127.0.0.1:$port:4080\""
  if [ -n "${IMAGE_USER:-}" ]; then echo "    user: \"$IMAGE_USER\""; fi
} >"$dir/override.yaml"
if [ -n "${IMAGE_USER:-}" ]; then mkdir "$dir/data"; fi

compose up -d --quiet-pull

echo "waiting for the container to become healthy"
i=0
while :; do
  health=$(docker inspect -f '{{.State.Health.Status}}' "$(compose ps -q framepage)")
  [ "$health" = healthy ] && break
  i=$((i + 1))
  if [ "$health" = unhealthy ] || [ "$i" -ge 60 ]; then
    echo "FAIL: container is $health"
    exit 1
  fi
  sleep 2
done

base=http://127.0.0.1:$port
code=$(curl -s -o /dev/null -w '%{http_code}' "$base/api/health")
[ "$code" = 200 ] || { echo "FAIL: /api/health answered $code"; exit 1; }
curl -sf "$base/" | grep -q '<div id="root">' || { echo "FAIL: / does not serve the web app"; exit 1; }
[ -s "$dir/data/framepage.db" ] || { echo "FAIL: no database in ./data"; exit 1; }
[ -s "$dir/data/secret.key" ] || { echo "FAIL: no key file in ./data"; exit 1; }
if [ -n "${EXPECT_VERSION:-}" ]; then
  compose logs framepage | grep -q "framepage started.* version=$EXPECT_VERSION " \
    || { echo "FAIL: the image does not report version $EXPECT_VERSION"; exit 1; }
fi

echo "OK: $image is healthy, serves the API and the web app, keeps its data in ./data"
