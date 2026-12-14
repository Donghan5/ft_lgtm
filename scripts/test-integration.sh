#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

main() {
  step "go test -race and -tags=integration in the test stage of backend/Dockerfile (UID 10050)" \
    sudo docker build --target test --no-cache-filter test --progress plain backend
  step "free Docker build storage" free_docker_storage
  finish
}

main
