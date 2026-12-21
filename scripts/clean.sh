#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

# Docker comes with make install and Go with make tools; without them there is nothing of theirs to clean.
main() {
  step "remove frontend/node_modules, frontend/dist and backend/bin" \
    rm -rf frontend/node_modules frontend/dist backend/bin
  if command -v docker >/dev/null; then
    step "free Docker build storage" free_docker_storage
  fi
  if [[ -x $GO ]]; then
    step "free Go build cache" free_go_build_cache
  fi
  finish
}

main
