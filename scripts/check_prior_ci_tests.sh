#!/usr/bin/env bash
set -euo pipefail

if [[ "${FORCE_TESTS:-false}" == "true" ]]; then
  echo "force_tests enabled; will run test suite"
  echo "skip_tests=false" >> "${GITHUB_OUTPUT}"
  exit 0
fi

sha="${GITHUB_SHA:?}"
repo="${GITHUB_REPOSITORY:?}"
matrix_os=(ubuntu-latest windows-latest macos-latest)

mapfile -t successful_checks < <(
  gh api "/repos/${repo}/commits/${sha}/check-runs?per_page=100" --paginate \
    --jq '.check_runs[] | select(.app.slug == "github-actions") | select(.conclusion == "success") | .name'
)

# The jobs are called "test (<os>, checks)" and "test (<os>, <part>/<parts>)".
missing() {
  echo "No successful prior CI run for $1 on ${sha}"
  echo "skip_tests=false" >> "${GITHUB_OUTPUT}"
  exit 0
}
for os in "${matrix_os[@]}"; do
  parts=$(printf '%s\n' "${successful_checks[@]}" | sed -nE "s|^test \(${os}, 1/([0-9]+)\)\$|\1|p" | sort -n | tail -1)
  [[ -n "$parts" ]] || missing "test (${os}, 1)"
  required=(checks)
  for ((part = 1; part <= parts; part++)); do required+=("$part/$parts"); done
  for part in "${required[@]}"; do
    printf '%s\n' "${successful_checks[@]}" | grep -Fx "test (${os}, ${part})" >/dev/null || missing "test (${os}, ${part})"
  done
done

echo "Test suite already passed on ${sha}; skipping duplicate test run"
echo "skip_tests=true" >> "${GITHUB_OUTPUT}"
