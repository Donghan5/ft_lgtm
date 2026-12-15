#!/bin/sh
# TS16: runs inside the smoke Job (curlimages/curl). Queries Mimir, Tempo and Loki through the Grafana HTTP API and
# prints one JSON object per line for the host to check with jq. The password comes from the Secret through the
# environment and is never printed.
set -u
grafana=http://grafana:3000
# The network policy admitting a new pod can take a moment to apply, so a refused connection is retried. Errors go to
# stderr, which the host keeps apart from the JSON lines.
query() {
  curl -sS --max-time 10 --retry 5 --retry-connrefused --retry-delay 2 -u "admin:$GRAFANA_PASSWORD" "$@"
}
for uid in mimir loki tempo; do
  printf '{"kind":"health","uid":"%s","body":%s}\n' "$uid" \
    "$(query "$grafana/api/datasources/uid/$uid/health" || echo null)"
done
for uid in ft-lgtm-executions ft-lgtm-traces; do
  printf '{"kind":"dashboard","uid":"%s","body":%s}\n' "$uid" "$(query "$grafana/api/dashboards/uid/$uid" || echo null)"
done
# Only samples since BACKEND_START, which excludes the previous backend pod: a restarted backend continues the same
# series from 0, and the last sample of that pod would otherwise stand in for the count before the smoke runs.
window=$(($(date +%s) - BACKEND_START))
printf '{"kind":"executions","body":%s}\n' "$(query -G "$grafana/api/datasources/proxy/uid/mimir/api/v1/query" \
  --data-urlencode "query=sum by (status) (last_over_time(code_executions_total[${window}s]))" || echo null)"
print_trace() {
  printf '{"kind":"%s","hash":"%s","body":%s}\n' "$1" "$2" \
    "$(query "$grafana/api/datasources/proxy/uid/tempo/api/traces/$3" || echo null)"
}
for hash in $SOURCE_HASHES; do
  ids=$(query -G "$grafana/api/datasources/proxy/uid/tempo/api/search" --data-urlencode "limit=5" \
    --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
    --data-urlencode "q={ span.source.hash = \"$hash\" }" | grep -o '"traceID":"[0-9a-f]*"' | head -n 1 | cut -d '"' -f 4)
  if [ -z "$ids" ]; then
    printf '{"kind":"trace","hash":"%s","body":null}\n' "$hash"
    continue
  fi
  # Tempo's search drops leading zeros from a trace ID; Loki holds all 32 digits.
  ids=$(printf '%32s' "$ids" | tr ' ' 0)
  print_trace trace "$hash" "$ids"
  # The label filters of the Tempo data source's log link (k8s/observability/config/datasources.yaml).
  printf '{"kind":"logs","hash":"%s","body":%s}\n' "$hash" \
    "$(query -G "$grafana/api/datasources/proxy/uid/loki/loki/api/v1/query_range" --data-urlencode "limit=100" \
      --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
      --data-urlencode "query={service_name=\"backend\"} | trace_id=\"$ids\"" || echo null)"
done
# The trace of one exemplar recorded since SEARCH_START on the histogram of the duration graph.
exemplars=$(query -G "$grafana/api/datasources/proxy/uid/mimir/api/v1/query_exemplars" \
  --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
  --data-urlencode 'query=code_execution_request_duration_seconds_bucket{status!="rejected"}' || echo null)
printf '{"kind":"exemplars","body":%s}\n' "$exemplars"
exemplar=$(echo "$exemplars" | grep -o '"trace_id":"[0-9a-f]*"' | tail -n 1 | cut -d '"' -f 4)
[ -z "$exemplar" ] || print_trace exemplar "$exemplar" "$exemplar"
