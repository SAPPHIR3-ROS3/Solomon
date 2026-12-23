#!/usr/bin/env bash
# Fails while a full Solomon release is running: both change the manifest.
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"

for status in queued in_progress; do
  active=$(gh run list --repo "$GITHUB_REPOSITORY" --workflow release.yml --event workflow_dispatch --status "$status" --json databaseId --jq length)
  if [[ "$active" != 0 ]]; then
    echo "::error::A Solomon release is running. Re-run the helper release after it finishes."
    exit 1
  fi
done
