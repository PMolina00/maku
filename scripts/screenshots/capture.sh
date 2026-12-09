#!/usr/bin/env bash
# Regenerates the README screenshots in docs/screenshots/ from a throwaway demo library.
#
# The demo library only contains dummy videos (ffmpeg test patterns, silent audio) named after
# Blender Foundation open movies (Big Buck Bunny, Sintel, Tears of Steel, Elephants Dream),
# released under Creative Commons. No TMDB key is configured, so no third-party artwork is
# downloaded: the UI shows its own placeholder covers.
#
# Requirements (Linux): go, ffmpeg/ffprobe, node with the `playwright` package installed in
# $PLAYWRIGHT_DIR (default: ./node_modules) and its Chromium downloaded, e.g.:
#   npm i --prefix "$HOME/.cache/maku-shots" playwright
#   npx --prefix "$HOME/.cache/maku-shots" playwright install chromium-headless-shell
#   PLAYWRIGHT_DIR="$HOME/.cache/maku-shots/node_modules" scripts/screenshots/capture.sh
set -euo pipefail

repo="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
port="${MAKU_DEMO_PORT:-18097}"
out="${OUT_DIR:-$repo/docs/screenshots}"
export NODE_PATH="${PLAYWRIGHT_DIR:-$repo/node_modules}"

pid=""
cleanup() {
	[ -n "$pid" ] && kill "$pid" 2>/dev/null && wait "$pid" 2>/dev/null
	rm -rf "$work"
}
trap cleanup EXIT

echo "building maku..."
CGO_ENABLED=0 go -C "$repo" build -trimpath -o "$work/maku" ./cmd/maku

echo "generating the demo library in $work/media..."
make_movie() { # title, year, runtime in minutes, ffmpeg test pattern
	local dir="$work/media/$1 ($2)" secs=$(($3 * 60))
	mkdir -p "$dir"
	# One frame per second keeps the files small while giving them the real runtime.
	ffmpeg -loglevel error -f lavfi -i "$4=size=640x360:rate=1:duration=$secs" 		-f lavfi -i "anullsrc=channel_layout=stereo:sample_rate=48000" 		-c:v libx264 -preset ultrafast -pix_fmt yuv420p -c:a aac -b:a 32k -t "$secs" 		"$dir/$1 ($2).mkv"
}
make_movie "Big Buck Bunny" 2008 10 testsrc2
make_movie "Elephants Dream" 2006 11 smptehdbars
make_movie "Sintel" 2010 15 testsrc
make_movie "Tears of Steel" 2012 12 rgbtestsrc

mkdir -p "$work/data" "$work/cache" "$out"
cat >"$work/maku.yaml" <<YAML
raices: ["$work/media"]
escuchar: ["127.0.0.1:$port"]
ffmpeg: $(command -v ffmpeg)
ffprobe: $(command -v ffprobe)
dir_datos: $work/data
dir_cache: $work/cache
YAML

printf 'demo-password-123\n' | "$work/maku" cuenta crear demo --admin --stdin --config "$work/maku.yaml"

"$work/maku" --config "$work/maku.yaml" >"$work/maku.log" 2>&1 &
pid=$!
for _ in $(seq 1 50); do
	curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1 && break
	sleep 0.2
done

node "$repo/scripts/screenshots/capture.mjs" "http://127.0.0.1:$port" "$out"
echo "screenshots written to $out"
