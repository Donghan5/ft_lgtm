#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

readonly INGRESS_ADDRESS=192.168.56.10
readonly HOSTNAMES=(lgtm.local grafana.lgtm.local ipfs.lgtm.local)
readonly NAMESPACES=(app observability)

kube() {
  sudo k3s kubectl "$@"
}

node_is_ready() {
  kube wait --for=condition=Ready --timeout=30s nodes --all >/dev/null
}

traefik_is_ready() {
  kube -n kube-system rollout status deployment/traefik --timeout=30s >/dev/null
}

namespace_denies_ingress() {
  kube -n "$1" get networkpolicy default-deny-ingress -o json |
    jq -e '.spec.podSelector == {} and .spec.policyTypes == ["Ingress"] and ((.spec.ingress // []) | length == 0)' >/dev/null
}

resolves_to_ingress() {
  [[ $(getent ahostsv4 "$1" | awk 'NR == 1 {print $1}') == "$INGRESS_ADDRESS" ]]
}

ingress_answers() {
  local status
  status=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "http://$1/") || return 1
  echo "      $1 -> HTTP $status"
  [[ $status =~ ^[1-5][0-9][0-9]$ ]]
}

main() {
  local name
  step "node Ready" node_is_ready
  step "Traefik rolled out" traefik_is_ready
  for name in "${NAMESPACES[@]}"; do
    step "namespace $name has default-deny ingress (N1/N3)" namespace_denies_ingress "$name"
  done
  for name in "${HOSTNAMES[@]}"; do
    step "$name resolves to $INGRESS_ADDRESS" resolves_to_ingress "$name"
    step "$name answers over HTTP through the ingress" ingress_answers "$name"
  done
  not_configured "routes and workloads (frontend, backend, IPFS gateway, Grafana): no workload manifests yet"
  not_configured "TS16 smoke Job, TS17-TS19 deny tests with positive controls: need workloads"
  finish
}

main
