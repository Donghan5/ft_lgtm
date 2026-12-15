#!/bin/bash
# make check: cluster smoke checks and network policy deny tests (rules/testing.md §4, §5).
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

readonly INGRESS_ADDRESS=192.168.56.10
readonly HOSTNAMES=(lgtm.local grafana.lgtm.local ipfs.lgtm.local)
# A path per hostname that answers 200 only when its workload behind the ingress is up.
declare -rA HEALTH_PATHS=([lgtm.local]=/ [grafana.lgtm.local]=/api/health [ipfs.lgtm.local]=/ipfs/bafkqaaa)
readonly NAMESPACES=(app observability)
readonly APP_WORKLOADS=(ipfs backend frontend)
readonly OBSERVABILITY_WORKLOADS=(mimir loki tempo collector grafana)
readonly FIXTURES=scripts/check/fixtures
readonly EXAMPLES=frontend/src/examples
readonly RUN_URL=http://lgtm.local/api/run
readonly INGRESS_WAIT=30
readonly GATEWAY_URL=http://ipfs.lgtm.local
# Metrics reach Mimir after the SDK export interval (10 s) and remote write; traces after the batch timeouts.
readonly TELEMETRY_ATTEMPTS=12
# Seconds after the backend container start from which its samples are counted: after the final export of the previous
# pod, which can fall in the same second as the start, and before its own first export at 10 s.
readonly COUNTER_WINDOW_OFFSET=5
readonly TELEMETRY_PAUSE=10
readonly EXTERNAL_URL=https://1.1.1.1/

work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"; cleanup_cluster_objects' EXIT

kube() {
  sudo k3s kubectl "$@"
}

cleanup_cluster_objects() {
  kube -n observability delete job smoke-query --ignore-not-found --wait=false >/dev/null 2>&1
  kube -n observability delete configmap smoke-query --ignore-not-found >/dev/null 2>&1
  kube delete pod -A -l ft-lgtm-probe=true --ignore-not-found --wait=false >/dev/null 2>&1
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

# Retried for INGRESS_WAIT seconds: right after make deploy, Traefik can answer 502 until it routes to the new pods.
ingress_answers() {
  local status deadline=$((SECONDS + INGRESS_WAIT))
  while :; do
    status=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "http://$1${HEALTH_PATHS[$1]}") || status=000
    if [[ $status == 200 ]] || ((SECONDS >= deadline)); then
      break
    fi
    sleep 2
  done
  echo "      $1${HEALTH_PATHS[$1]} -> HTTP $status"
  [[ $status == 200 ]]
}

workload_is_ready() {
  kube -n "$1" rollout status "deployment/$2" --timeout=60s >/dev/null
}

# --- Backend smoke runs through the ingress (rules/testing.md §4, Backend and Security rows) ---

# Posts a C source file and keeps the response as $work/<name>.json.
post_source() {
  local file=$1 name=$2
  jq -n --rawfile source "$file" '{language: "c", source: $source}' |
    curl -sS --max-time 60 -H 'Content-Type: application/json' --data-binary @- "$RUN_URL" >"$work/$name.json"
}

# Runs a fixture and checks the response body with a jq expression.
run_returns() {
  local name=$1 expected=$2
  post_source "$FIXTURES/$name.c" "$name" || return 1
  jq -e "$expected" "$work/$name.json" >/dev/null || { jq -c . "$work/$name.json"; return 1; }
}

# Runs a catalog example of the frontend and compares the response with every field of its expected result (TS26).
readonly EXAMPLE_MATCHES='
  . as $response
  | {outcome, exit_code: .run.exit_code, limit: .run.limit, trap: .run.trap} as $actual
  | $expected | to_entries | length > 0 and all(
      if .key == "stdout_contains" then .value as $text | ($response.run.stdout // "") | contains($text)
      elif .key == "stdout_bytes" then .value == (($response.run.stdout // "") | utf8bytelength)
      elif .key == "diagnostics_contain" then .value as $text | ($response.compile.diagnostics // "") | contains($text)
      else (.key | in($actual)) and .value == $actual[.key] end)'

example_returns_expected() {
  local id=$1 expected=$2 response="$work/example-$1.json"
  post_source "$EXAMPLES/$id.c" "example-$id" || return 1
  jq -e --argjson expected "$expected" "$EXAMPLE_MATCHES" "$response" >/dev/null ||
    { echo "      want $expected"; jq -c . "$response" | cut -c1-600; return 1; }
}

check_examples() {
  local listing id expected
  listing=$(jq -er '.groups[].examples[] | [.id, (.expected | tojson)] | join("\t")' "$EXAMPLES/examples.json") ||
    { step "read the example catalog" false; return; }
  while IFS=$'\t' read -r id expected; do
    step "example: $id" example_returns_expected "$id" "$expected" </dev/null
  done <<<"$listing"
}

source_hash() {
  sha256sum "$FIXTURES/$1.c" | awk '{print $1}'
}

# The success run's directory holds the source and its output (application.md §8.1).
gateway_holds_the_run() {
  local cid
  cid=$(jq -er '.share.cid' "$work/success.json") || return 1
  cmp -s <(curl -sS --max-time 30 "$GATEWAY_URL/ipfs/$cid/main.c") "$FIXTURES/success.c" &&
    [[ $(curl -sS --max-time 30 "$GATEWAY_URL/ipfs/$cid/stdout.txt") == "$(jq -r '.run.stdout' "$work/success.json")" ]]
}

# Sends a cross-origin request through the ingress. The response has the expected status and media type, each
# header of rules/security.md S6 exactly once with its exact value, and no CORS header. The media type shows which
# workload answered: the frontend's 404 page is HTML, the API's is plain text.
has_security_headers() {
  local method=$1 path=$2 expected=$3 answer headers
  answer=$(curl -sS -X "$method" -H 'Origin: http://evil.example' -H 'Access-Control-Request-Method: POST' \
    -o /dev/null -D "$work/headers.txt" -w '%{http_code} %{content_type}' --max-time 10 "http://lgtm.local$path") || return 1
  headers=$(tr -d '\r' <"$work/headers.txt" | tr '[:upper:]' '[:lower:]')
  if [[ ${answer%%;*} != "$expected" ||
    $(grep '^content-security-policy:' <<<"$headers") != "content-security-policy: default-src 'self'" ||
    $(grep '^x-content-type-options:' <<<"$headers") != 'x-content-type-options: nosniff' ]] ||
    grep -q '^access-control-' <<<"$headers"; then
    echo "      $method $path -> HTTP $answer, want $expected"
    sed 's/^/      /' <<<"$headers"
    return 1
  fi
}

# --- TS16: Tempo, Mimir and Loki through the Grafana HTTP API, from a one-shot Job ---

# Runs the smoke Job once and keeps its output lines as $work/telemetry.jsonl. Traces are searched from the start of
# this check only, so an earlier run of the same fixture cannot stand in for this one.
query_telemetry() {
  local hashes=$1
  cleanup_cluster_objects
  kube -n observability create configmap smoke-query --from-file=scripts/check/smoke-query.sh >/dev/null || return 1
  sed -e "s/SOURCE_HASHES_PLACEHOLDER/$hashes/" -e "s/SEARCH_START_PLACEHOLDER/$SEARCH_START/" \
    -e "s/BACKEND_START_PLACEHOLDER/$BACKEND_START/" \
    scripts/check/smoke-job.yaml | kube apply -f - >/dev/null || return 1
  kube -n observability wait --for=condition=Complete --timeout=90s job/smoke-query >/dev/null || return 1
  kube -n observability logs job/smoke-query >"$work/smoke-query.log" || return 1
  grep '^{' "$work/smoke-query.log" >"$work/telemetry.jsonl"
  grep -v '^{' "$work/smoke-query.log" | sed 's/^/      /' || true
}

# An empty start time is rejected here: date would read it as today's midnight.
counter_window_start() {
  local started
  started=$(kube -n app get pod -l app=backend,role=server \
    -o jsonpath='{.items[0].status.containerStatuses[0].state.running.startedAt}') || return 1
  [[ -n $started ]] || return 1
  started=$(date -d "$started" +%s) || return 1
  echo $((started + COUNTER_WINDOW_OFFSET))
}

wait_until_after() {
  while (($(date +%s) <= $1)); do
    sleep 1
  done
}

executions_by_status() {
  jq -s 'map(select(.kind == "executions")) | first | .body.data.result // []
    | map({key: .metric.status, value: (.value[1] | tonumber)}) | from_entries' "$work/telemetry.jsonl"
}

# The spans of the trace found for a source hash, as [{name, error, attributes}].
trace_spans() {
  jq -s --arg hash "$1" 'map(select(.kind == "trace" and .hash == $hash)) | first | .body
    | [.. | objects | select(has("spanId") and has("name"))
       | {name, error: ((.status.code // "") | tostring | test("ERROR|^2$")),
          attributes: ((.attributes // []) | map({key: .key, value: (.value | to_entries | first | .value)}) | from_entries)}]' \
    "$work/telemetry.jsonl"
}

# The trace holds the root span and exactly the expected stage spans, each carrying source.hash; only the failing stage
# has the error status; ipfs.cid only after an upload.
trace_matches() {
  local name=$1 stages=$2 failing=$3 hash cid
  hash=$(source_hash "$name")
  cid=$(jq -r '.share.cid // ""' "$work/$name.json")
  trace_spans "$hash" | jq -e --arg hash "$hash" --arg stages "$stages" --arg failing "$failing" --arg cid "$cid" '
    ($stages | split(" ")) as $expected
    | (map(.name) | index("POST /api/run") != null)
    and ([.[] | select(.name != "POST /api/run") | .name] | sort == ($expected | sort))
    and (map(select(.name != "POST /api/run")) | all(.attributes["source.hash"] == $hash))
    and ([.[] | select(.error) | .name] == (if $failing == "" then [] else [$failing] end))
    and (if $cid == "" then all(.attributes["ipfs.cid"] == null)
         else (map(select(.name == "ipfs.upload")) | first | .attributes["ipfs.cid"] == $cid) end)' >/dev/null
}

# Every span of the trace found for a source hash has the log record of its own stage with its span ID, so the log link
# of each span finds it. Tempo returns span IDs in base64, Loki in hex.
readonly SPAN_LOGS_MATCH='
  def digit: if . >= 97 then . - 71 elif . >= 65 then . - 65 elif . >= 48 then . + 4 elif . == 43 then 62 else 63 end;
  def bits($width): . as $n | [range($width - 1; -1; -1) | ($n / pow(2; .) | floor) % 2];
  def hex: [explode[] | select(. != 61) | digit | bits(6)[]] as $bits
    | [range(0; 16) | $bits[. * 4:. * 4 + 4] | reduce .[] as $bit (0; . * 2 + $bit) | "0123456789abcdef"[.:. + 1]] | add;
  ([.[] | select(.kind == "trace" and .hash == $hash) | .body | .. | objects | select(has("spanId") and has("name"))
    | {event: (if .name == "POST /api/run" then "request" else .name end), span_id: (.spanId | hex)}] | unique) as $spans
  | ([.[] | select(.kind == "logs" and .hash == $hash) | .body.data.result[]?.stream | {event, span_id}] | unique) as $logs
  | ($spans | length > 0) and $spans == $logs'

logs_match() {
  jq -se --arg hash "$(source_hash "$1")" "$SPAN_LOGS_MATCH" "$work/telemetry.jsonl" >/dev/null
}

exemplar_opens_a_trace() {
  jq -se '([.[] | select(.kind == "exemplars") | .body.data[]?.exemplars[]?.labels.trace_id]) as $ids
    | any(.[]; .kind == "exemplar" and (.hash | IN($ids[]))
        and ([.body | .. | objects | select(has("spanId")) | .name] | index("POST /api/run") != null))' \
    "$work/telemetry.jsonl" >/dev/null
}

correlation_arrived() {
  logs_match success && logs_match compile_error && logs_match trap && exemplar_opens_a_trace
}

# Both dashboards are provisioned with their panels (rules/testing.md §4, Dashboards row).
dashboards_are_provisioned() {
  jq -se 'map(select(.kind == "dashboard")) | map({key: .uid, value: (.body.dashboard.panels // [] | length)})
    | from_entries == {"ft-lgtm-executions": 3, "ft-lgtm-traces": 4}' "$work/telemetry.jsonl" >/dev/null
}

datasources_are_healthy() {
  jq -se 'map(select(.kind == "health")) | length == 3 and all(.body.status == "OK")' "$work/telemetry.jsonl" >/dev/null
}

# Waits until the counters moved by the smoke runs' delta (1 success; compile error, trap, the three limits and the two
# denied imports are 7 failures) and every smoke trace is searchable. Then it also waits for the logs and an exemplar, which have steps of their own.
telemetry_arrived() {
  local before=$1 hashes=$2 attempt after arrived
  for ((attempt = 1; attempt <= TELEMETRY_ATTEMPTS; attempt++)); do
    sleep "$TELEMETRY_PAUSE"
    arrived=1
    query_telemetry "$hashes" || continue
    after=$(executions_by_status)
    if jq -ne --argjson b "$before" --argjson a "$after" \
      '(($a.success // 0) - ($b.success // 0)) == 1 and (($a.failure // 0) - ($b.failure // 0)) == 7' >/dev/null &&
      jq -se 'map(select(.kind == "trace")) | all(.body != null)' "$work/telemetry.jsonl" >/dev/null; then
      arrived=0
      correlation_arrived && break
    fi
  done
  echo "      executions before $before, after ${after:-unknown}"
  return "$arrived"
}

# --- TS17-TS19: deny tests from one-shot probe pods, each paired with a positive control ---

start_probe() {
  local name=$1 namespace=$2 labels=$3
  sed -e "s/PROBE_NAME/$name/" -e "s/PROBE_NAMESPACE/$namespace/" -e "s/PROBE_LABELS/ft-lgtm-probe: \"true\", $labels/" \
    scripts/check/probe-pod.yaml | kube apply -f - >/dev/null &&
    kube -n "$namespace" wait --for=condition=Ready --timeout=60s "pod/$name" >/dev/null
}

# curl exit 7 (refused) or 28 (timeout) means the connection was blocked; 0 means an HTTP response arrived. Any other
# status, including a failed kubectl exec, proves neither and fails both checks. Extra arguments go to curl.
probe_exit() {
  local namespace=$1 name=$2 url=$3 status=0
  shift 3
  kube -n "$namespace" exec "$name" -- curl -s -o /dev/null --connect-timeout 3 --max-time 5 "$@" "$url" || status=$?
  echo "$status"
}

probe_blocked() {
  local status
  status=$(probe_exit "$@")
  [[ $status == 7 || $status == 28 ]] || { echo "      $3: curl exit $status, want blocked"; return 1; }
}

probe_reaches() {
  local status
  status=$(probe_exit "$@")
  [[ $status == 0 ]] || { echo "      $3: curl exit $status, want an HTTP response"; return 1; }
}

deny_tests() {
  local rpc=http://ipfs-rpc.app.svc.cluster.local:5001/api/v0/version
  local backend=http://backend.app.svc.cluster.local:8080/api/run
  local collector=http://collector.observability.svc.cluster.local:4317/
  local grafana=http://grafana.observability.svc.cluster.local:3000/api/health
  local name
  start_probe plain app "role: probe" || { step "start the unlabeled probe (TS18)" false; return; }
  start_probe as-backend app "app: backend" || { step "start the backend-labeled probe (TS18)" false; return; }
  step "N1 deny: unlabeled probe -> backend" probe_blocked app plain "$backend"
  step "N1 control: backend through the ingress (smoke runs above)" test -s "$work/success.json"
  step "N1 deny: unlabeled probe -> Kubo RPC" probe_blocked app plain "$rpc"
  step "N1/N2 control: backend-labeled probe -> Kubo RPC" probe_reaches app as-backend "$rpc"
  step "N2 deny: backend-labeled probe -> external IP" probe_blocked app as-backend "$EXTERNAL_URL"
  step "N2 control: unlabeled probe -> external IP" probe_reaches app plain "$EXTERNAL_URL"
  step "N2 deny: backend-labeled probe -> Grafana" probe_blocked app as-backend "$grafana"
  step "N2 control: Grafana through the ingress" ingress_answers grafana.lgtm.local
  step "N2 control: backend-labeled probe -> Collector (gRPC), DNS" probe_reaches app as-backend "$collector" \
    --http2-prior-knowledge
  step "TS19: the backend-labeled probe is not a backend Service endpoint" probe_is_not_an_endpoint
  for name in mimir:8080 loki:3100 tempo:3200; do
    step "N3 deny: unlabeled probe -> ${name%%:*}" probe_blocked app plain \
      "http://${name%%:*}.observability.svc.cluster.local:${name#*:}/"
  done
  step "N3 control: Grafana data source health for Mimir, Loki, Tempo (TS16 Job)" datasources_are_healthy
}

probe_is_not_an_endpoint() {
  local address slices
  address=$(kube -n app get pod as-backend -o jsonpath='{.status.podIP}') || return 1
  [[ -n $address ]] || return 1
  slices=$(kube -n app get endpointslices -l kubernetes.io/service-name=backend -o json) || return 1
  jq -e --arg address "$address" '[.items[].endpoints[]?.addresses[]] | length > 0 and index($address) == null' \
    <<<"$slices" >/dev/null
}

main() {
  local name hashes before
  step "node Ready" node_is_ready
  step "Traefik rolled out" traefik_is_ready
  for name in "${NAMESPACES[@]}"; do
    step "namespace $name has default-deny ingress (N1/N3)" namespace_denies_ingress "$name"
  done
  for name in "${HOSTNAMES[@]}"; do
    step "$name resolves to $INGRESS_ADDRESS" resolves_to_ingress "$name"
    step "$name answers over HTTP through the ingress" ingress_answers "$name"
  done
  for name in "${APP_WORKLOADS[@]}"; do
    step "app/$name Ready" workload_is_ready app "$name"
  done
  for name in "${OBSERVABILITY_WORKLOADS[@]}"; do
    step "observability/$name Ready" workload_is_ready observability "$name"
  done
  SEARCH_START=$(date +%s)
  # The backend uses Recreate, so every pod before this one stopped before it started (TS16 counter window).
  if ! BACKEND_START=$(counter_window_start); then
    step "read the backend container start time" false
    finish
  fi
  wait_until_after "$BACKEND_START"
  hashes="$(source_hash success) $(source_hash compile_error) $(source_hash trap)"
  step "TS16 Job: counters before the smoke runs" query_telemetry "$hashes"
  before=$(executions_by_status 2>/dev/null || echo '{}')
  step "smoke: success" run_returns success '.outcome == "success" and .run.stdout == "hello from ft_lgtm\n"'
  step "smoke: compile error" run_returns compile_error '.outcome == "compile_error" and (.compile.diagnostics | length > 0)'
  step "smoke: runtime trap" run_returns trap '.outcome == "runtime_error" and .run.trap == "unreachable"'
  step "limit: time (5 s)" run_returns time '.outcome == "runtime_error" and .run.limit == "time"'
  step "limit: output (10 kB)" run_returns output '.outcome == "runtime_error" and .run.limit == "output" and .run.truncated'
  step "limit: memory (10 MB)" run_returns memory '.outcome == "runtime_error" and .run.limit == "memory"'
  step "limit: filesystem (path_open denied)" run_returns filesystem \
    '.outcome == "compile_error" and (.compile.diagnostics | contains("path_open"))'
  step "limit: network (sock_recv denied)" run_returns network \
    '.outcome == "compile_error" and (.compile.diagnostics | contains("sock_recv"))'
  step "IPFS: the gateway serves the run's source and output" gateway_holds_the_run
  step "S6: headers on the frontend page" has_security_headers GET / "200 text/html"
  step "S6: headers on a frontend error" has_security_headers GET /missing "404 text/html"
  step "S6: headers on an API response, preflight gets no CORS headers" has_security_headers OPTIONS /api/run \
    "405 application/json"
  step "S6: headers on an unmatched API route" has_security_headers GET /api/missing "404 text/plain"
  step "TS16: executions counted and traces searchable in Grafana" telemetry_arrived "$before" "$hashes"
  step "TS16 trace: success has every stage, source.hash and ipfs.cid" trace_matches success \
    "compilation execution ipfs.upload" ""
  step "TS16 trace: compile error marks the compilation span" trace_matches compile_error compilation compilation
  step "TS16 trace: runtime trap marks the execution span" trace_matches trap "compilation execution" execution
  for name in success compile_error trap; do
    step "TS16 logs: every span of the $name trace has its log record" logs_match "$name"
  done
  step "TS16 exemplar: a duration exemplar leads to its trace" exemplar_opens_a_trace
  step "dashboards provisioned: 3 and 4 panels" dashboards_are_provisioned
  deny_tests
  check_examples
  finish
}

main
