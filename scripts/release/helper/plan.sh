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

skip=false
if [[ "$EVENT_NAME" == push && -z "$current" ]] && git diff --quiet "$tag" HEAD -- cmd/solomonh internal/vault; then
  skip=true
fi
{
  echo "tag=$tag"
  echo "revision=$(( ${current:-1} + 1 ))"
  echo "skip=$skip"
} >> "$GITHUB_OUTPUT"
echo "Release $tag: current helper revision ${current:-1}, skip=$skip"
