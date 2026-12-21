#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

echo "[1/4] Verifying embedded assets..."
if [ ! -s "assets/engine/stockfish_win64.exe.gz" ]; then
  echo "Assets missing. Running scripts/prepare_assets.sh..."
  bash scripts/prepare_assets.sh
fi

echo "[2/4] Cross-compiling Mistudy-PC.exe (Windows 64-bit native GUI, static)..."
mkdir -p dist
if command -v clang >/dev/null 2>&1 && [ -x /usr/bin/x86_64-w64-mingw32-ld ]; then
  WIN_CC="clang --target=x86_64-w64-mingw32 -fuse-ld=/usr/bin/x86_64-w64-mingw32-ld"
else
  WIN_CC="x86_64-w64-mingw32-gcc"
fi
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC="$WIN_CC" \
  go build -trimpath -ldflags="-compressdwarf=false -H=windowsgui -s -w -extldflags=-static" \
  -o dist/Mistudy-PC.exe ./cmd/mistudy-pc

echo "[3/4] Inspecting PE binary..."
file dist/Mistudy-PC.exe
x86_64-w64-mingw32-objdump -p dist/Mistudy-PC.exe | grep -E "Subsystem|DLL Name" || true

echo "[4/4] Packaging Mistudy-PC-windows-x64.zip..."
rm -f Mistudy-PC-windows-x64.zip
(cd dist && cp -f ../LEEME-PC.txt LEEME-PC.txt && zip -9 ../Mistudy-PC-windows-x64.zip Mistudy-PC.exe LEEME-PC.txt)
ls -lh dist/Mistudy-PC.exe Mistudy-PC-windows-x64.zip
echo "Done!"
