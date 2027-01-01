#!/usr/bin/env bash
set -euo pipefail

if [[ -n "${NIGHTLY_TAG:-}" ]]; then
  echo "ver=$NIGHTLY_TAG" >> "$GITHUB_OUTPUT"
  echo "VER=$NIGHTLY_TAG" >> "$GITHUB_ENV"
  exit 0
fi
git fetch --tags origin
Y=$(date -u +%Y)
M=$((10#$(date -u +%m)))
D=$((10#$(date -u +%d)))
MD=$((M * 100 + D))
PREFIX="v${Y}.${MD}"

# A withdrawn release has no tag anymore, but it may already be installed: the
# same number would not reach those clients as an update.
withdrawn=$(git ls-remote origin "refs/withdrawn/${PREFIX}.*" | sed 's|.*refs/withdrawn/||')

MAX_REV=-1
for t in $(git tag -l "${PREFIX}.*") $withdrawn; do
  SUF=${t#"$PREFIX."}
  if [[ "$SUF" =~ ^[0-9]+$ ]] && ((10#$SUF > MAX_REV)); then
    MAX_REV=$((10#$SUF))
  fi
done
REV=$((MAX_REV + 1))
VER="${PREFIX}.${REV}"

if [[ -n "$REQUESTED_RELEASE_TAG" ]]; then
  REQUESTED_REV=${REQUESTED_RELEASE_TAG#"$PREFIX."}
  if [[ "$REQUESTED_RELEASE_TAG" != "$PREFIX."* || ! "$REQUESTED_REV" =~ ^(0|[1-9][0-9]*)$ ]]; then
    echo "release_tag must use today's calendar prefix: ${PREFIX}.<revision>" >&2
    exit 1
  fi
  if ((10#$REQUESTED_REV <= MAX_REV)); then
    echo "release_tag must be newer than every published or withdrawn tag for today" >&2
    exit 1
  fi
  VER="$REQUESTED_RELEASE_TAG"
fi

echo "ver=$VER" >> "$GITHUB_OUTPUT"
echo "VER=$VER" >> "$GITHUB_ENV"
