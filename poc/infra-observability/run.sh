#!/bin/bash
# Runs inside the VM from /vagrant: ./poc/infra-observability/run.sh raw|filtered [interval]. Applies the PoC, waits,
# collects for COLLECT seconds and writes what Mimir stored and what the pods used to results/<phase>-<interval>/.
set -euo pipefail
cd "$(dirname "$0")"
phase=$1
interval=${2:-15s}
readonly COLLECT=${COLLECT:-180}
kube() { sudo k3s kubectl "$@"; }
out=results/$phase-$interval
mkdir -p "$out"
kube apply -f base.yaml >/dev/null
./collector.sh "$phase" "$interval" | kube apply -f - >/dev/null
kube -n poc-infra rollout restart deployment/collector >/dev/null
kube -n poc-infra rollout status daemonset/node-exporter --timeout=180s
for name in kube-state-metrics mimir collector; do
  kube -n poc-infra rollout status "deployment/$name" --timeout=180s
done
# A new phase starts from an empty Mimir, so its series count is its own.
kube -n poc-infra rollout restart deployment/mimir >/dev/null
kube -n poc-infra rollout status deployment/mimir --timeout=180s
started=$(date +%s)
sleep "$COLLECT"
kube -n poc-infra delete job query --ignore-not-found >/dev/null
kube -n poc-infra create configmap query --from-file=query.sh --dry-run=client -o yaml | kube apply -f - >/dev/null
kube apply -f query-job.yaml >/dev/null
kube -n poc-infra wait --for=condition=Complete --timeout=180s job/query >/dev/null
kube -n poc-infra logs job/query | grep "^{" >"$out/query.jsonl"
kube -n poc-infra top pod --no-headers >"$out/top.txt" || true
# The Collector was restarted at the start of this run, so its whole log belongs to it.
kube -n poc-infra logs deployment/collector >"$out/collector.log" 2>&1
./probe.sh >"$out/probe.txt"
kube -n poc-infra get pods -o wide >"$out/pods.txt"
kube -n poc-infra exec deployment/mimir -- du -s /data 2>/dev/null >"$out/mimir-du.txt" || true
echo "results in $out"
