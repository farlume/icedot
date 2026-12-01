#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
OUT_DIR="${ICE_BIN_DIR:-./dist}"
mkdir -p "$OUT_DIR"

TARGETS=(
  "darwin amd64"
  "darwin arm64"
  "linux amd64"
  "linux arm64"
  "windows amd64"
  "windows arm64"
)

for target in "${TARGETS[@]}"; do
  read -r GOOS GOARCH <<< "$target"
  EXT=""
  if [ "$GOOS" = "windows" ]; then
    EXT=".exe"
  fi
  OUT="$OUT_DIR/ice-${GOOS}-${GOARCH}${EXT}"
  echo "Building $OUT ..."
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -ldflags="-s -w" -o "$OUT" ./cmd/ice
done

echo "Done! Binaries placed in $OUT_DIR"
ls -lh "$OUT_DIR"/ice-*
