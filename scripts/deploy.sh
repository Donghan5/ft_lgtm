#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

main() {
  sudo k3s kubectl apply -k k8s/
  sudo k3s kubectl -n kube-system wait --for=create deployment/traefik --timeout=240s
  sudo k3s kubectl -n kube-system rollout status deployment/traefik --timeout=240s
}

main
