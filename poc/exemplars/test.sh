#!/bin/bash
set -uo pipefail

readonly NAMESPACE=o4-poc
readonly PASSWORD_FILE=$HOME/o4/grafana-password
readonly GRAFANA=http://localhost:13000
readonly APP=http://localhost:18080
readonly NORMAL_REQUESTS=${NORMAL_REQUESTS:-60}
failures=0
forwards=()

cleanup() {
  kill "${forwards[@]}" 2>/dev/null
}
trap cleanup EXIT

report() {
  if [[ $2 == true ]]; then
    echo "PASS  $1"
  else
    failures=$((failures + 1))
    echo "FAIL  $1"
  fi
}

forward() {
  sudo k3s kubectl -n "$NAMESPACE" port-forward "service/$1" "$2" >/dev/null 2>&1 &
  forwards+=($!)
}

grafana() {
  curl -sS --max-time 20 -K <(printf 'user = "admin:%s"\n' "$(<"$PASSWORD_FILE")") "$GRAFANA$1" "${@:2}"
}

source_query() {
  grafana "/api/datasources/proxy/uid/$1" -G "${@:2}"
}

run_code() {
  curl -fsS --max-time 10 -X POST "$APP/api/run?$1"
}

exemplars() {
  grafana "/api/datasources/proxy/uid/mimir/api/v1/query_exemplars" -G \
    --data-urlencode 'query=histogram_quantile(0.95, sum by (le) (rate(run_request_duration_seconds_bucket[1m])))' \
    --data-urlencode "start=$(($(date +%s) - 900))" --data-urlencode "end=$(date +%s)"
}

wait_for() {
  local limit=$1 pattern=$2
  shift 2
  local began=$SECONDS
  while ((SECONDS - began < limit)); do
    "$@" | grep -qE "$pattern" && return 0
    sleep 2
  done
  return 1
}

check_trace() {
  local label=$1 id=$2 body
  report "$label request appears as an exemplar ($id)" "$(wait_for 60 "$id" exemplars && echo true)"
  wait_for 30 '"spans"' grafana "/api/datasources/proxy/uid/tempo/api/v2/traces/$id"
  body=$(grafana "/api/datasources/proxy/uid/tempo/api/v2/traces/$id")
  for span in "POST /api/run" compilation execution; do
    report "$label trace has span '$span'" "$(grep -qF "\"$span\"" <<<"$body" && echo true)"
  done
  printf '%s' "$body" >"/tmp/o4-trace-$label.json"
}

check_logs() {
  local id=$1 found=false
  wait_for 30 "$id" grafana "/api/datasources/proxy/uid/loki/loki/api/v1/query_range" -G \
    --data-urlencode "query={service_name=\"backend\"} | trace_id=\"$id\"" && found=true
  report "logs found by trace ID" "$found"
}

main() {
  local slow failed status
  echo "== $(date -Is)"
  forward app 18080:8080
  forward grafana 13000:3000
  sleep 4
  for ((request = 0; request < NORMAL_REQUESTS; request++)); do
    run_code "ms=$((RANDOM % 300))" >/dev/null
  done
  slow=$(run_code "ms=3000")
  failed=$(run_code "ms=700&fail=1")
  check_trace slow "$slow"
  check_trace failed "$failed"
  report "failed trace carries an error status" "$(grep -qE 'STATUS_CODE_ERROR|"code": ?2' /tmp/o4-trace-failed.json && echo true)"
  check_logs "$slow"
  status=$(curl -sS -o /dev/null -w '%{http_code}' "$GRAFANA/api/datasources")
  report "Grafana rejects anonymous access ($status)" "$([[ $status == 401 ]] && echo true)"
  echo "failures: $failures"
  ((failures == 0))
}

main
