#!/bin/bash
# Access limits of the PoC (docs/milestones.md §5.3 DEC-06, DEC-07): what the two ServiceAccounts may read, and which
# pods reach the exporters. The same probe runs as app=query, which the NetworkPolicy denies, and as app=collector, the
# control that it admits.
set -uo pipefail
cd "$(dirname "$0")"
kube() { sudo k3s kubectl "$@"; }
for account in collector kube-state-metrics; do
  for request in "get secrets" "list secrets" "get configmaps" "get nodes/metrics" "list pods" "create pods"; do
    printf 'can-i %s %s: %s\n' "$account" "$request" \
      "$(kube auth can-i $request --all-namespaces --as="system:serviceaccount:poc-infra:$account" 2>&1)"
  done
done
node_exporter=$(kube -n poc-infra get pod -l app=node-exporter -o jsonpath='{.items[0].status.podIP}')
kube_state_metrics=$(kube -n poc-infra get pod -l app=kube-state-metrics -o jsonpath='{.items[0].status.podIP}')
for label in collector query; do
  kube -n poc-infra delete pod "probe-$label" --ignore-not-found --wait=true >/dev/null
  sed -e "s/LABEL/$label/" -e "s/NODE_EXPORTER/$node_exporter/" -e "s/KUBE_STATE_METRICS/$kube_state_metrics/" \
    probe-pod.yaml | kube apply -f - >/dev/null
  kube -n poc-infra wait --for=jsonpath='{.status.phase}'=Succeeded --timeout=180s "pod/probe-$label" >/dev/null ||
    echo "probe-$label did not finish"
  kube -n poc-infra logs "probe-$label" | sed "s/^/as app=$label: /"
  kube -n poc-infra delete pod "probe-$label" --wait=false >/dev/null
done
