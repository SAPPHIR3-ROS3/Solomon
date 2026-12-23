#!/usr/bin/env bash
# Fails while a full release is running: both change the manifest. The title is
# the run-name in release.yml.
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"

for status in queued in_progress; do
  active=$(gh run list --repo "$GITHUB_REPOSITORY" --workflow release.yml --event workflow_dispatch --status "$status" --json displayTitle \
    --jq 'map(select(.displayTitle == "Full release")) | length')
  if [[ "$active" != 0 ]]; then
    echo "::error::A Solomon release is running. Re-run this job after it finishes."
    exit 1
  fi
done
