#!/usr/bin/env bash
set -euo pipefail

: "${VER:?Release tag required}"

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
# go install builds the tagged source without running our bundlers.
# Keep generated assets in the release commit, off the development branch.
git add -f internal/integrations/cursor/bundle gui/assets/frontend
git commit -m "build: include embedded assets for $VER"
