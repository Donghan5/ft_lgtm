#!/bin/bash
# Why a new pod labelled app=collector is refused by the exporters while the Collector scrapes them: the same requests
# from inside the Collector pod (an ephemeral container shares its network namespace) and from a new pod with its label.
# Nothing is relaxed (rules/testing.md TS22). cleanup.sh removes everything afterwards.
set -uo pipefail
cd "$(dirname "$0")"
kube() { sudo k3s kubectl "$@"; }
kube apply -f base.yaml >/dev/null
./collector.sh filtered 15s | kube apply -f - >/dev/null
for name in daemonset/node-exporter deployment/kube-state-metrics deployment/mimir deployment/collector; do
  kube -n poc-infra rollout status "$name" --timeout=180s >/dev/null || echo "$name not ready"
done
sleep 45
node_exporter=$(kube -n poc-infra get pod -l app=node-exporter -o jsonpath='{.items[0].status.podIP}')
kube_state_metrics=$(kube -n poc-infra get pod -l app=kube-state-metrics -o jsonpath='{.items[0].status.podIP}')
collector=$(kube -n poc-infra get pod -l app=collector -o jsonpath='{.items[0].metadata.name}')
echo "== pods and labels"
kube -n poc-infra get pod -o wide --show-labels
echo "== network policies"
kube -n poc-infra get networkpolicy -o yaml | grep -vE 'creationTimestamp|resourceVersion|uid:|generation:|last-applied|^      \{'
echo "== from inside the Collector pod ($collector)"
kube -n poc-infra debug "pod/$collector" --profile=restricted --image=docker.io/curlimages/curl:8.24.0@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c \
  --attach --quiet -c diag -- sh -c "for t in $node_exporter:9100 $kube_state_metrics:8080 mimir:8080; do
    printf '%s -> ' \$t; curl -s -o /dev/null -w 'http %{http_code}\n' --max-time 5 http://\$t/metrics || echo \"curl exit \$?\"; done" 2>&1
echo "== from a new pod labelled app=collector"
sed -e "s/LABEL/collector/" -e "s/NODE_EXPORTER/$node_exporter/" -e "s/KUBE_STATE_METRICS/$kube_state_metrics/" \
  probe-pod.yaml | kube apply -f - >/dev/null
kube -n poc-infra wait --for=jsonpath='{.status.phase}'=Succeeded --timeout=180s pod/probe-collector >/dev/null
kube -n poc-infra logs probe-collector
echo "== Collector up series at the same time"
kube -n poc-infra logs "$collector" --tail=5 2>&1 | cut -c1-200
echo "== k3s network policy controller"
sudo journalctl -u k3s --since "-15 min" --no-pager | grep -iE 'netpol|network ?polic|kube-router' | tail -20 | cut -c1-250
