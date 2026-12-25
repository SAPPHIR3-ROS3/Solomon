#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${TAG:?Release tag required}"
: "${REVISION:?Helper revision required}"

latest=$(gh release view --repo "$GITHUB_REPOSITORY" --json tagName --jq .tagName)
[[ "$latest" == "$TAG" ]] || { echo "::error::The latest release changed from $TAG to $latest"; exit 1; }

rm -rf backup dist
mkdir -p backup dist
gh release download "$TAG" --repo "$GITHUB_REPOSITORY" --pattern checksums.txt --pattern checksums.txt.sig --dir backup
openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release_key.pem \
  -in backup/checksums.txt -sigfile backup/checksums.txt.sig
if grep -Eq "solomonh-${TAG//./\\.}-r${REVISION}-" backup/checksums.txt; then
  echo "::error::Revision $REVISION already exists in $TAG"
  exit 1
fi

for spec in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  goos=${spec%/*}
  goarch=${spec#*/}
  out="dist/solomonh-${TAG}-r${REVISION}-${goos}-${goarch}"
  [[ "$goos" == windows ]] && out="${out}.exe"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath \
    -ldflags="-s -w -X main.version=$TAG -X main.revision=$REVISION" -o "$out" ./cmd/solomonh
  bash scripts/release/helper/installable.sh "$goos" "$out"
done

cp backup/checksums.txt dist/checksums.txt
(cd dist && sha256sum solomonh-* >> checksums.txt)
bash scripts/release/sign.sh
