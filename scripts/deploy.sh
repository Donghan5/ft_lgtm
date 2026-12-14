#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

main() {
  # k3s installs Traefik and its CRDs after the node is ready; k8s/ holds a Traefik ServersTransport.
  sudo k3s kubectl wait --for=create --timeout=240s crd/serverstransports.traefik.io
  sudo k3s kubectl wait --for=condition=Established --timeout=60s crd/serverstransports.traefik.io
  sudo k3s kubectl apply -k k8s/
  sudo k3s kubectl -n kube-system wait --for=create deployment/traefik --timeout=240s
  sudo k3s kubectl -n kube-system rollout status deployment/traefik --timeout=240s
}

main
