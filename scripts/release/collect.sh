#!/usr/bin/env bash
set -euo pipefail

: "${VER:?Release tag required}"

for asset in desktop-dist/solomon-desktop-*; do
  [ -e "$asset" ] || continue
  suffix=${asset##*/solomon-desktop-}
  cp "$asset" "dist/solomon-desktop-${VER}-${suffix}"
done
for asset in desktop-dist/solomon-standalone-*; do
  [ -e "$asset" ] || continue
  suffix=${asset##*/solomon-standalone-}
  cp "$asset" "dist/solomon-standalone-${VER}-${suffix}"
done
cd dist
sha256sum solomon-* solomonh-* > checksums.txt
