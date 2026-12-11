#!/bin/bash
set -euo pipefail

POC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly POC_DIR
readonly NEIGHBOUR_PROCESSES=40

kube() {
  sudo k3s kubectl -n b5-poc "$@"
}

cleanup() {
  kube delete pod neighbour --ignore-not-found --grace-period=1 >/dev/null
}
trap cleanup EXIT

measure() {
  echo "--- $1"
  kube exec compiler -- /opt/b5/landlock-poc -test.v -test.run LimitLevels | grep NPROC
}

main() {
  measure "no neighbour"
  sed -n '/^---$/,$p' "$POC_DIR/pod.yaml" | sed 's/name: compiler, namespace/name: neighbour, namespace/' | kube apply -f -
  kube wait --for=condition=Ready pod/neighbour --timeout=60s
  kube exec neighbour -- sh -c "id; for i in \$(seq $NEIGHBOUR_PROCESSES | tr '\n' ' '); do sleep 600 </dev/null >/dev/null 2>&1 & done"
  kube exec compiler -- id
  measure "neighbour pod, same UID, $NEIGHBOUR_PROCESSES extra processes"
}

main
