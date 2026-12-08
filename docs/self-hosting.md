# Self-hosting

How to run Framepage on your own server with Docker. Framepage is one program with a built-in database; the image holds nothing else, and all your data is in one folder.

> **The image is not published yet.** For now you build it yourself from this repository (step 1). Once it is published, step 1 goes away and `image:` points at the registry.

You need a computer that runs [Docker](https://docs.docker.com/engine/install/) with Compose (`docker compose`), on x86-64 (amd64) or 64-bit ARM (arm64, e.g. a Raspberry Pi 4 or 5), and a free [TMDB API key](https://www.themoviedb.org/settings/api) for the movie data.

## 1. Build the image

```sh
git clone https://github.com/selfhostery/framepage.git
cd framepage
docker build -t framepage .
```

This takes a few minutes the first time and gives you a local image called `framepage`.

## 2. Start it

Make a folder for Framepage anywhere you like (for example `~/framepage`), put this file into it as `compose.yaml` (it is also in the repository as [compose.example.yaml](compose.example.yaml)), and start it from that folder:

```yaml
services:
  framepage:
    image: framepage
    container_name: framepage
    restart: unless-stopped
    ports:
      - "4080:4080"
    volumes:
      - ./data:/data
```

```sh
docker compose up -d
```

Framepage is now on port 4080 of that computer: `http://<server>:4080`. `docker compose ps` shows it as `healthy` once it is ready; `docker compose logs` shows what it says.

**Create the administrator right away (next step):** until then, anyone who can reach port 4080 can do it instead of you. If the port can be reached from the internet, first publish it on the loopback address only (`"127.0.0.1:4080:4080"`, see [Behind a reverse proxy](#behind-a-reverse-proxy)) and do the first visit from the server itself or through your proxy.

## 3. First visit

Plain `http://` is fine on your home network, but it is not encrypted: any device on that network could read your administrator password and TMDB key, so use it only on a network you trust. Over the internet, put Framepage behind a reverse proxy with HTTPS first ([below](#behind-a-reverse-proxy)): your password and the TMDB key travel in the requests.

1. Open `http://<server>:4080`. The first visit asks you to **create the administrator**: the account that manages the server.
2. In **Server settings** (in the menu, under **Administration**; **Server** in the narrow icon rail), add your **TMDB key**. Until then only the server's own catalog can be searched, and it starts empty.
3. Optional: in the same place, decide whether other people may register, and add an MDBList key for IMDb, Rotten Tomatoes and Metacritic ratings.

## Your data

Everything Framepage keeps is in the `data` folder next to `compose.yaml`:

| What | Meaning |
|---|---|
| `framepage.db` (with `-wal` and `-shm` files next to it) | the database: accounts, lists, the catalog |
| `secret.key` | the key that encrypts the TMDB and MDBList keys and the users' Plex sign-ins in the database. Keep it together with the database: without it they can't be read, and the administrator has to enter the keys again (and users connect Plex again) |
| `images/`, `video-thumbs/` | posters, photos and video pictures downloaded once; if lost, they are downloaded again when needed. Ten minutes after start and then once a day Framepage deletes the pictures that nothing refers to any more (older than 24 hours), so the folders do not grow with changes at TMDB |

To back up, stop Framepage (`docker compose stop`), copy the whole `data` folder, and start it again (`docker compose start`). When the container runs as root (the default), only root can read `secret.key`, so copy as root into a new folder each time, e.g. `sudo cp -a data /backup/framepage-$(date +%F)`; a copy made as a normal user silently misses the key.

The container runs as root, so Docker creates `data` and the files in it as owned by root. To change or delete them by hand on the server, use `sudo`, or run Framepage as your own user (below).

### Running as your own user

If you'd rather not run the container as root, create the `data` folder yourself **before the first start** and tell Compose which user to run as: your own user and group ids, which `id -u` and `id -g` print (often `1000`).

```sh
mkdir data
```

```yaml
services:
  framepage:
    image: framepage
    user: "1000:1000"
    # … the rest as above
```

If Framepage already ran as root, first give the folder to that user: `sudo chown -R 1000:1000 data`. If the folder doesn't belong to the user, Framepage can't write to it and stops with an error in `docker compose logs`.

## Updating

In the repository folder, get the new code and build the image again, then restart Framepage from its own folder:

```sh
git pull
docker build -t framepage .
cd ~/framepage            # the folder with compose.yaml
docker compose up -d
```

The database is brought up to date by itself when the new version starts. Back up `data` first.

## Behind a reverse proxy

To serve Framepage under your own domain with HTTPS (nginx, Caddy, Traefik, Nginx Proxy Manager and the like), let only the proxy reach it: publish the port on the loopback address,

```yaml
    ports:
      - "127.0.0.1:4080:4080"
```

and point the proxy at `http://127.0.0.1:4080`.

If the proxy itself runs in Docker (Nginx Proxy Manager, Traefik, Caddy in a container), `127.0.0.1` is the proxy's own container. Put both containers on one Docker network instead and point the proxy at `http://framepage:4080`; Framepage then needs no `ports:` at all:

```yaml
services:
  framepage:
    image: framepage
    container_name: framepage
    restart: unless-stopped
    volumes:
      - ./data:/data
    networks: [proxy]

networks:
  proxy:
    external: true   # the network your proxy container is on
```

The proxy must send `X-Forwarded-Proto: https` (most do by default): Framepage then marks its sign-in cookie as HTTPS-only. Framepage doesn't use the visitor's address from the proxy yet, so the limit on failed sign-ins counts all visitors coming through the proxy together; this is on the [roadmap](roadmap.md#2-easy-self-hosting).

## Settings

The image needs no settings: it listens on port 4080 and keeps its data in `/data`. The environment variables Framepage understands are listed in [development.md](development.md#configuration); the others are for tests only.
