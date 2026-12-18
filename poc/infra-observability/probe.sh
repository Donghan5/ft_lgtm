#!/bin/bash
# Access limits of the PoC (docs/milestones.md §5.3 DEC-06, DEC-07): what the two ServiceAccounts may read, and which
# pods reach the exporters. Probes run the make check way (scripts/check.sh start_probe): the pod sleeps, is Ready,
# then curl runs through kubectl exec. The control (app=collector, admitted) runs first, then app=query (denied).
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
# Each target is tried every 2 s for 30 s; every exit code is kept, so a late change of state is visible.
attempts() {
  local label=$1 url=$2 start codes="" status
  start=$(date +%s)
  while (( $(date +%s) - start < 30 )); do
    status=0
    kube -n poc-infra exec "probe-$label" -- curl -s -o /dev/null --connect-timeout 3 --max-time 5 "$url" || status=$?
    codes+="$(( $(date +%s) - start ))s:$status "
    sleep 2
  done
  echo "as app=$label: $url -> curl exit codes $codes"
}
for label in collector query; do
  kube -n poc-infra delete pod "probe-$label" --ignore-not-found --wait=true >/dev/null
  sed -e "s/LABEL/$label/g" probe-pod.yaml | kube apply -f - >/dev/null
  if ! kube -n poc-infra wait --for=condition=Ready --timeout=60s "pod/probe-$label" >/dev/null; then
    echo "probe-$label not Ready"
    continue
  fi
  for url in "http://$node_exporter:9100/metrics" "http://$kube_state_metrics:8080/metrics" \
    http://mimir.poc-infra.svc.cluster.local:8080/ready; do
    attempts "$label" "$url"
  done
  kube -n poc-infra delete pod "probe-$label" --wait=false >/dev/null
done
