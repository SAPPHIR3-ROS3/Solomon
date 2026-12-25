#!/usr/bin/env bash
# Installers start the service only when they find its command in the binary.
set -euo pipefail

command=vault-service-install
[[ "$1" != windows ]] || command=wfp-install
LC_ALL=C grep -aqF "$command" "$2" || { echo "::error::Installers do not find $command in $2"; exit 1; }
