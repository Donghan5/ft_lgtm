#!/bin/bash
# Sourced by scripts/check.sh and scripts/check-failures.sh: requests through the ingress and the signals they leave in
# Grafana. A run is known by its name: its source is $work/<name>.<extension>, its response $work/<name>.json.

readonly FIXTURES=scripts/check/fixtures
readonly RUN_URL=http://lgtm.local/api/run
readonly GATEWAY_URL=http://ipfs.lgtm.local
readonly SHORT_URL_PATTERN='^http://lgtm\.local/s/[0-9A-Za-z]{10}$'
readonly SUCCESS_STAGES="compilation execution ipfs.upload short_url.generation"
# A path per hostname that answers 200 only when its workload behind the ingress is up.
declare -rA HEALTH_PATHS=([lgtm.local]=/ [grafana.lgtm.local]=/api/health [ipfs.lgtm.local]=/ipfs/bafkqaaa)
readonly INGRESS_WAIT=30
# The language of a run follows from the extension of its source file.
declare -rA LANGUAGES=([c]=c [rs]=rust [go]=go [ts]=assemblyscript)
# Metrics reach Mimir after the SDK export interval (10 s) and remote write; traces after the batch timeouts.
readonly TELEMETRY_ATTEMPTS=12
readonly TELEMETRY_PAUSE=10
# Seconds after the backend container start from which its samples are counted: after the final export of the previous
# pod, which can fall in the same second as the start, and before its own first export at 10 s.
readonly COUNTER_WINDOW_OFFSET=5
readonly INFRASTRUCTURE_DASHBOARD=dashboards/infrastructure.json
readonly PROFILING_DASHBOARD=dashboards/profiling.json
readonly INFRASTRUCTURE_JOBS='["kube-state-metrics", "kubelet-cadvisor", "node-exporter"]'
# Newest sample of each infrastructure source (docs/milestones.md §5.3 DEC-10).
readonly INFRASTRUCTURE_MAX_AGE=60
# The verification bound (application.md §6.1) and a margin for the export and the Job.
readonly VERIFICATION_WAIT=240

kube() {
  sudo k3s kubectl "$@"
}

delete_smoke_query() {
  kube -n observability delete job smoke-query --ignore-not-found --wait=false >/dev/null 2>&1
  kube -n observability delete configmap smoke-query --ignore-not-found >/dev/null 2>&1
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

# The workload is a Deployment unless its name says otherwise, as in daemonset/node-exporter.
workload_is_ready() {
  local workload=$2
  [[ $workload == */* ]] || workload=deployment/$workload
  kube -n "$1" rollout status "$workload" --timeout=60s >/dev/null
}

# The source file of a run.
source_file() {
  local extension
  for extension in "${!LANGUAGES[@]}"; do
    [[ ! -f $work/$1.$extension ]] || { echo "$work/$1.$extension"; return 0; }
  done
  echo "      $1 has no source file" >&2
  return 1
}

# Runs the source of a name. HTTP 200 is expected for every result about the user's program (application.md §3.2).
post_source() {
  local name=$1 file status
  file=$(source_file "$name") || return 1
  status=$(jq -n --rawfile source "$file" --arg language "${LANGUAGES[${file##*.}]}" '{$language, $source}' |
    curl -sS --max-time 60 -H 'Content-Type: application/json' --data-binary @- -o "$work/$name.json" \
      -w '%{http_code}' "$RUN_URL") || return 1
  [[ $status == 200 ]] || { echo "      $name -> HTTP $status, want 200"; return 1; }
}

# Runs a source and checks the response body with a jq expression.
run_returns() {
  local name=$1 expected=$2
  post_source "$name" || return 1
  jq -e "$expected" "$work/$name.json" >/dev/null || { jq -c . "$work/$name.json"; return 1; }
}

source_hash() {
  local file
  file=$(source_file "$1") || return 1
  sha256sum "$file" | awk '{print $1}'
}

source_hashes() {
  local name hashes=()
  for name in "$@"; do
    hashes+=("$(source_hash "$name")")
  done
  echo "${hashes[*]}"
}

# Fetches a gateway path into $work/gateway-file. A redirect is not content, so only HTTP 200 counts.
fetch_from_gateway() {
  local status
  status=$(curl -sS --max-time 30 -o "$work/gateway-file" -w '%{http_code}' "$GATEWAY_URL/ipfs/$1") || return 1
  [[ $status == 200 ]] || { echo "      /ipfs/$1 -> HTTP $status, want 200"; return 1; }
}

gateway_file_is() {
  fetch_from_gateway "$1" && cmp "$work/gateway-file" "$2"
}

# The run's directory holds exactly the source and its output, byte for byte (application.md §8.1).
gateway_holds_the_run() {
  local name=$1 file source_name cid stream listing
  file=$(source_file "$name") || return 1
  source_name=main.${file##*.}
  cid=$(jq -er '.share.cid' "$work/$name.json") || return 1
  fetch_from_gateway "$cid/" || return 1
  listing=$(grep -oE "href=\"/ipfs/$cid/[^\"?]+\"" "$work/gateway-file" | sort -u |
    sed -E 's#.*/([^/"]+)"#\1#' | tr '\n' ' ')
  [[ $listing == "$source_name stderr.txt stdout.txt " ]] || { echo "      directory listing: $listing"; return 1; }
  gateway_file_is "$cid/$source_name" "$file" || return 1
  for stream in stdout stderr; do
    jq -j ".run.$stream" "$work/$name.json" >"$work/expected-output"
    gateway_file_is "$cid/$stream.txt" "$work/expected-output" || return 1
  done
}

short_id() {
  local url
  url=$(jq -er '.share.short_url' "$work/$1.json") || return 1
  [[ $url =~ $SHORT_URL_PATTERN ]] || { echo "      short URL $url" >&2; return 1; }
  echo "${url##*/}"
}

# The short URL of a run redirects to the directory of its CID (application.md §9.3).
short_url_redirects() {
  local id cid answer
  id=$(short_id "$1") || return 1
  cid=$(jq -er '.share.cid' "$work/$1.json") || return 1
  answer=$(curl -sS -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 "http://lgtm.local/s/$id") || return 1
  [[ $answer == "302 $GATEWAY_URL/ipfs/$cid" ]] || { echo "      /s/$id -> $answer, want the CID $cid"; return 1; }
}

# --- TS16: Tempo, Mimir and Loki through the Grafana HTTP API, from a one-shot Job ---

# Runs the smoke Job once and keeps its output lines as $work/telemetry.jsonl. Traces are searched from the start of
# this check only, so an earlier run of the same fixture cannot stand in for this one. RESOLVED_SHORT_ID, when set, is
# a short ID whose resolution trace and logs are queried too, under the short ID instead of a source hash.
RESOLVED_SHORT_ID=
query_telemetry() {
  local hashes=$1
  delete_smoke_query
  # The dashboard's range queries are evaluated once, with the rate window Grafana uses at the 15 s scrape interval.
  jq -r '.panels[].targets[].expr | gsub("\\$__rate_interval"; "1m")' "$INFRASTRUCTURE_DASHBOARD" \
    >"$work/panel-queries.txt" || return 1
  jq --arg from "${SEARCH_START}000" '{from: $from, to: "now", queries: [.panels[0].targets[0]]}' "$PROFILING_DASHBOARD" \
    >"$work/profiling-query.json" || return 1
  kube -n observability create configmap smoke-query --from-file=scripts/check/smoke-query.sh \
    --from-file=panel-queries.txt="$work/panel-queries.txt" \
    --from-file=profiling-query.json="$work/profiling-query.json" >/dev/null || return 1
  sed -e "s/SOURCE_HASHES_PLACEHOLDER/$hashes/" -e "s/SEARCH_START_PLACEHOLDER/$SEARCH_START/" \
    -e "s/BACKEND_START_PLACEHOLDER/$BACKEND_START/" -e "s/SHORT_ID_PLACEHOLDER/$RESOLVED_SHORT_ID/" \
    -e "s/VERIFIED_CID_PLACEHOLDER/${VERIFIED_CID:-}/" \
    -e "s/UNAVAILABLE_SOURCE_PLACEHOLDER/${UNAVAILABLE_SOURCE:-}/" \
    scripts/check/smoke-job.yaml | kube apply -f - >/dev/null || return 1
  kube -n observability wait --for=condition=Complete --timeout=90s job/smoke-query >/dev/null || return 1
  kube -n observability logs job/smoke-query >"$work/smoke-query.log" || return 1
  grep '^{' "$work/smoke-query.log" >"$work/telemetry.jsonl"
  grep -v '^{' "$work/smoke-query.log" | sed 's/^/      /' || true
}

# A pod that ended with a VM shutdown stays listed as Completed, so only a running one counts. An empty start time is
# rejected here: date would read it as today's midnight.
counter_window_start() {
  local started
  started=$(kube -n app get pod -l app=backend,role=server --field-selector=status.phase=Running \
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

# Fails when the query failed, so a failed query never reads as a counter of 0.
executions_by_language() {
  jq -se 'map(select(.kind == "languages")) | first | select(.body.status == "success") | .body.data.result
    | map({key: .metric.language, value: (.value[1] | tonumber)}) | from_entries' "$work/telemetry.jsonl"
}

# The runs posted so far by language: every response in $work answered HTTP 200 for a run with a source file there.
runs_by_language() {
  local response file
  for response in "$work"/*.json; do
    file=$(source_file "$(basename "$response" .json)" 2>/dev/null) || continue
    echo "${LANGUAGES[${file##*.}]}"
  done | jq -Rn '[inputs] | group_by(.) | map({key: .[0], value: length}) | from_entries'
}

# Every span of a Tempo trace body with the service.name of its resource, as [{service, name, id, parent, error,
# attributes, links}]; span IDs stay as Tempo returns them (base64).
readonly TRACE_SPANS='
  def service: [.resource.attributes[]? | select(.key == "service.name") | .value.stringValue] | first;
  [(.batches // .resourceSpans // [])[] | service as $service | .. | objects | select(has("spanId") and has("name"))
    | {service: $service, name, id: .spanId, parent: (.parentSpanId // ""),
       error: ((.status.code // "") | tostring | test("ERROR|^2$")), links: (.links // []),
       attributes: ((.attributes // []) | map({key: .key, value: (.value | to_entries | first | .value)}) | from_entries)}]'

# The backend spans of the trace found for a key (DEC-09: Kubo spans are checked apart), as TRACE_SPANS objects.
trace_spans() {
  all_trace_spans "$1" | jq 'map(select(.service == "backend"))'
}

all_trace_spans() {
  jq -s --arg hash "$1" "map(select(.kind == \"trace\" and .hash == \$hash)) | first | .body | $TRACE_SPANS" \
    "$work/telemetry.jsonl"
}

# The profile.* attributes of a run's execution span (observability.md §7) match a jq condition; .profile holds them without
# the prefix and integers as numbers. A run without a profile has an empty object.
profile_matches() {
  trace_spans "$(source_hash "$1")" | jq -e "
    map(select(.name == \"execution\")) | first
    | {profile: (.attributes | with_entries(select(.key | startswith(\"profile.\"))
        | .key |= ltrimstr(\"profile.\")
        | .value |= (tonumber? // .)))}
    | $2" >/dev/null
}

# The profiling dashboard's query, sent the way the dashboard sends it, returns a run that fills every column. Grafana's
# Tempo plugin fails the whole query when one value is a list (observability.md §7).
profiling_dashboard_shows_runs() {
  jq -se 'map(select(.kind == "profiling_query")) | first | .body.results.A.frames[0]
    | [.schema.fields[].name] as $names
    | ["language", "profile.status", "profile.cpu_time_us", "profile.hot_functions", "profile.hot_paths", "profile.memory.peak_bytes",
      "profile.allocations.count", "profile.allocations.requested_bytes"] as $columns
    | ($columns - $names == [])
    and ([.data.values[$columns[] as $column | $names | index($column)]] | transpose | any(.[]; all(.[]; . != null)))' \
    "$work/telemetry.jsonl" >/dev/null
}

# Kubo spans of the IPFS node join the trace of a run as children of its ipfs.upload span (observability.md §3.3, DI2).
kubo_joins_the_upload() {
  all_trace_spans "$(source_hash "$1")" | jq -e '
    (map(select(.service == "backend" and .name == "ipfs.upload")) | first | .id) as $upload
    | $upload != null and any(.[]; .service == "ipfs" and .parent == $upload)' >/dev/null
}

# The verification of the run's CID has its own trace (observability.md §3.1): the root links to the ipfs.upload span
# of the success run, discovery succeeded, and the verification peer's Kubo spans are in it (DI2 for discovery).
verification_matches() {
  local upload
  upload=$(trace_spans "$(source_hash success)" | jq -r 'map(select(.name == "ipfs.upload")) | first | .id // ""')
  [[ -n $upload ]] || return 1
  jq -s 'map(select(.kind == "verification")) | first | .body' "$work/telemetry.jsonl" | jq -e --arg cid "$VERIFIED_CID" \
    --arg upload "$upload" "$TRACE_SPANS"' | (map(select(.name == "ipfs.verification")) | first) as $root
    | $root != null and ($root.parent == "") and ($root.error | not)
    and ([$root.links[].spanId] == [$upload])
    and $root.attributes["ipfs.cid"] == $cid
    and any(.[]; .name == "ipfs.provider_discovery" and .parent == $root.id and (.error | not))
    and any(.[]; .service == "verification-peer")' >/dev/null
}

# Polls the TS16 Job until the verification of the success run arrived, within the 180 s bound and a margin.
verification_arrived() {
  local hashes=$1 deadline=$(($(date +%s) + VERIFICATION_WAIT))
  VERIFIED_CID=$(jq -r '.share.cid // ""' "$work/success.json")
  [[ -n $VERIFIED_CID ]] || return 1
  while (($(date +%s) < deadline)); do
    # Traces leave the backend every second, metrics every 10 s: wait for all three.
    query_telemetry "$hashes" >/dev/null 2>&1 && verification_matches && discoveries_are_counted &&
      discovery_exemplar_opens_a_trace && return 0
    sleep 10
  done
  return 1
}

# A discovery exemplar opens the verification trace it was recorded in (observability.md §5).
discovery_exemplar_opens_a_trace() {
  jq -se 'map(select(.kind == "discovery_exemplar")) | first | .body
    | [.. | objects | select(has("spanId") and has("name")) | .name] | index("ipfs.verification") != null' \
    "$work/telemetry.jsonl" >/dev/null
}

# Successful verifications are counted (observability.md §2.1).
discoveries_are_counted() {
  jq -se 'map(select(.kind == "discoveries")) | first | .body.data.result // []
    | any(.[]; .metric.result == "success" and (.value[1] | tonumber) >= 1)' "$work/telemetry.jsonl" >/dev/null
}

# The trace holds the root span and exactly the expected stage spans, each carrying source.hash; every span carries the
# language of the run; only the failing stage has the error status; ipfs.cid only after an upload.
trace_matches() {
  local name=$1 stages=$2 failing=$3 hash cid file
  hash=$(source_hash "$name")
  cid=$(jq -r '.share.cid // ""' "$work/$name.json")
  file=$(source_file "$name") || return 1
  trace_spans "$hash" | jq -e --arg hash "$hash" --arg stages "$stages" --arg failing "$failing" --arg cid "$cid" \
    --arg language "${LANGUAGES[${file##*.}]}" '
    ($stages | split(" ")) as $expected
    | (map(.name) | index("POST /api/run") != null)
    and ([.[] | select(.name != "POST /api/run") | .name] | sort == ($expected | sort))
    and (map(select(.name != "POST /api/run")) | all(.attributes["source.hash"] == $hash))
    and all(.attributes.language == $language)
    and ([.[] | select(.error) | .name] == (if $failing == "" then [] else [$failing] end))
    and (if $cid == "" then all(.attributes["ipfs.cid"] == null)
         else (map(select(.name == "ipfs.upload")) | first | .attributes["ipfs.cid"] == $cid) end)' >/dev/null
}

# Every span of the trace found for a source hash has the log record of its own stage with its span ID, so the log link
# of each span finds it. A record without an event, such as a skipped verification, belongs to no stage. Tempo returns
# span IDs in base64, Loki in hex.
readonly SPAN_LOGS_MATCH='
  def digit: if . >= 97 then . - 71 elif . >= 65 then . - 65 elif . >= 48 then . + 4 elif . == 43 then 62 else 63 end;
  def bits($width): . as $n | [range($width - 1; -1; -1) | ($n / pow(2; .) | floor) % 2];
  def hex: [explode[] | select(. != 61) | digit | bits(6)[]] as $bits
    | [range(0; 16) | $bits[. * 4:. * 4 + 4] | reduce .[] as $bit (0; . * 2 + $bit) | "0123456789abcdef"[.:. + 1]] | add;
  def backend: (.batches // .resourceSpans // [])[]
    | select(any(.resource.attributes[]?; .key == "service.name" and .value.stringValue == "backend"));
  ([.[] | select(.kind == "trace" and .hash == $hash) | .body | backend | .. | objects | select(has("spanId") and has("name"))
    | {event: ({"POST /api/run": "request", "GET /s/{short_id}": "resolution"}[.name] // .name), span_id: (.spanId | hex)}] | unique) as $spans
  | ([.[] | select(.kind == "logs" and .hash == $hash) | .body.data.result[]?.stream | select(.event != null) | {event, span_id}] | unique) as $logs
  | ($spans | length > 0) and $spans == $logs'

logs_match() {
  jq -se --arg hash "$(source_hash "$1")" "$SPAN_LOGS_MATCH" "$work/telemetry.jsonl" >/dev/null
}

# The resolution has a trace of its own with one span (observability.md §3.1), and its log record.
resolution_is_traced() {
  trace_spans "$RESOLVED_SHORT_ID" | jq -e 'length == 1 and (.[0] | .name == "GET /s/{short_id}" and (.error | not)
    and .attributes.result == "found")' >/dev/null &&
    jq -se --arg hash "$RESOLVED_SHORT_ID" "$SPAN_LOGS_MATCH" "$work/telemetry.jsonl" >/dev/null
}

# --- Infrastructure metrics (bonus, docs/milestones.md §5.3 DEC-10) ---

# up = 1 for each of the three sources, and the newest sample of each is younger than INFRASTRUCTURE_MAX_AGE and, when
# a Unix time is given, taken after it.
infrastructure_is_fresh() {
  local since=${1:-0}
  jq -se --argjson jobs "$INFRASTRUCTURE_JOBS" --argjson max "$INFRASTRUCTURE_MAX_AGE" --argjson since "$since" '
    def by_job($kind): map(select(.kind == $kind)) | first | .body.data.result // []
      | map({key: .metric.job, value: (.value[1] | tonumber)}) | from_entries;
    by_job("infrastructure_up") as $up | by_job("infrastructure_age") as $age
    | by_job("infrastructure_sampled_at") as $sampled
    | all($jobs[]; $up[.] == 1 and $age[.] != null and $age[.] < $max and $sampled[.] != null and $sampled[.] > $since)' \
    "$work/telemetry.jsonl" >/dev/null ||
    { jq -sc 'map(select(.kind | IN("infrastructure_up", "infrastructure_age", "infrastructure_sampled_at"))
        | .body.data.result)' "$work/telemetry.jsonl" | sed 's/^/      /'; return 1; }
}

