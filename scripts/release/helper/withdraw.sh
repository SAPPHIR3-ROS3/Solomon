#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"

TAG=$(gh release view --repo "$GITHUB_REPOSITORY" --json tagName --jq .tagName)
rm -rf backup dist
mkdir -p backup dist
gh release download "$TAG" --repo "$GITHUB_REPOSITORY" --pattern checksums.txt --pattern checksums.txt.sig --dir backup
openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release_key.pem \
  -in backup/checksums.txt -sigfile backup/checksums.txt.sig
escaped=${TAG//./\\.}
REVISION=$(sed -nE "s/.*solomonh-${escaped}-r([0-9]+)-.*/\1/p" backup/checksums.txt | sort -n | tail -1)
[[ -n "$REVISION" ]] || { echo "::error::$TAG has no helper revision to withdraw"; exit 1; }

grep -Ev "solomonh-${escaped}-r${REVISION}-" backup/checksums.txt > dist/checksums.txt
bash scripts/release/sign.sh
TAG=$TAG REVISION=$REVISION MANIFEST_DIR=dist bash scripts/release/helper/rollback.sh
