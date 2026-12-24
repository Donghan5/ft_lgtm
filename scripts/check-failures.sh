#!/bin/bash
# make check-failures: stops one dependency at a time in the cluster, checks the specified behaviour through the ingress
# and Grafana, and restores it (docs/milestones.md §4, F17 and F18; §5.4 for the verification peer). Then it injects the
# faults I1 to I5 of scripts/check/faults.sh. Run it after make check, never at the same time. Arguments name the
# scenarios to run; the default is all of them.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh
source scripts/check/cluster.sh
source scripts/check/faults.sh

readonly STOP_TIMEOUT=90
readonly RESTORE_TIMEOUT=180s
readonly RUN_ID=$(date +%s%N)
readonly RUN_SUCCEEDS='.outcome == "success" and (.share.cid | length > 0) and (.share.short_url | length > 0)
  and .run.exit_code == 0 and .run.stdout == "hello from ft_lgtm\n" and .run.stderr == ""'
readonly RUN_IS_NOT_SHARED='.outcome == "partial_success" and .warning == "ipfs_upload_failed" and (has("share") | not)
  and .run.exit_code == 0 and .run.stdout == "hello from ft_lgtm\n" and .run.stderr == ""'
readonly RUN_DOES_NOT_COMPILE='.outcome == "compile_error" and (.compile.diagnostics | length > 0)'

work=$(mktemp -d) || exit 1
# The workload stopped now, as "<namespace> <deployment>".
stopped=
# A second signal must not end the restore, so the first one turns them off.
trap 'trap "" HUP INT TERM; undo_faults; restore_stopped; delete_smoke_query; rm -rf "$work"' EXIT
trap 'trap "" HUP INT TERM; exit 1' HUP INT TERM

# --- Stopping and restoring a workload ---

# The manifests declare one replica for each of them, so restoring means one replica.
has_one_replica() {
  [[ $(kube -n "$1" get deployment "$2" -o jsonpath='{.spec.replicas}/{.status.readyReplicas}') == 1/1 ]]
}

is_stopped() {
  local namespace=$1 deployment=$2 service=$3 pods slices
  # Pods that ended with a VM shutdown stay listed as Completed.
  pods=$(kube -n "$namespace" get pod -l "app=$deployment" -o name \
    --field-selector=status.phase!=Succeeded,status.phase!=Failed) || return 1
  slices=$(kube -n "$namespace" get endpointslices -l "kubernetes.io/service-name=$service" -o json) || return 1
  [[ -z $pods ]] && jq -e '[.items[].endpoints[]?] | length == 0' <<<"$slices" >/dev/null
}

stop_workload() {
  local namespace=$1 deployment=$2 service=$3 deadline=$((SECONDS + STOP_TIMEOUT))
  stopped="$namespace $deployment"
  kube -n "$namespace" scale "deployment/$deployment" --replicas=0 >/dev/null || return 1
  until is_stopped "$namespace" "$deployment" "$service"; do
    ((SECONDS < deadline)) || return 1
    sleep 1
  done
}

restore_stopped() {
  local namespace deployment started=$SECONDS
  [[ -n $stopped ]] || return 0
  read -r namespace deployment <<<"$stopped"
  if kube -n "$namespace" scale "deployment/$deployment" --replicas=1 >/dev/null &&
    kube -n "$namespace" rollout status "deployment/$deployment" --timeout="$RESTORE_TIMEOUT" >/dev/null; then
    stopped=
    echo "      $namespace/$deployment Ready after $((SECONDS - started)) s"
    return 0
  fi
  echo "NOT RESTORED: run 'sudo k3s kubectl -n $namespace scale deployment/$deployment --replicas=1' in the VM" >&2
  return 1
}

# --- Runs and their signals ---

# A fixture under a new name with a comment of its own, so its source.hash finds this run only.
name_run() {
  local fixture=$1 name=$2
  { cat "$FIXTURES/$fixture.c"; echo "/* $name $RUN_ID */"; } >"$work/$name.c"
}

timed_run_returns() {
  local started status=0
  started=$(date +%s%N)
  run_returns "$@" || status=1
  echo "      $1 answered after $((($(date +%s%N) - started) / 1000000)) ms"
  return "$status"
}

counters() {
  jq -s '[.[] | select(.kind == "executions" or .kind == "uploads" or .kind == "short_urls") | .kind as $kind | .body.data.result[]?
    | {key: "\($kind) \(.metric.status // .metric.result)", value: (.value[1] | tonumber)}] | from_entries' \
    "$work/telemetry.jsonl"
}

# The counter queries answered too: a query that failed leaves its counters out of counters. The baseline run was
# executed, uploaded and given a short URL, so a counter without a series has not reached Mimir yet.
counters_sampled_after() {
  jq -se --argjson since "$1" '(map(select(.kind == "sampled_at")) | first
    | (.body.data.result[0].value[1] // "0" | tonumber) > $since)
    and (map(select(.kind == "executions" or .kind == "uploads" or .kind == "short_urls")) | length == 3
      and all(.body.status == "success" and (.body.data.result | length > 0)))' \
    "$work/telemetry.jsonl" >/dev/null
}

signals_arrived() {
  local since=$1 name
  shift
  counters_sampled_after "$since" || return 1
  for name in "$@"; do
    logs_match "$name" || return 1
  done
}

# Queries Grafana until the counters were sampled after a point in time and the trace and logs of the named runs are
# there. The counters are then exact: they hold every run that ended before that point and none that came later.
wait_for_signals() {
  local since=$1 attempt
  shift
  for ((attempt = 1; attempt <= TELEMETRY_ATTEMPTS; attempt++)); do
    query_telemetry "$(source_hashes "$@")" && signals_arrived "$since" "$@" && return 0
    sleep "$TELEMETRY_PAUSE"
  done
  return 1
}

# The restored Collector scrapes the three sources again: each has a sample taken after the restore
# (docs/milestones.md §5.3 DEC-10).
infrastructure_recovers() {
  local restored=$1 attempt
  for ((attempt = 1; attempt <= TELEMETRY_ATTEMPTS; attempt++)); do
    query_telemetry "" && infrastructure_is_fresh "$restored" >/dev/null && return 0
    sleep "$TELEMETRY_PAUSE"
  done
  infrastructure_is_fresh "$restored"
}

now() {
  date +%s.%N
}

# Compares the counters with an earlier reading; $3 is a jq condition on the change, $d.
counters_changed() {
  local before=$1 after=$2 condition=$3
  jq -ne --argjson before "$before" --argjson after "$after" "
    (\$before + \$after | with_entries(.value = (\$after[.key] // 0) - (\$before[.key] // 0) | select(.value != 0))) as \$d
    | $condition" \
    >/dev/null || { echo "      before $before"; echo "      after $after"; return 1; }
}

# The log record of the failed upload names the kind of error, and no record quotes the source or the output
# (observability.md §3.4).
upload_failure_is_logged() {
  jq -se --arg hash "$(source_hash "$1")" '[.[] | select(.kind == "logs" and .hash == $hash) | .body.data.result[]]
    | any(.stream.event == "ipfs.upload" and (.stream.error_kind // "" | length > 0))
      and (tostring | (contains("hello from ft_lgtm") or contains("#include")) | not)' "$work/telemetry.jsonl" >/dev/null
}

# --- Scenarios ---

kubo_stopped() {
  local before down
  step "F17 baseline: counters read through Grafana" wait_for_signals "$(now)" || return 1
  before=$(counters)
  step "F17 inject: Kubo stopped" stop_workload app ipfs ipfs-rpc || return 1
  name_run success kubo_down
  step "F17: the run succeeds without a share link" timed_run_returns kubo_down "$RUN_IS_NOT_SHARED"
  step "F17: an earlier short URL still redirects" short_url_redirects baseline
  step "F17: signals of the run reach Grafana" wait_for_signals "$(now)" kubo_down
  down=$(counters)
  step "F17: counted as a successful execution and one failed upload, no short URL" counters_changed "$before" "$down" \
    '$d == {"executions success": 1, "uploads failure": 1} or $d == {"executions success": 1, "uploads timeout": 1}'
  step "F17 trace: only the ipfs.upload span is marked" trace_matches kubo_down "compilation execution ipfs.upload" \
    ipfs.upload
  step "F17 logs: every span has its log record" logs_match kubo_down
  step "F17 logs: the upload failure is logged without code or output" upload_failure_is_logged kubo_down
  step "F17 restore: Kubo Ready" restore_stopped && step "F17 restore: the gateway answers" ingress_answers \
    ipfs.lgtm.local || return 1
  name_run success kubo_back
  step "F17 restore: a new run is shared" run_returns kubo_back "$RUN_SUCCEEDS"
  step "F17 restore: its directory is on the gateway" gateway_holds_the_run kubo_back
  step "F17 restore: its short URL redirects" short_url_redirects kubo_back
  step "F17 restore: the directory shared before the outage is still there" gateway_holds_the_run baseline
  step "F17 restore: signals of the new run reach Grafana" wait_for_signals "$(now)" kubo_back
  step "F17 restore: counted as a successful execution, upload and short URL" counters_changed "$down" "$(counters)" \
    '$d == {"executions success": 1, "uploads success": 1, "short_urls success": 1}'
  step "F17 restore: Kubo spans of the restarted node join its trace (DI2)" kubo_joins_the_upload kubo_back
}

# Nothing is expected of the telemetry of the outage itself: it may be dropped (observability.md §8).
collector_stopped() {
  local before restored
  step "F18 inject: Collector stopped" stop_workload observability collector collector || return 1
  name_run success collector_down
  name_run compile_error collector_down_error
  step "F18: a run succeeds and is shared" timed_run_returns collector_down "$RUN_SUCCEEDS"
  step "F18: its directory is on the gateway" gateway_holds_the_run collector_down
  step "F18: its short URL redirects" short_url_redirects collector_down
  step "F18: a compile error is reported" timed_run_returns collector_down_error "$RUN_DOES_NOT_COMPILE"
  step "F18: the Collector was stopped throughout" is_stopped observability collector collector
  step "F18 restore: Collector Ready" restore_stopped || return 1
  restored=$(date +%s)
  step "F18 restore: metrics arrive again" wait_for_signals "$(now)" || return 1
  step "F18 restore: the three infrastructure sources are scraped again" infrastructure_recovers "$restored"
  before=$(counters)
  name_run success collector_back
  step "F18 restore: a new run succeeds" run_returns collector_back "$RUN_SUCCEEDS"
  step "F18 restore: signals of the new run reach Grafana" wait_for_signals "$(now)" collector_back
  step "F18 restore: counted as a successful execution, upload and short URL" counters_changed "$before" "$(counters)" \
    '$d == {"executions success": 1, "uploads success": 1, "short_urls success": 1}'
  step "F18 restore: its trace has every stage" trace_matches collector_back "$SUCCESS_STAGES" ""
  step "F18 restore: every span has its log record" logs_match collector_back
  step "F18 restore: Kubo spans join its trace again (DI2)" kubo_joins_the_upload collector_back
}

# The verification runs after the response and never changes it (application.md §8.2, DEC-06). Counting the outage as a
# timeout takes the 180 s bound and is checked by hand (docs/validation.md MS12-M5) and by the backend tests.
verification_peer_stopped() {
  step "verification peer inject: stopped" stop_workload app verification-peer verification-peer-rpc || return 1
  name_run success verifier_down
  step "verification peer down: a run succeeds and is shared" timed_run_returns verifier_down "$RUN_SUCCEEDS"
  step "verification peer down: its short URL redirects" short_url_redirects verifier_down
  step "verification peer restore: Ready" restore_stopped
}

# In this order: the last two replace the backend process, which starts its counters from 0 again.
readonly SCENARIOS=(kubo_stopped collector_stopped verification_peer_stopped kubo_frozen short_url_store_sealed
  mimir_stopped loki_stopped tempo_stopped backend_deleted backend_killed)

nothing_is_injected() {
  [[ -z $stopped$frozen_process$sealed_directory ]]
}

run_scenarios() {
  local scenario failed_before
  for scenario in "$@"; do
    [[ " ${SCENARIOS[*]} " == *" $scenario "* ]] || { step "$scenario is a scenario" false; return; }
  done
  for scenario in "$@"; do
    failed_before=$failures
    "$scenario" || ((failures > failed_before)) || step "$scenario ran" false
    nothing_is_injected || { step "$scenario is restored, so the next scenario can start" false; return; }
  done
}

main() {
  local workload
  for workload in app/{backend,ipfs,verification-peer} observability/{collector,mimir,loki,tempo}; do
    step "$workload has its one replica Ready" has_one_replica "${workload%/*}" "${workload#*/}" || finish
  done
  SEARCH_START=$(date +%s)
  BACKEND_START=$(counter_window_start) || { step "read the backend container start time" false; finish; }
  wait_until_after "$BACKEND_START"
  name_run success baseline
  step "before any failure: a run succeeds" timed_run_returns baseline "$RUN_SUCCEEDS" || finish
  step "before any failure: its directory is on the gateway" gateway_holds_the_run baseline || finish
  run_scenarios "${@:-${SCENARIOS[@]}}"
  finish
}

main "$@"
