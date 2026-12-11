#!/bin/bash
set -euo pipefail

POC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly POC_DIR
readonly STAGE_DIR=$HOME/b5
readonly NAMESPACE=b5-poc
export PATH=$HOME/wgo/go/bin:$PATH

kube() {
  sudo k3s kubectl -n "$NAMESPACE" "$@"
}

stage() {
  mkdir -p "$STAGE_DIR/fixtures"
  cp -r "$POC_DIR"/../a2-toolchain/{ok,edge,denied} "$STAGE_DIR/fixtures/"
  cd "$POC_DIR"
  go mod tidy
  go vet ./...
  CGO_ENABLED=0 go test -c -o "$STAGE_DIR/landlock-poc" .
  chmod -R go+rX "$STAGE_DIR"
}

start_pod() {
  kube delete pod compiler --ignore-not-found --wait --grace-period=1 >/dev/null 2>&1
  sudo k3s kubectl apply -f "$POC_DIR/pod.yaml"
  kube wait --for=condition=Ready pod/compiler --timeout=120s
}

main() {
  stage
  start_pod
  kube exec compiler -- sh -c 'id; grep -E "^(NoNewPrivs|Seccomp|CapEff)" /proc/self/status'
  kube exec compiler -- /opt/b5/landlock-poc -test.v -test.count=1 -test.timeout=30m -test.skip KilledDriver
  "$POC_DIR/nproc.sh"
  kube exec compiler -- /opt/b5/landlock-poc -test.v -test.run KilledDriver
}

main
