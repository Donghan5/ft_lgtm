#!/bin/sh
# TS16: runs inside the smoke Job (curlimages/curl). Queries Mimir and Tempo through the Grafana HTTP API and prints
# one JSON object per line for the host to check with jq. The password comes from the Secret through the environment
# and is never printed.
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
for hash in $SOURCE_HASHES; do
  ids=$(query -G "$grafana/api/datasources/proxy/uid/tempo/api/search" --data-urlencode "limit=5" \
    --data-urlencode "start=$SEARCH_START" --data-urlencode "end=$(($(date +%s) + 60))" \
    --data-urlencode "q={ span.source.hash = \"$hash\" }" | grep -o '"traceID":"[0-9a-f]*"' | head -n 1 | cut -d '"' -f 4)
  if [ -z "$ids" ]; then
    printf '{"kind":"trace","hash":"%s","body":null}\n' "$hash"
    continue
  fi
  printf '{"kind":"trace","hash":"%s","body":%s}\n' "$hash" \
    "$(query "$grafana/api/datasources/proxy/uid/tempo/api/traces/$ids" || echo null)"
done
