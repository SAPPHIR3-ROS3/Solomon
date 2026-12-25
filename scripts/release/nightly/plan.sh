#!/usr/bin/env bash
# Makes the commit that just passed CI the nightly of today, unless another one
# passed earlier. The claim is a ref that only one run can create.
set -euo pipefail

: "${GITHUB_OUTPUT:?Step output required}"

day=$(TZ=Europe/Rome date -d "${PASSED_AT:-now}" +%Y-%m-%d)
ver="nightly-$day"
claim="refs/nightly/$day"
head=$(git rev-parse HEAD)

skip() {
  echo "$ver: $1"
  exit 0
}

refs=$(git ls-remote origin "refs/tags/$ver" "$claim")
if [[ -n "$refs" && "$refs" != "$head"$'\t'"$claim" ]]; then skip "an earlier commit passed first"; fi
if ! bash "$(dirname "${BASH_SOURCE[0]}")/../../check_release_workflow_permissions.sh"; then
  skip "left to a commit with the current workflows"
fi
if [[ -z "$refs" ]] && ! git push --force-with-lease="$claim:" origin "HEAD:$claim"; then
  refs=$(git ls-remote origin "$claim")
  [[ -n "$refs" ]] || { echo "::error::$claim was not created"; exit 1; }
  skip "an earlier commit passed first"
fi
# The claim is removed after the tag exists: the tag may have appeared since.
refs=$(git ls-remote origin "refs/tags/$ver")
if [[ -n "$refs" ]]; then
  git push origin --delete "$claim"
  skip "an earlier commit passed first"
fi
echo "ver=$ver" >> "$GITHUB_OUTPUT"
echo "$ver: $head"
