#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

readonly NAMESPACE=o4-poc
readonly BUILD_DIR=$HOME/o4
readonly PASSWORD_FILE=$BUILD_DIR/grafana-password
readonly GO=${GO:-$HOME/wgo/go/bin/go}

kube() {
  sudo k3s kubectl -n "$NAMESPACE" "$@"
}

build() {
  mkdir -p "$BUILD_DIR/src" "$BUILD_DIR/bin"
  cp app/* "$BUILD_DIR/src/"
  (cd "$BUILD_DIR/src" && "$GO" mod tidy && "$GO" vet ./... && CGO_ENABLED=0 "$GO" build -o "$BUILD_DIR/bin/exemplars" .)
  chmod 755 "$HOME/o4" "$BUILD_DIR/bin"
  cp "$BUILD_DIR/src/go.mod" "$BUILD_DIR/src/go.sum" app/
}

create_password() {
  if [[ ! -e $PASSWORD_FILE ]]; then
    (umask 077 && od -An -N16 -tx8 /dev/urandom | tr -d ' \n' >"$PASSWORD_FILE")
  fi
  kube create secret generic grafana-admin --from-file=password="$PASSWORD_FILE" --dry-run=client -o yaml |
    sudo k3s kubectl apply -f - >/dev/null
}

main() {
  build
  sudo k3s kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | sudo k3s kubectl apply -f -
  create_password
  kube create configmap config --from-file=config/ --dry-run=client -o yaml | sudo k3s kubectl apply -f -
  sudo k3s kubectl apply -f stack.yaml
  kube rollout restart deployment >/dev/null
  for name in mimir tempo loki collector grafana app; do
    kube rollout status "deployment/$name" --timeout=300s
  done
  kube wait --for=condition=Ready pod/probe --timeout=120s
}

main
