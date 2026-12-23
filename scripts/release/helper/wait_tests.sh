#!/usr/bin/env bash
# Waits until the test suite of this commit has passed. Fails when it fails.
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository required}"
: "${GITHUB_SHA:?Commit required}"

attempts=${WAIT_ATTEMPTS:-160}
for ((attempt = 1; attempt <= attempts; attempt++)); do
  state=$(gh run list --repo "$GITHUB_REPOSITORY" --workflow release.yml --event push --commit "$GITHUB_SHA" --limit 1 \
    --json status,conclusion --jq '.[0] // {} | "\(.status) \(.conclusion)"') || state=unknown
  case "$state" in
    "completed success")
      echo "Every test passed on $GITHUB_SHA"
      exit 0
      ;;
    completed*)
      echo "::error::The test suite of $GITHUB_SHA ended with: ${state#completed }. Nothing was published."
      exit 1
      ;;
  esac
  sleep "${WAIT_SECONDS:-20}"
done
echo "::error::The test suite of $GITHUB_SHA did not finish in time. Nothing was published."
exit 1
