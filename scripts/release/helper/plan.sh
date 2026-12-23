#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${GITHUB_OUTPUT:?Step output required}"
: "${EVENT_NAME:?Event required}"

bash "$(dirname "${BASH_SOURCE[0]}")/no_full_release.sh"

tag=$(gh release view --repo "$GITHUB_REPOSITORY" --json tagName --jq .tagName)
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "::error::Invalid latest release tag: $tag"; exit 1; }
escaped=${tag//./\\.}
current=$(gh release view "$tag" --repo "$GITHUB_REPOSITORY" --json assets --jq '.assets[].name' |
  sed -nE "s/^solomonh-${escaped}-r([0-9]+)-.*/\1/p" | sort -n | tail -1)

unchanged_since() { git diff --quiet "$1" HEAD -- cmd/solomonh internal/vault; }

skip=false
if [[ "$EVENT_NAME" == push ]]; then
  # The last push whose whole run passed: what changed since then was never
  # published, also when the push that changed it failed.
  base=$(gh run list --repo "$GITHUB_REPOSITORY" --workflow release.yml --branch main --event push --status success --limit 1 --json headSha --jq '.[0].headSha // ""')
  if [[ -n "$base" ]] && git cat-file -e "$base^{commit}" 2>/dev/null && unchanged_since "$base"; then
    skip=true
  elif [[ -z "$current" ]] && unchanged_since "$tag"; then
    skip=true
  fi
fi
{
  echo "tag=$tag"
  echo "revision=$(( ${current:-1} + 1 ))"
  echo "skip=$skip"
} >> "$GITHUB_OUTPUT"
echo "Release $tag: current helper revision ${current:-1}, skip=$skip"
