#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

main() {
  if has_go_packages "go test -race"; then
    step "go test -race" bash -c "cd backend && \"$GO\" test -race ./..."
  fi
  not_configured "Vitest and J1 outcome fixture diff: Node.js toolchain not approved yet"
  finish
}

main
