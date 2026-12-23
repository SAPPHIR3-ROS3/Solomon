#!/usr/bin/env bash
set -euo pipefail

if VERSION=$(git describe --tags --exact-match --match 'v*' 2>/dev/null); then
  :
else
  BASE_VERSION=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || echo dev)
  VERSION="${BASE_VERSION}-dev"
fi
COMMIT=$(git rev-parse HEAD)
COMMIT_TIME=$(git show -s --format=%cI HEAD)
SOURCE_TREE=$(go run ./scripts/source_identity)
COMMIT_TREE=$(git rev-parse 'HEAD^{tree}')
go build -ldflags="-X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.version=${VERSION} -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commit=${COMMIT} -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commitTime=${COMMIT_TIME} -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.sourceTree=${SOURCE_TREE} -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commitTree=${COMMIT_TREE}" ./cmd/solomon
