#!/usr/bin/env bash
set -euo pipefail

: "${VER:?Nightly tag required}"
: "${GITHUB_SHA:?Source commit required}"

previous=$(git for-each-ref --sort=-creatordate --format='%(refname:short)' 'refs/tags/nightly-*' 'refs/tags/v*' | grep -Fxv "$VER" | head -1 || true)
range="$GITHUB_SHA~1..$GITHUB_SHA"
if [[ -n "$previous" ]] && base=$(git merge-base "$previous" "$GITHUB_SHA"); then
  range="$base..$GITHUB_SHA"
fi
mkdir -p changelog/nightly
{
  echo "# $VER"
  echo
  echo "Automatic build of $GITHUB_SHA."
  echo
  git log --max-count=200 --format='- %s' "$range"
} > "changelog/nightly/$VER.md"
