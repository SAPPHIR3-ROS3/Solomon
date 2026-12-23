#!/usr/bin/env bash
# Makes a release that passed its checks the latest one, for every client.
set -euo pipefail

: "${RELEASE_TAG:?Release tag required}"
: "${PREVIOUS_TAG:?Previous stable tag required}"
: "${GITHUB_REPOSITORY:?Repository required}"

latest() { gh api "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name; }

current=$(latest)
[[ "$current" == "$PREVIOUS_TAG" ]] || { echo "::error::The latest release changed from $PREVIOUS_TAG to $current"; exit 1; }
gh release edit "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --prerelease=false --latest
for attempt in $(seq 1 30); do
  if [[ "$(latest)" == "$RELEASE_TAG" ]]; then
    echo "Published $RELEASE_TAG"
    exit 0
  fi
  sleep 2
done
echo "::error::$RELEASE_TAG did not become the latest release"
exit 1
