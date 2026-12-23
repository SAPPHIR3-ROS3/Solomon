#!/usr/bin/env bash
# Builds the desktop of musl systems (Alpine) for the architecture of this
# machine. It needs Docker and the interface that the glibc build has staged.
set -euo pipefail

output="${1:?Output file required}"
version="$(go list -m -f '{{.GoVersion}}')"
mkdir -p "$(dirname "$output")"
docker run --rm -v "$PWD:/src" -w /src -e OUTPUT="$output" -e OWNER="$(id -u):$(id -g)" "golang:${version}-alpine" sh -euc '
  apk add --no-cache build-base pkgconf gtk+3.0-dev webkit2gtk-4.1-dev >/dev/null
  CGO_ENABLED=1 GOFLAGS=-buildvcs=false go build -trimpath -tags desktop,production,webkit2_41 -ldflags "-s -w" -o "$OUTPUT" ./gui/desktop
  chown "$OWNER" "$OUTPUT"
'
