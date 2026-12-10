#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

sudo k3s kubectl apply -f ipfs.yaml
sudo k3s kubectl wait --for=create --timeout=60s -n ipfs-poc serviceaccount/default
sudo k3s kubectl apply -f clients.yaml
sudo k3s kubectl wait --for=create --timeout=240s -n kube-system deployment/traefik
sudo k3s kubectl -n kube-system rollout status deployment/traefik --timeout=240s
sudo k3s kubectl -n ipfs-poc rollout status deployment/ipfs --timeout=240s
sudo k3s kubectl -n ipfs-poc wait --for=condition=Ready pod --all --timeout=120s
./wait_relay.sh
