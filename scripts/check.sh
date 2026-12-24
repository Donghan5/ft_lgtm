#!/bin/bash
# make check: cluster smoke checks and network policy deny tests (rules/testing.md §4, §5).
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh
source scripts/check/cluster.sh

readonly INGRESS_ADDRESS=192.168.56.10
readonly HOSTNAMES=(lgtm.local grafana.lgtm.local ipfs.lgtm.local)
readonly NAMESPACES=(app observability)
readonly APP_WORKLOADS=(ipfs verification-peer backend frontend)
readonly OBSERVABILITY_WORKLOADS=(mimir loki tempo collector grafana kube-state-metrics daemonset/node-exporter)
readonly EXAMPLES=frontend/src/examples
# The eight runs of the TS16 counter delta by the stage that ends them. Every other run adds to the counters, so it
# comes after the comparison.
readonly FAILED_COMPILATIONS=(compile_error filesystem network)
readonly FAILED_EXECUTIONS=(trap time output memory)
readonly SMOKE_RUNS=(success "${FAILED_COMPILATIONS[@]}" "${FAILED_EXECUTIONS[@]}")
readonly LANGUAGE_TOURS=(example-rust-language_tour example-go-language_tour example-assemblyscript-language_tour)
readonly EXTERNAL_URL=https://1.1.1.1/
# One of 62^10 random short IDs: that a run received it is practically impossible.
readonly UNKNOWN_SHORT_ID=0000000000

work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"; cleanup_cluster_objects' EXIT

cleanup_cluster_objects() {
  delete_smoke_query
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

# --- Backend smoke runs through the ingress (rules/testing.md §4, Backend and Security rows) ---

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
  local name=$1 expected=$2 response="$work/$1.json"
  post_source "$name" || return 1
  jq -e --argjson expected "$expected" "$EXAMPLE_MATCHES" "$response" >/dev/null ||
    { echo "      want $expected"; jq -c . "$response" | cut -c1-600; return 1; }
}

check_examples() {
  local listing language extension id expected name
  listing=$(jq -er '.languages[] | .id as $language | .extension as $extension | .groups[].examples[]
    | [$language, $extension, .id, (.expected | tojson)] | join("\t")' "$EXAMPLES/examples.json") ||
    { step "read the example catalog" false; return; }
  while IFS=$'\t' read -r language extension id expected; do
    name=example-$language-$id
    # The catalog keeps AssemblyScript sources as .as files; the backend names them main.ts.
    cp "$EXAMPLES/$id.$extension" "$work/$name.${extension/#as/ts}"
    step "example ($language): $id" example_returns_expected "$name" "$expected" </dev/null
  done <<<"$listing"
}

# Every run posted since the counters before the smoke runs is counted under its own language, and the language tours of
# the polyglot bonus reached Tempo and Loki.
language_telemetry_arrived() {
  local before=$1 hashes=$2 attempt name sent after
  [[ $before != null ]] || { echo "      the language counters before the smoke runs could not be read"; return 1; }
  sent=$(runs_by_language)
  for ((attempt = 1; attempt <= TELEMETRY_ATTEMPTS; attempt++)); do
    sleep "$TELEMETRY_PAUSE"
    query_telemetry "$hashes" || continue
    after=$(executions_by_language) || continue
    jq -ne --argjson b "$before" --argjson a "$after" --argjson s "$sent" \
      '($a | keys) == ($b + $s | keys) and all($s | keys[]; ($a[.] // 0) - ($b[.] // 0) == $s[.])' >/dev/null || continue
    for name in "${LANGUAGE_TOURS[@]}"; do
      logs_match "$name" || continue 2
    done
    return 0
  done
  echo "      executions by language before $before, after ${after:-unknown}, posted $sent"
  return 1
}

# Swapped language labels show only when the languages have different numbers of runs, so a language that shares its
# number with another one runs once more.
run_counts_differ_by_language() {
  local again language name file
  for ((again = 1; again <= 10; again++)); do
    language=$(runs_by_language | jq -r 'to_entries | group_by(.value) | map(select(length > 1)) | first | .[0].key // ""')
    [[ -n $language ]] || return 0
    for name in success "${LANGUAGE_TOURS[@]}"; do
      file=$(source_file "$name") || return 1
      [[ ${LANGUAGES[${file##*.}]} != "$language" ]] || break
    done
    cp "$file" "$work/again-$again.${file##*.}" || return 1
    run_returns "again-$again" '.outcome == "success"' || return 1
  done
  return 1
}

check_languages() {
  local before=$1 name hashes
  hashes=$(source_hashes "${LANGUAGE_TOURS[@]}")
  for name in "${LANGUAGE_TOURS[@]}"; do
    step "IPFS: ${name#example-} directory holds its source, stdout and stderr" gateway_holds_the_run "$name"
    step "short URL: ${name#example-} redirects to its directory" short_url_redirects "$name"
  done
  step "every language has its own number of runs" run_counts_differ_by_language
  step "executions counted by language, traces and logs found for each" language_telemetry_arrived "$before" "$hashes"
  for name in "${LANGUAGE_TOURS[@]}"; do
    step "trace: ${name#example-} has every stage, source.hash and ipfs.cid" trace_matches "$name" \
      "$SUCCESS_STAGES" ""
    step "profile: ${name#example-} has memory, and allocations unless it is Go" profile_matches "$name" \
      ".profile | .status == \"complete\" and .[\"memory.peak_bytes\"] >= .[\"memory.initial_bytes\"]
        and .[\"memory.initial_bytes\"] > 0 and ((.[\"allocations.count\"] // 0) > 0) == $([[ $name == *-go-* ]] && echo false || echo true)"
  done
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

exemplar_opens_a_trace() {
  jq -se '([.[] | select(.kind == "exemplars") | .body.data[]?.exemplars[]?.labels.trace_id]) as $ids
    | any(.[]; .kind == "exemplar" and (.hash | IN($ids[]))
        and ([.body | .. | objects | select(has("spanId")) | .name] | index("POST /api/run") != null))' \
    "$work/telemetry.jsonl" >/dev/null
}

correlation_arrived() {
  local name
  for name in "${SMOKE_RUNS[@]}"; do
    logs_match "$name" || return 1
  done
  resolutions_are_counted && resolution_is_traced && exemplar_opens_a_trace
}

# One short URL was generated and every result except error was resolved by this check, and possibly more before it.
resolutions_are_counted() {
  jq -se '(map(select(.kind == "short_urls" or .kind == "resolutions"))
      | map({key: .kind, value: [.body.data.result[]?.metric.result]}) | from_entries)
    | (.short_urls | index("success") != null) and (["found", "invalid", "not_found"] - .resolutions == [])' \
    "$work/telemetry.jsonl" >/dev/null
}

# The dashboards are provisioned with their panels (rules/testing.md §4, Dashboards row).
dashboards_are_provisioned() {
  jq -se 'map(select(.kind == "dashboard")) | map({key: .uid, value: (.body.dashboard.panels // [] | length)})
    | from_entries == {"ft-lgtm-executions": 13, "ft-lgtm-traces": 6, "ft-lgtm-infrastructure": 5, "ft-lgtm-profiling": 3}' \
    "$work/telemetry.jsonl" >/dev/null
}

# --- Infrastructure metrics (bonus, docs/milestones.md §5.3 DEC-02, DEC-10) ---

# The metric names stored under source=infrastructure are exactly those of the Collector's allow-list.
infrastructure_names_are_allowed() {
  local allowed
  allowed=$(grep -oP "regex: '\Kup\|[^']*" k8s/observability/config/collector.yaml | head -n 1) || return 1
  jq -se --arg allowed "$allowed" '
    ($allowed | split("|") | sort) as $want
    | (map(select(.kind == "infrastructure_names")) | first | [.body.data.result[]?.metric.__name__] | sort) as $have
    | if $have == $want then true else ("      stored \($have - $want), missing \($want - $have)" | stderr | false) end' \
    "$work/telemetry.jsonl" >/dev/null
}

# Every query of the infrastructure dashboard answers with at least one series.
panel_queries_return_data() {
  local count
  count=$(jq -r '[.panels[].targets[]] | length' "$INFRASTRUCTURE_DASHBOARD") || return 1
  jq -se --argjson count "$count" '
    map(select(.kind == "panel_query")) as $answers
    | ($answers | length) == $count
      and all($answers[]; .body.status == "success" and (.body.data.result | length > 0))' \
    "$work/telemetry.jsonl" >/dev/null ||
    { jq -sc '.[] | select(.kind == "panel_query" and (.body.data.result // [] | length == 0)) | .index' \
      "$work/telemetry.jsonl" | sed 's/^/      empty panel query, index /'; return 1; }
}

# rules/security.md K4: no rule granted to a service account with a token names Secrets or every resource, in any
# namespace, including rules limited to named Secrets. Only can-i --list shows those: can-i on the bare resource does not.
cannot_read_secrets() {
  local namespaces namespace rules
  namespaces=$(kube get namespaces -o jsonpath='{.items[*].metadata.name}') || return 1
  [[ -n $namespaces ]] || return 1
  for namespace in $namespaces; do
    rules=$(kube auth can-i --list -n "$namespace" --as="system:serviceaccount:observability:$1" --no-headers) ||
      return 1
    if awk '$1 ~ /^(secrets|\*)(\.|$)/ {found = 1} END {exit !found}' <<<"$rules"; then
      echo "      $1 in $namespace:"
      awk '$1 ~ /^(secrets|\*)(\.|$)/' <<<"$rules" | sed 's/^/        /'
      return 1
    fi
  done
}

pod_address() {
  local address
  address=$(kube -n observability get pod -l "app=$1" --field-selector=status.phase=Running \
    -o jsonpath='{.items[0].status.podIP}') || return 1
  [[ -n $address ]] || return 1
  echo "$address"
}

# DEC-07: the exporters accept their metrics port from the Collector only.
exporter_deny_tests() {
  local node_exporter kube_state_metrics
  node_exporter=http://$(pod_address node-exporter):9100/ || { step "read the Node Exporter pod address" false; return; }
  kube_state_metrics=http://$(pod_address kube-state-metrics):8080/ ||
    { step "read the kube-state-metrics pod address" false; return; }
  start_probe plain observability "role: probe" || { step "start the unlabeled probe in observability" false; return; }
  start_probe as-collector observability "app: collector" || { step "start the Collector-labeled probe" false; return; }
  step "DEC-07 deny: unlabeled probe -> Node Exporter" probe_blocked observability plain "$node_exporter"
  step "DEC-07 control: Collector-labeled probe -> Node Exporter" probe_reaches observability as-collector "$node_exporter"
  step "DEC-07 deny: unlabeled probe -> kube-state-metrics" probe_blocked observability plain "$kube_state_metrics"
  step "DEC-07 control: Collector-labeled probe -> kube-state-metrics" probe_reaches observability as-collector \
    "$kube_state_metrics"
  step "TS19: the Collector-labeled probe is not a Collector Service endpoint" probe_is_not_an_endpoint observability \
    as-collector collector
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

# A replaced backend pod still knows the short URLs of the previous one, and the same source gets a new one. It comes
# last: the counters start again from 0.
check_short_url_persistence() {
  local deadline
  step "backend pod replaced" replace_backend_pod || return
  deadline=$((SECONDS + INGRESS_WAIT))
  until short_url_redirects success >/dev/null 2>&1 || ((SECONDS >= deadline)); do
    sleep 2
  done
  step "short URL: still redirects after the backend pod was replaced" short_url_redirects success
  cp "$work/success.c" "$work/success_again.c"
  step "short URL: the same source runs again" run_returns success_again '.outcome == "success"'
  step "short URL: the same source gets the same CID and another short URL" shared_again_under_a_new_url
  step "short URL: the new one redirects too" short_url_redirects success_again
}

replace_backend_pod() {
  kube -n app delete pod -l app=backend,role=server --timeout=90s >/dev/null && workload_is_ready app backend
}

shared_again_under_a_new_url() {
  jq -se '.[0].share.cid == .[1].share.cid and .[0].share.short_url != .[1].share.short_url' \
    "$work/success.json" "$work/success_again.json" >/dev/null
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
  step "TS19: the backend-labeled probe is not a backend Service endpoint" probe_is_not_an_endpoint app as-backend backend
  verification_peer_deny_tests "$rpc" "$collector"
  for name in mimir:8080 loki:3100 tempo:3200; do
    step "N3 deny: unlabeled probe -> ${name%%:*}" probe_blocked app plain \
      "http://${name%%:*}.observability.svc.cluster.local:${name#*:}/"
  done
  step "N3 control: Grafana data source health for Mimir, Loki, Tempo (TS16 Job)" datasources_are_healthy
  exporter_deny_tests
}

# curl reached a port that does not speak HTTP, such as the Kubo swarm port: an empty or broken reply, not a block.
probe_connects() {
  local status
  status=$(probe_exit "$@")
  [[ $status == 52 || $status == 56 || $status == 0 ]] || { echo "      $3: curl exit $status, want a connection"; return 1; }
}

# infrastructure.md §6 and rules/security.md N1/N2 for the verification peer (Deep IPFS bonus, DI4).
verification_peer_deny_tests() {
  local rpc=$1 collector=$2 swarm peer=http://verification-peer-rpc.app.svc.cluster.local:5001/api/v0/version
  start_probe as-verifier app "app: verification-peer" || { step "start the verifier-labeled probe (TS18)" false; return; }
  swarm=$(kube -n app get pod -l app=ipfs --field-selector=status.phase=Running -o jsonpath='{.items[0].status.podIP}')
  [[ -n $swarm ]] || { step "read the IPFS node's pod address" false; return; }
  swarm="http://$swarm:4001/"
  step "DI4 deny: verifier-labeled probe -> IPFS node swarm port inside the cluster" probe_blocked app as-verifier "$swarm"
  step "DI4 control: unlabeled probe -> IPFS node swarm port" probe_connects app plain "$swarm"
  step "N2 deny: verifier-labeled probe -> Kubo RPC" probe_blocked app as-verifier "$rpc"
  step "N2 control: verifier-labeled probe -> external IP" probe_reaches app as-verifier "$EXTERNAL_URL"
  step "N2 deny: verifier-labeled probe -> Collector application receiver" probe_blocked app as-verifier "$collector" \
    --http2-prior-knowledge
  step "N2 control: verifier-labeled probe -> its Kubo traces receiver" probe_reaches app as-verifier \
    "${collector%:4317/}:4320/" --http2-prior-knowledge
  step "N1 deny: unlabeled probe -> verification peer RPC" probe_blocked app plain "$peer"
  step "N1 control: backend-labeled probe -> verification peer RPC" probe_reaches app as-backend "$peer"
  step "TS19: the verifier-labeled probe is not a verification peer Service endpoint" probe_is_not_an_endpoint app \
    as-verifier verification-peer-rpc
  step "DI4: the verification peer is not connected to the IPFS node" verification_peer_is_apart
}

verification_peer_is_apart() {
  local node peer peers
  node=$(kube -n app exec deploy/ipfs -- ipfs id -f '<id>') || return 1
  [[ -n $node ]] || return 1
  # A failed read proves nothing, so it fails the check instead of reading as "not connected".
  # By role: the verifier-labeled probe also matches the Deployment's selector.
  peer=$(kube -n app get pod -l app=verification-peer,role=server --field-selector=status.phase=Running \
    -o jsonpath='{.items[0].metadata.name}') || return 1
  peers=$(kube -n app exec "$peer" -- ipfs swarm peers) || return 1
  [[ $peers != *"$node"* ]]
}

# Arguments: namespace, probe pod, Service.
probe_is_not_an_endpoint() {
  local namespace=$1 probe=$2 service=$3 address slices
  address=$(kube -n "$namespace" get pod "$probe" -o jsonpath='{.status.podIP}') || return 1
  [[ -n $address ]] || return 1
  slices=$(kube -n "$namespace" get endpointslices -l "kubernetes.io/service-name=$service" -o json) || return 1
  jq -e --arg address "$address" '[.items[].endpoints[]?.addresses[]] | length > 0 and index($address) == null' \
    <<<"$slices" >/dev/null
}

main() {
  local name hashes before languages_before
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
  cp "$FIXTURES"/*.c "$work/"
  hashes=$(source_hashes "${SMOKE_RUNS[@]}")
  step "TS16 Job: counters before the smoke runs" query_telemetry "$hashes"
  before=$(executions_by_status 2>/dev/null || echo '{}')
  languages_before=$(executions_by_language 2>/dev/null) || languages_before=null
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
  step "IPFS: the run's directory holds its source, stdout and stderr" gateway_holds_the_run success
  step "short URL: redirects to the run's directory" short_url_redirects success
  step "short URL: an unknown short ID is not found" has_security_headers GET "/s/$UNKNOWN_SHORT_ID" "404 text/plain"
  step "short URL: another form is not found" has_security_headers GET /s/not-a-short-id "404 text/plain"
  RESOLVED_SHORT_ID=$(short_id success) || RESOLVED_SHORT_ID=
  step "S6: headers on the frontend page" has_security_headers GET / "200 text/html"
  step "S6: headers on a frontend error" has_security_headers GET /missing "404 text/html"
  step "S6: headers on an API response, preflight gets no CORS headers" has_security_headers OPTIONS /api/run \
    "405 application/json"
  step "S6: headers on an unmatched API route" has_security_headers GET /api/missing "404 text/plain"
  step "TS16: executions counted and traces searchable in Grafana" telemetry_arrived "$before" "$hashes"
  step "TS16 trace: success has every stage, source.hash and ipfs.cid" trace_matches success \
    "$SUCCESS_STAGES" ""
  for name in "${FAILED_COMPILATIONS[@]}"; do
    step "TS16 trace: $name marks the compilation span" trace_matches "$name" compilation compilation
  done
  for name in "${FAILED_EXECUTIONS[@]}"; do
    step "TS16 trace: $name marks the execution span" trace_matches "$name" "compilation execution" execution
  done
  for name in "${SMOKE_RUNS[@]}"; do
    step "TS16 logs: every span of the $name trace has its log record" logs_match "$name"
  done
  step "short URL: generation and resolutions are counted" resolutions_are_counted
  step "short URL: the resolution has its own trace and log record" resolution_is_traced
  step "profile: the endless loop was sampled for 5 s and names its hot function" profile_matches time \
    '.profile | .status == "complete" and .samples > 400 and .cpu_time_us > 4000000 and (.hot_functions | startswith("main ")) and (.hot_paths | startswith("main "))'
  step "profile: a module refused for its memory has none" profile_matches memory '.profile == {}'
  step "TS16 exemplar: a duration exemplar leads to its trace" exemplar_opens_a_trace
  step "DI2: Kubo spans of the IPFS node join the success trace under ipfs.upload" kubo_joins_the_upload success
  step "verification: the success CID has its own trace linked to its upload, counted, with an exemplar (<= ${VERIFICATION_WAIT} s)" \
    verification_arrived "$hashes"
  step "dashboards provisioned: 13, 6, 5 and 3 panels" dashboards_are_provisioned
  step "profiling: the dashboard query returns runs with every column" profiling_dashboard_shows_runs
  step "infrastructure: up = 1 for the three sources, newest sample under ${INFRASTRUCTURE_MAX_AGE} s" infrastructure_is_fresh
  step "infrastructure: the stored metric names are the allow-list" infrastructure_names_are_allowed
  step "infrastructure: every panel query of the dashboard returns data" panel_queries_return_data
  for name in collector kube-state-metrics; do
    step "K4: $name cannot read Secrets" cannot_read_secrets "$name"
  done
  deny_tests
  check_examples
  check_languages "$languages_before"
  check_short_url_persistence
  finish
}

main
