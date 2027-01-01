#!/usr/bin/env bash
set -euo pipefail

: "${VER:?Release tag required}"

# Capture the source tree before creating release outputs or stamping versions.
SOURCE_TREE=$(go run ./scripts/source_identity)
COMMIT_TREE=$(git rev-parse 'HEAD^{tree}')
COMMIT=$(git rev-parse HEAD)
mkdir -p dist
for spec in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  goos="${spec%/*}"
  goarch="${spec#*/}"
  out="dist/solomon-${VER}-${goos}-${goarch}"
  if [ "$goos" = "windows" ]; then
    out="${out}.exe"
  fi
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="-s -w -X solomon/internal/agent/commands.version=$VER -X solomon/internal/agent/commands.commit=$COMMIT -X solomon/internal/agent/commands.sourceTree=$SOURCE_TREE -X solomon/internal/agent/commands.commitTree=$COMMIT_TREE" -o "$out" ./cmd/solomon
  helper="dist/solomonh-${VER}-${goos}-${goarch}"
  if [ "$goos" = "windows" ]; then
    helper="${helper}.exe"
  fi
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="-s -w -X main.version=$VER" -o "$helper" ./cmd/solomonh
  bash scripts/release/helper/installable.sh "$goos" "$helper"
done
if [[ "$VER" == nightly-* ]]; then
  version=$("./dist/solomon-${VER}-linux-amd64" version --binary)
  grep -Fxq "$VER" <<< "$version"
fi
