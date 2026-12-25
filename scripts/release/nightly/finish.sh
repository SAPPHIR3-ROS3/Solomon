#!/usr/bin/env bash
# Ends the nightly that this commit claimed. An unpublished one is withdrawn.
set -euo pipefail

: "${VER:?Nightly tag required}"
: "${RESULT:?Release result required}"
: "${GITHUB_REPOSITORY:?Repository required}"

claim="refs/nightly/${VER#nightly-}"
head=$(git rev-parse HEAD)
if [[ "$RESULT" != success && -n "$(git ls-remote origin "refs/tags/$VER")" ]]; then
  git fetch --no-tags --depth=2 origin "refs/tags/$VER"
  # The tag holds the commit with the embedded assets, on top of the source.
  if [[ "$(git rev-parse 'FETCH_HEAD^{commit}^')" == "$head" ]]; then
    if gh release view "$VER" --repo "$GITHUB_REPOSITORY" >/dev/null 2>&1; then
      gh release delete "$VER" --repo "$GITHUB_REPOSITORY" --yes
    fi
    git push origin --delete "refs/tags/$VER"
    echo "Withdrew $VER"
  fi
fi
owner=$(git ls-remote origin "$claim" | cut -f1)
if [[ "$owner" == "$head" ]]; then git push --force-with-lease="$claim:$head" origin --delete "$claim"; fi
