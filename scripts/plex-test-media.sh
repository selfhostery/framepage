#!/bin/sh
# Fills the test Plex of compose.plex.yaml: short generated videos named the way
# Plex expects, and three libraries over them. Runs inside the `seed` service
# (alpine, the media volume at /data, Plex at $PLEX_URL); running it again
# keeps what is there.
set -eu

apk add --no-cache --quiet ffmpeg curl >/dev/null

# One two-minute clip (test picture, silent sound) is made once; every video is
# a copy of it with its own name written inside. Plex matches by file and
# folder names, not by content, but it does recognise identical files: if one
# disappears and an identical one appears in the same scan, it takes that for
# a move and carries the watch state over. So no two files are the same.
# Every file is written under a temporary name and renamed when ffmpeg is done,
# so a run that was stopped halfway leaves no broken video behind.
find /data -name '*.part.mp4' -delete
clip=/data/.clip.mp4
if [ ! -f "$clip" ]; then
  ffmpeg -loglevel error -f lavfi -i testsrc=size=320x180:rate=15 \
    -f lavfi -i anullsrc=r=22050:cl=mono -t 120 \
    -c:v libx264 -preset ultrafast -crf 40 -c:a aac -b:a 16k -shortest "$clip.part.mp4"
  mv "$clip.part.mp4" "$clip"
fi

put() { # put <path under /data>
  f="/data/$1"
  [ -f "$f" ] && return
  mkdir -p "$(dirname "$f")"
  ffmpeg -loglevel error -i "$clip" -c copy -metadata comment="$1" "${f%.mp4}.part.mp4"
  mv "${f%.mp4}.part.mp4" "$f"
}

# Movies: well-known ones, remakes that share a title (with and without a
# year), one with a TMDB id in the folder name, one TMDB doesn't have.
put "movies/Inception (2010)/Inception (2010).mp4"
put "movies/Interstellar (2014)/Interstellar (2014).mp4"
put "movies/Arrival (2016)/Arrival (2016).mp4"
put "movies/Total Recall (1990)/Total Recall (1990).mp4"
put "movies/Total Recall (2012)/Total Recall (2012).mp4"
put "movies/Dune (2021) {tmdb-438631}/Dune (2021) {tmdb-438631}.mp4"
put "movies/Solaris/Solaris.mp4"
put "movies/Framepage Home Video (2019)/Framepage Home Video (2019).mp4"

# A second movie library, to try access to part of a server's libraries.
put "family/Spirited Away (2001)/Spirited Away (2001).mp4"
put "family/Paddington (2014)/Paddington (2014).mp4"

# TV: seasons and episodes.
for e in 01 02 03; do put "tv/Breaking Bad (2008)/Season 01/Breaking Bad (2008) - s01e$e.mp4"; done
for e in 01 02; do put "tv/Breaking Bad (2008)/Season 02/Breaking Bad (2008) - s02e$e.mp4"; done
for e in 01 02; do put "tv/Severance (2022)/Season 01/Severance (2022) - s01e$e.mp4"; done

section() { # section <name> <type> <agent> <scanner> <folder>
  if curl -fsS -H 'Accept: application/json' "$PLEX_URL/library/sections" | grep -q "\"title\":\"$1\""; then
    echo "library \"$1\" is there"
    return
  fi
  # Right after its first start Plex answers 400 until its agents are ready.
  for try in 1 2 3 4 5 6 7 8 9 10; do
    if curl -fsS -X POST -G "$PLEX_URL/library/sections" \
      --data-urlencode "name=$1" --data-urlencode "type=$2" --data-urlencode "agent=$3" \
      --data-urlencode "scanner=$4" --data-urlencode "language=en-US" \
      --data-urlencode "location=$5" >/dev/null 2>&1; then
      echo "library \"$1\" created"
      return
    fi
    sleep 3
  done
  echo "could not create library \"$1\"" >&2
  exit 1
}

section "Movies" movie tv.plex.agents.movie "Plex Movie" /data/movies
section "Family Movies" movie tv.plex.agents.movie "Plex Movie" /data/family
section "TV Shows" show tv.plex.agents.series "Plex TV Series" /data/tv

# A new library is scanned by itself; ask again for libraries that already were.
curl -fsS "$PLEX_URL/library/sections/all/refresh" >/dev/null
echo "done: Plex scans and matches the libraries in a minute or two"
