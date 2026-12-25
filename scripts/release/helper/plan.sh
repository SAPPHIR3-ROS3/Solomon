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

# The updater files decide which Solomon binaries the vault trusts.
sources=(cmd/solomonh internal/vault)
for file in build_version.go release_assets.go signed_release.go release_key.pem; do
  sources+=("internal/updater/$file")
done
unchanged_since() { git diff --quiet "$1" HEAD -- "${sources[@]}"; }

skip=false
if [[ "$EVENT_NAME" == push ]]; then
  # The last push whose tests and helper jobs passed: what changed since then
  # was never published, also when the push that changed it failed. A nightly
  # that is still building, or that failed, does not count.
  base=""
  runs=$(gh run list --repo "$GITHUB_REPOSITORY" --workflow release.yml --branch main --event push --limit 20 --json databaseId,headSha --jq '.[] | "\(.databaseId) \(.headSha)"')
  while read -r run sha; do
    [[ -n "$run" && "$run" != "${GITHUB_RUN_ID:-}" ]] || continue
    jobs=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run/jobs?per_page=100")
    if jq -e '[.jobs[] | {name, conclusion}]
      | (map(select(.name | startswith("test ("))) | length > 0 and all(.conclusion == "success"))
      and (map(select(.name | startswith("helper_"))) | all(.conclusion == "success" or .conclusion == "skipped"))
      and any(.name == "helper_rollback")' <<< "$jobs" >/dev/null; then
      base=$sha
      break
    fi
  done <<< "$runs"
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
