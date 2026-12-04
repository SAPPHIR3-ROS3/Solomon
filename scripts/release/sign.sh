#!/usr/bin/env bash
set -euo pipefail

: "${SOLOMON_RELEASE_SIGNING_KEY:?Set the Solomon release signing key in Actions secrets}"
umask 077
key_file=$(mktemp)
trap 'rm -f -- "$key_file"' EXIT
printf '%s\n' "$SOLOMON_RELEASE_SIGNING_KEY" > "$key_file"
unset SOLOMON_RELEASE_SIGNING_KEY
openssl pkeyutl -sign -rawin -inkey "$key_file" -in dist/checksums.txt -out dist/checksums.txt.sig
openssl pkeyutl -verify -rawin -pubin -inkey internal/updater/release_key.pem \
  -in dist/checksums.txt -sigfile dist/checksums.txt.sig
