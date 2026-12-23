#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${TAG:?Release tag required}"
: "${REVISION:?Helper revision required}"

retry() {
  local attempt
  for attempt in 1 2 3; do
    "$@" && return 0
    sleep 2
  done
  return 1
}

manifest=${MANIFEST_DIR:-backup}
failed=0
if [[ -f "$manifest/checksums.txt" && -f "$manifest/checksums.txt.sig" ]]; then
  openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release_key.pem \
    -in "$manifest/checksums.txt" -sigfile "$manifest/checksums.txt.sig"
  retry gh release upload "$TAG" "$manifest/checksums.txt" "$manifest/checksums.txt.sig" --repo "$GITHUB_REPOSITORY" --clobber || failed=1
else
  echo "No manifest backup: the release manifest was not replaced."
fi

prefix="solomonh-${TAG}-r${REVISION}-"
for asset in $(gh release view "$TAG" --repo "$GITHUB_REPOSITORY" --json assets --jq '.assets[].name'); do
  if [[ "$asset" == "$prefix"* ]]; then
    retry gh release delete-asset "$TAG" "$asset" --repo "$GITHUB_REPOSITORY" --yes || failed=1
  fi
done
check=$(mktemp -d)
if retry gh release download "$TAG" --repo "$GITHUB_REPOSITORY" --pattern checksums.txt --pattern checksums.txt.sig --dir "$check" --clobber; then
  openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release_key.pem \
    -in "$check/checksums.txt" -sigfile "$check/checksums.txt.sig" || failed=1
  if grep -Fq "$prefix" "$check/checksums.txt"; then failed=1; fi
else
  failed=1
fi
rm -rf "$check"
[[ "$failed" == 0 ]] || { echo "::error::Helper rollback incomplete: revision $REVISION of $TAG may still be published. Run the workflow with Withdraw helper revision."; exit 1; }
echo "Withdrew helper revision $REVISION of $TAG"
