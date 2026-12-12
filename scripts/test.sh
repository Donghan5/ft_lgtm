#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

main() {
  if has_go_packages "go test -race"; then
    step "go test -race" bash -c "cd backend && \"$GO\" test -race ./..."
  fi
  if has_frontend_project "Vitest"; then
    step "npm ci" install_frontend_dependencies && step "Vitest" in_frontend vitest run
  fi
  not_configured "J1 outcome fixture diff: needs the Go fixture generator and the TS outcome union"
  finish
}

main
