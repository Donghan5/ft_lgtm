#!/bin/sh
# TS16: runs inside the smoke Job (curlimages/curl). Queries Mimir, Tempo and Loki through the Grafana HTTP API and
# prints one JSON object per line for the host to check with jq. The password comes from the Secret through the
# environment and is never printed.
set -u
grafana=http://grafana:3000
# A data source named by UNAVAILABLE_SOURCE is not asked: the retries of every query would outlast the Job.
# The network policy admitting a new pod can take a moment to apply, so a refused connection is retried. Errors go to
# stderr, which the host keeps apart from the JSON lines. An HTTP error fails the query: its body need not be JSON, e.g.
# Tempo's 404 for an exemplar whose trace was dropped while the Collector was down (observability.md §8).
query() {
  case "$*" in *"/uid/$UNAVAILABLE_SOURCE/"*) return 1 ;; esac
  curl -sSf --max-time 10 --retry 5 --retry-connrefused --retry-delay 2 -u "admin:$GRAFANA_PASSWORD" "$@"
}
for uid in mimir loki tempo; do
  printf '{"kind":"health","uid":"%s","body":%s}\n' "$uid" \
    "$(query "$grafana/api/datasources/uid/$uid/health" || echo null)"
done
for uid in ft-lgtm-executions ft-lgtm-traces ft-lgtm-infrastructure ft-lgtm-profiling; do
  printf '{"kind":"dashboard","uid":"%s","body":%s}\n' "$uid" "$(query "$grafana/api/dashboards/uid/$uid" || echo null)"
done
# Only samples since BACKEND_START, which excludes the previous backend pod: a restarted backend continues the same
# series from 0, and the last sample of that pod would otherwise stand in for the count before the smoke runs.
window=$(($(date +%s) - BACKEND_START))
print_metric() {
  printf '{"kind":"%s","body":%s}\n' "$1" "$(query -G "$grafana/api/datasources/proxy/uid/mimir/api/v1/query" \
    --data-urlencode "query=$2" || echo null)"
}
# When the oldest counter sample of this backend pod was taken: the counters read after this include every run that ended
# before it. A previous pod's series stays in the lookback window after its last sample and is left out, as above.
# timestamp() returns the time of a sample only for a plain selector, and the evaluation time for any other expression.
# It drops the metric name, so each counter gets a label of its own: or would drop an upload series whose result label
# equals that of a short URL series.
sampled() {
  printf 'label_replace(timestamp(%s) > %s, "counter", "%s", "", "")' "$1" "$BACKEND_START" "$1"
}
print_metric sampled_at "min($(sampled code_executions_total) or $(sampled ipfs_uploads_total) or $(sampled short_url_generations_total))"
print_metric executions "sum by (status) (last_over_time(code_executions_total[${window}s]))"
print_metric languages "sum by (language) (last_over_time(code_executions_total[${window}s]))"
print_metric uploads "sum by (result) (last_over_time(ipfs_uploads_total[${window}s]))"
print_metric short_urls "sum by (result) (last_over_time(short_url_generations_total[${window}s]))"
print_metric resolutions "sum by (result) (last_over_time(short_url_resolutions_total[${window}s]))"
# Infrastructure metrics (bonus, docs/milestones.md §5.3 DEC-10): each source's up, the age and time of its newest sample, the
# stored metric names, and every query of the infrastructure dashboard, in panel order, by index.
print_metric infrastructure_up 'max by (job) (up{source="infrastructure"})'
print_metric infrastructure_age 'time() - max by (job) (timestamp(up{source="infrastructure"}))'
print_metric infrastructure_sampled_at 'max by (job) (timestamp(up{source="infrastructure"}))'
print_metric infrastructure_names 'count by (__name__) ({source="infrastructure"})'
index=0
while IFS= read -r expr; do
  printf '{"kind":"panel_query","index":%s,"body":%s}\n' "$index" "$(query -G \
    "$grafana/api/datasources/proxy/uid/mimir/api/v1/query" --data-urlencode "query=$expr" || echo null)"
  index=$((index + 1))
done </scripts/panel-queries.txt

if [ "$UNAVAILABLE_SOURCE" != tempo ]; then
  printf '{"kind":"profiling_query","body":%s}\n' "$(query -H 'Content-Type: application/json' \
    --data @/scripts/profiling-query.json "$grafana/api/ds/query" || echo null)"
fi

print_trace() {
  printf '{"kind":"%s","hash":"%s","body":%s}\n' "$1" "$2" \
    "$(query "$grafana/api/datasources/proxy/uid/tempo/api/traces/$3" || echo null)"
}
# The trace found by a TraceQL query and its logs, printed under a key.
print_signals() {
  if [ "$UNAVAILABLE_SOURCE" = tempo ]; then
    printf '{"kind":"source_logs","hash":"%s","body":%s}\n' "$1" \
      "$(query -G "$grafana/api/datasources/proxy/uid/loki/loki/api/v1/query_range" --data-urlencode "limit=100" \
        --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
        --data-urlencode "query={service_name=\"backend\"} | source_hash=\"$1\"" || echo null)"
    return
  fi
  ids=$(query -G "$grafana/api/datasources/proxy/uid/tempo/api/search" --data-urlencode "limit=5" \
    --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
    --data-urlencode "q=$2" | grep -o '"traceID":"[0-9a-f]*"' | head -n 1 | cut -d '"' -f 4)
  if [ -z "$ids" ]; then
    printf '{"kind":"trace","hash":"%s","body":null}\n' "$1"
    return
  fi
  # Tempo's search drops leading zeros from a trace ID; Loki holds all 32 digits.
  ids=$(printf '%32s' "$ids" | tr ' ' 0)
  print_trace trace "$1" "$ids"
  # The label filters of the Tempo data source's log link (k8s/observability/config/datasources.yaml).
  printf '{"kind":"logs","hash":"%s","body":%s}\n' "$1" \
    "$(query -G "$grafana/api/datasources/proxy/uid/loki/loki/api/v1/query_range" --data-urlencode "limit=100" \
      --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
      --data-urlencode "query={service_name=\"backend\"} | trace_id=\"$ids\"" || echo null)"
}
for hash in $SOURCE_HASHES; do
  print_signals "$hash" "{ span.source.hash = \"$hash\" }"
done
# The availability verification of the success run's CID, its counts and one discovery exemplar (Deep IPFS bonus).
if [ -n "$VERIFIED_CID" ]; then
  verification=$(query -G "$grafana/api/datasources/proxy/uid/tempo/api/search" --data-urlencode "limit=5" \
    --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
    --data-urlencode "q={ name = \"ipfs.verification\" && span.ipfs.cid = \"$VERIFIED_CID\" }" |
    grep -o '"traceID":"[0-9a-f]*"' | head -n 1 | cut -d '"' -f 4)
  if [ -n "$verification" ]; then
    print_trace verification "$VERIFIED_CID" "$(printf '%32s' "$verification" | tr ' ' 0)"
  fi
  print_metric discoveries "sum by (result) (last_over_time(ipfs_provider_discovery_duration_seconds_count[${window}s]))"
  discovery=$(query -G "$grafana/api/datasources/proxy/uid/mimir/api/v1/query_exemplars" \
    --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
    --data-urlencode 'query=ipfs_provider_discovery_duration_seconds_bucket{result="success"}' |
    grep -o '"trace_id":"[0-9a-f]*"' | tail -n 1 | cut -d '"' -f 4)
  [ -z "$discovery" ] || print_trace discovery_exemplar "$discovery" "$discovery"
fi
[ -z "$SHORT_ID" ] || print_signals "$SHORT_ID" "{ name = \"GET /s/{short_id}\" && span.short_url.id = \"$SHORT_ID\" }"
# The trace of one exemplar recorded since SEARCH_START on the histogram of the duration graph.
exemplars=$(query -G "$grafana/api/datasources/proxy/uid/mimir/api/v1/query_exemplars" \
  --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
  --data-urlencode 'query=code_execution_request_duration_seconds_bucket{status!="rejected"}' || echo null)
printf '{"kind":"exemplars","body":%s}\n' "$exemplars"
exemplar=$(echo "$exemplars" | grep -o '"trace_id":"[0-9a-f]*"' | tail -n 1 | cut -d '"' -f 4)
[ -z "$exemplar" ] || print_trace exemplar "$exemplar" "$exemplar"
