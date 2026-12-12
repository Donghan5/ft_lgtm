#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

main() {
  not_configured "go test -tags=integration in the backend Dockerfile build stage: base image not approved yet"
  finish
}

main
