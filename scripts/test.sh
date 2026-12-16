#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

# J1 (rules/testing.md TS14): go test fails when backend/internal/run/testdata/wire-names.json is stale, and Vitest
# checks the TypeScript response union against the same file.
main() {
  if has_go_packages "go test -race"; then
    step "go test -race" bash -c "cd backend && \"$GO\" test -race ./..."
  fi
  if has_frontend_project "Vitest"; then
    step "npm ci" install_frontend_dependencies && step "Vitest" in_frontend vitest run
  fi
  step "free Go build cache" free_go_build_cache
  finish
}

main
