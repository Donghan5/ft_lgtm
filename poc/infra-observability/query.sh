#!/bin/sh
# Runs in the query Job (curlimages/curl) and prints one JSON object per line: what the PoC Mimir stored.
set -u
mimir=http://mimir:8080/prometheus/api/v1
q() {
  printf '{"kind":"%s","body":%s}\n' "$1" "$(curl -sSf --max-time 20 --retry 5 --retry-connrefused --retry-delay 2 -G \
    "$mimir/query" --data-urlencode "query=$2" || echo null)"
}
q up 'up'
q series_total 'count({__name__=~".+"})'
q series_by_job 'count by (job) ({__name__=~".+"})'
q series_by_name 'topk(40, count by (__name__) ({__name__=~".+"}))'
q names 'count by (__name__) ({__name__=~".+"})'
printf '{"kind":"labels","body":%s}\n' "$(curl -sSf --max-time 20 "$mimir/labels" || echo null)"
for name in node_cpu_seconds_total node_memory_MemAvailable_bytes container_cpu_usage_seconds_total \
  container_memory_working_set_bytes container_start_time_seconds kube_pod_container_status_restarts_total \
  kube_pod_status_phase kube_pod_status_ready kube_deployment_spec_replicas kube_deployment_status_replicas_available \
  kube_deployment_status_condition; do
  printf '{"kind":"series","name":"%s","body":%s}\n' "$name" \
    "$(curl -sSf --max-time 20 -G "$mimir/series" --data-urlencode "match[]=$name" || echo null)"
done
q node_cpu_usage '1 - avg by (node) (rate(node_cpu_seconds_total{mode="idle"}[1m]))'
q node_memory_usage '1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes'
q container_cpu 'sum by (namespace, pod, container) (rate(container_cpu_usage_seconds_total{container!=""}[1m]))'
q container_memory 'sum by (namespace, pod, container) (container_memory_working_set_bytes{container!=""})'
q restarts 'sum by (namespace, pod, container) (kube_pod_container_status_restarts_total)'
q replicas 'kube_deployment_spec_replicas - on (namespace, deployment) kube_deployment_status_replicas_available'
q pod_phase 'sum by (phase) (kube_pod_status_phase)'
q freshness 'time() - max by (job) (timestamp(up))'
