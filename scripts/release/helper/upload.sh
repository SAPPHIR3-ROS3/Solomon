#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${TAG:?Release tag required}"

gh release upload "$TAG" dist/solomonh-* --repo "$GITHUB_REPOSITORY"
gh release upload "$TAG" dist/checksums.txt dist/checksums.txt.sig --repo "$GITHUB_REPOSITORY" --clobber
echo "Published helper revision ${REVISION:-?} of $TAG"
