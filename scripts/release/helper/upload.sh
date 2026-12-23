#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${TAG:?Release tag required}"
: "${REVISION:?Helper revision required}"

# A newer push includes these changes and publishes them itself.
if [[ "${GITHUB_EVENT_NAME:-}" == push ]]; then
  newest=$(gh api "repos/$GITHUB_REPOSITORY/commits/main" --jq .sha)
  if [[ "$newest" != "$GITHUB_SHA" ]]; then
    echo "::notice::$newest is newer than this commit and publishes the helper"
    exit 0
  fi
fi

# Checking took a while: publish only onto the release and manifest the
# candidate was made from.
bash "$(dirname "${BASH_SOURCE[0]}")/no_full_release.sh"
latest=$(gh release view --repo "$GITHUB_REPOSITORY" --json tagName --jq .tagName)
[[ "$latest" == "$TAG" ]] || { echo "::error::The latest release changed from $TAG to $latest"; exit 1; }
current=$(mktemp -d)
gh release download "$TAG" --repo "$GITHUB_REPOSITORY" --pattern checksums.txt --dir "$current"
cmp "$current/checksums.txt" backup/checksums.txt || { echo "::error::The manifest of $TAG changed; run the workflow again with Helper revision"; exit 1; }
grep -F "solomonh-${TAG}-r${REVISION}-" dist/checksums.txt > "$current/tried"
# macOS before 15 has only shasum.
if command -v sha256sum >/dev/null; then sha256=(sha256sum); else sha256=(shasum -a 256); fi
(cd dist && "${sha256[@]}" -c "$current/tried")
rm -rf "$current"

# From here a failure needs the rollback.
echo "started=true" >> "${GITHUB_OUTPUT:?Step output required}"
gh release upload "$TAG" dist/solomonh-* --repo "$GITHUB_REPOSITORY"
gh release upload "$TAG" dist/checksums.txt dist/checksums.txt.sig --repo "$GITHUB_REPOSITORY" --clobber
echo "Published helper revision $REVISION of $TAG"
