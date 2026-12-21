#!/bin/sh
# Deterministic build script for Myaoi (喵译) v0.3.1 center-locked teaser film.
# Produces 6 master MP4s (EN/ZH x 16:9, 3:4, 9:16), poster PNGs, web assets, and README animated WebPs.
set -eu

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../../.." && pwd)
LIB=${LIB:-/Users/chenxiansheng/lemo-opuscar}
# macOS headless Chromium page.screenshot() contends on GPU compositor readback above 2 browsers (4+ is slower and times out).
WORKERS=${WORKERS:-2}
export LIB
export LEMO_COLOR=bt709

[ -f "$LIB/core/render/video.mjs" ] || { echo "LIB not found: $LIB" >&2; exit 1; }
command -v img2webp >/dev/null || { echo "img2webp not found on PATH" >&2; exit 1; }

mkdir -p "$HERE/out" "$REPO/website/public/video" "$REPO/docs/assets"

echo "==> 1. Synthesizing beat-locked audio score (out/mix.wav)..."
"$LIB/.venv/bin/python" "$HERE/mix.py"

render_variant() {
  lang="$1"
  ratio="$2"
  size="$3"
  raw="$HERE/out/raw-${lang}-${ratio}.mp4"
  final="$HERE/myaoi-teaser-${lang}-${ratio}.mp4"

  if [ "${RESUME:-0}" = "1" ] && [ -s "$final" ] && [ "$final" -nt "$HERE/index.html" ] && [ "$final" -nt "$HERE/timeline.mjs" ] && [ "$final" -nt "$HERE/mix.py" ]; then
    echo "==> Up-to-date, skipping ${final}"
    return 0
  fi

  echo "==> Rendering ${lang} ${ratio} (${size} @ 60fps, workers=${WORKERS})..."
  (cd "$LIB" && node core/render/video.mjs "$HERE" --fps 60 --workers "$WORKERS" --q "lang=${lang}" --size "$size" --out "$raw")
  echo "==> Muxing ${final} (-14 LUFS, grain=0, bt709)..."
  (cd "$LIB" && LEMO_COLOR=bt709 sh core/render/mux.sh "$raw" "$HERE/out/mix.wav" "$final" 60 0)
}

render_variant en 16x9 1920x1080
render_variant en 3x4  1080x1440
render_variant en 9x16 1080x1920
render_variant zh 16x9 1920x1080
render_variant zh 3x4  1080x1440
render_variant zh 9x16 1080x1920

echo "==> Extracting poster frames..."
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-en-16x9.mp4" -frames:v 1 "$HERE/poster-en-16x9.png"
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-zh-16x9.mp4" -frames:v 1 "$HERE/poster-zh-16x9.png"
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-zh-3x4.mp4"  -frames:v 1 "$HERE/poster-zh-3x4.png"
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-zh-9x16.mp4" -frames:v 1 "$HERE/poster-zh-9x16.png"

echo "==> Copying 16:9 masters and JPEG posters into website/public/video/..."
cp "$HERE/myaoi-teaser-en-16x9.mp4" "$REPO/website/public/video/myaoi-teaser-en.mp4"
cp "$HERE/myaoi-teaser-zh-16x9.mp4" "$REPO/website/public/video/myaoi-teaser-zh.mp4"
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-en-16x9.mp4" -frames:v 1 -q:v 3 "$REPO/website/public/video/myaoi-teaser-en-poster.jpg"
ffmpeg -y -loglevel error -ss 0.02 -i "$HERE/myaoi-teaser-zh-16x9.mp4" -frames:v 1 -q:v 3 "$REPO/website/public/video/myaoi-teaser-zh-poster.jpg"

make_webp() {
  lang="$1"
  src="$HERE/myaoi-teaser-${lang}-16x9.mp4"
  dst="$REPO/docs/assets/myaoi-teaser-${lang}.webp"
  tmp="$HERE/out/webp_${lang}"
  rm -rf "$tmp" && mkdir -p "$tmp"
  echo "==> Encoding looping animated WebP (${dst})..."
  ffmpeg -y -loglevel error -i "$src" -vf "fps=24,scale=960:540:flags=lanczos" "$tmp/f_%04d.png"
  img2webp -loop 0 -d 42 -lossy -q 82 -m 4 "$tmp"/f_*.png -o "$dst"
  rm -rf "$tmp"
}

make_webp en
make_webp zh

echo "==> Cleaning intermediate raw build files..."
rm -rf "$HERE/out"

echo "==> Done! All 6 MP4s, posters, website videos, and README animated WebPs are ready."
