# The Framepage image for running it on your own server: one Go binary with
# the web app inside, nothing else. Setup: docs/self-hosting.md.
#
#   docker build -t framepage .
#
# The build stages run on the builder's own platform and cross-compile, so an
# arm64 image builds quickly on an amd64 machine (no emulation):
#   docker buildx build --platform linux/arm64 -t framepage .

# 1. The web app (web/dist).
FROM --platform=$BUILDPLATFORM node:26.13.1-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# 2. The server, with the web app embedded. SQLite is pure Go (modernc), so the
# binary is static and needs no C libraries.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS server
ARG TARGETOS
ARG TARGETARCH
# Shown to signed-in users by /api/health; any version but "dev" also logs at
# info instead of debug (internal/config).
ARG VERSION=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/dist/ web/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X framepage/internal/version.Version=${VERSION}" \
      -o /out/framepage ./cmd/framepage

# 3. The image: distroless "static" has CA certificates (for TMDB over HTTPS)
# and time zones, but no shell or package manager. It runs as root, so a
# ./data folder that Docker creates for a bind mount is writable without extra
# steps; docs/self-hosting.md shows how to run as another user.
FROM gcr.io/distroless/static-debian13@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a
COPY --from=server /out/framepage /framepage
# All the data (database, key file, downloaded posters) lives in /data.
ENV FRAMEPAGE_ADDR=0.0.0.0:4080 \
    FRAMEPAGE_DATA_DIR=/data
VOLUME /data
EXPOSE 4080
HEALTHCHECK --interval=30s --timeout=10s --start-period=20s --retries=3 \
  CMD ["/framepage", "healthcheck"]
ENTRYPOINT ["/framepage"]
