#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PC_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_DIR="$(cd "$PC_DIR/.." && pwd)"
PORTABLE_STATIC="$REPO_DIR/portable/static"
ASSETS_DIR="$PC_DIR/assets"

echo "[1/5] Preparing directories..."
mkdir -p "$ASSETS_DIR/pieces" "$ASSETS_DIR/boards" "$ASSETS_DIR/sounds" "$ASSETS_DIR/engine"

echo "[2/5] Converting piece sets (SVG -> 160x160 PNG)..."
for set_dir in "$PORTABLE_STATIC/images/pieces"/*; do
  [ -d "$set_dir" ] || continue
  set_name="$(basename "$set_dir")"
  out_dir="$ASSETS_DIR/pieces/$set_name"
  mkdir -p "$out_dir"
  for f in "$set_dir"/*; do
    [ -f "$f" ] || continue
    base="$(basename "$f")"
    ext="${base##*.}"
    stem="${base%.*}"
    if [ "$ext" = "svg" ]; then
      rsvg-convert -w 160 -h 160 "$f" -o "$out_dir/$stem.png"
    else
      cp -f "$f" "$out_dir/$base"
    fi
  done
  echo "  - $set_name"
done

echo "[3/5] Converting board textures (SVG -> 512x512 PNG)..."
for bf in "$PORTABLE_STATIC/images/boards"/*.svg; do
  [ -f "$bf" ] || continue
  stem="$(basename "${bf%.*}")"
  rsvg-convert -w 512 -h 512 "$bf" -o "$ASSETS_DIR/boards/$stem.png"
  echo "  - $stem"
done

echo "[4/5] Copying sounds, ECO database, and app icon..."
cp -f "$PORTABLE_STATIC/sounds/standard/Move.mp3" "$ASSETS_DIR/sounds/Move.mp3"
cp -f "$PORTABLE_STATIC/sounds/standard/Capture.mp3" "$ASSETS_DIR/sounds/Capture.mp3"
cp -f "$PORTABLE_STATIC/sounds/other/success.mp3" "$ASSETS_DIR/sounds/success.mp3"
cp -f "$PORTABLE_STATIC/sounds/other/error.mp3" "$ASSETS_DIR/sounds/error.mp3"
cp -f "$PORTABLE_STATIC/eco/eco.tsv" "$ASSETS_DIR/eco.tsv"
cp -f "$PORTABLE_STATIC/android-chrome-512x512.png" "$ASSETS_DIR/icon.png"

echo "[5/5] Building static Windows x86-64 Stockfish 11 (classic eval, no NNUE)..."
SF_GZ="$ASSETS_DIR/engine/stockfish_win64.exe.gz"
if [ -s "$SF_GZ" ] && [ "${FORCE_STOCKFISH_BUILD:-0}" != "1" ]; then
  echo "  - $SF_GZ already exists, skipping (set FORCE_STOCKFISH_BUILD=1 to rebuild)."
else
  SF_TMP="/tmp/sf11_build"
  rm -rf "$SF_TMP"
  mkdir -p "$SF_TMP"
  git clone --depth 1 --branch sf_11 https://github.com/official-stockfish/Stockfish.git "$SF_TMP/src_repo"
  MINGW_GPP="x86_64-w64-mingw32-g++-posix"
  if ! command -v "$MINGW_GPP" >/dev/null 2>&1; then
    MINGW_GPP="x86_64-w64-mingw32-g++"
  fi
  "$MINGW_GPP" -O3 -std=c++11 -DNDEBUG -DIS_64BIT -DUSE_POPCNT -static \
    "$SF_TMP/src_repo/src"/*.cpp "$SF_TMP/src_repo/src/syzygy/tbprobe.cpp" \
    -lpthread -o "$SF_TMP/stockfish_win64.exe"
  x86_64-w64-mingw32-strip -s "$SF_TMP/stockfish_win64.exe"
  gzip -9 -c "$SF_TMP/stockfish_win64.exe" > "$SF_GZ"
  rm -rf "$SF_TMP"
  echo "  - Built and compressed: $(du -h "$SF_GZ" | cut -f1)"
fi

echo "Done! Assets summary:"
du -sh "$ASSETS_DIR"/*
