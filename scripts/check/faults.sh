#!/bin/bash
# Sourced by scripts/check-failures.sh: infrastructure faults beyond a stopped workload. Data on the volumes is never
# written; a fault is a signal, a directory mode or a deleted backend pod, and undo_faults reverses the first two.

readonly WORKSPACE_USER=10050
readonly TERMINATION_GRACE=45
readonly EXECUTION_IS_LIMITED='.outcome == "runtime_error" and .run.limit == "time"'
readonly RUN_HAS_NO_SHORT_URL='.outcome == "partial_success" and .warning == "short_url_unavailable"
  and (.share.cid | length > 0) and (.share | has("short_url") | not) and .run.stdout == "hello from ft_lgtm\n"'

frozen_process=
sealed_directory=
sealed_mode=
inflight=

undo_faults() {
  local status=0
  if [[ -n $frozen_process ]]; then
    sudo kill -CONT "$frozen_process" && frozen_process= ||
      { status=1; echo "NOT RESTORED: run 'sudo kill -CONT $frozen_process' in the VM" >&2; }
  fi
  if [[ -n $sealed_directory ]]; then
    sudo chmod "$sealed_mode" "$sealed_directory" && sealed_directory= ||
      { status=1; echo "NOT RESTORED: run 'sudo chmod $sealed_mode $sealed_directory' in the VM" >&2; }
  fi
  return "$status"
}

# --- Pods, containers and their processes on the VM ---

running_pod() {
  kube -n app get pod -l "app=$1" --field-selector=status.phase=Running -o json |
    jq -er '[.items[] | select(.metadata.deletionTimestamp == null)] | first | .metadata.name // empty'
}

pod_field() {
  kube -n app get pod "$1" -o jsonpath="$2"
}

# The first process of the pod's only container. A container that is not running has PID 0, which kill takes for its own
# process group.
container_process() {
  local id pid
  id=$(pod_field "$1" '{.status.containerStatuses[0].containerID}') || return 1
  pid=$(sudo k3s crictl inspect -o go-template --template '{{.info.pid}}' "${id#containerd://}") || return 1
  [[ $pid =~ ^[0-9]+$ ]] && ((pid > 1)) && echo "$pid"
}

backend_restarts() {
  pod_field "$1" '{.status.containerStatuses[0].restartCount}'
}

workspaces_of() {
  local uid
  uid=$(pod_field "$1" '{.metadata.uid}') || return 1
  sudo find "/var/lib/kubelet/pods/$uid/volumes/kubernetes.io~empty-dir/tmp/workspaces" -mindepth 1 -maxdepth 1
}

# Waits up to $1 seconds for a command to succeed.
eventually() {
  local deadline=$((SECONDS + $1))
  shift
  until "$@" >/dev/null 2>&1; do
    ((SECONDS < deadline)) || { "$@"; return; }
    sleep 1
  done
}

# --- A run that is in progress when the fault comes ---

# The time limit fixture keeps its slot, workspace and child process for 5 s.
start_long_run() {
  local name=$1 pod=$2
  name_run time "$name"
  post_source "$name" >"$work/$name.log" 2>&1 &
  inflight=$!
  eventually 15 execution_in_progress "$pod"
}

# A workspace that already holds the compiled module.
execution_in_progress() {
  local workspaces
  workspaces=$(workspaces_of "$1") && [[ -n $workspaces ]] && sudo find "$workspaces" -name '*.wasm' | grep -q .
}

long_run_ends_as() {
  local name=$1 expected=$2
  wait "$inflight" || { sed 's/^/      /' "$work/$name.log"; return 1; }
  jq -e "$expected" "$work/$name.json" >/dev/null || { jq -c . "$work/$name.json"; return 1; }
}

long_run_is_lost() {
  ! wait "$inflight"
}

# --- I3: Kubo accepts connections and never answers ---

freeze_kubo() {
  local pod first
  pod=$(running_pod ipfs) && first=$(container_process "$pod") || return 1
  frozen_process=$(pgrep -P "$first" -x ipfs) || return 1
  sudo kill -STOP "$frozen_process"
}

kubo_frozen() {
  local before
  step "I3 baseline: counters read through Grafana" wait_for_signals "$(now)" || return 1
  before=$(counters)
  name_run success kubo_frozen
  step "I3 inject: Kubo frozen" freeze_kubo || return 1
  step "I3: the run succeeds without a share link" timed_run_returns kubo_frozen "$RUN_IS_NOT_SHARED"
  step "I3 restore: Kubo resumed" undo_faults || return 1
  step "I3 restore: the gateway answers" ingress_answers ipfs.lgtm.local
  step "I3: signals of the run reach Grafana" wait_for_signals "$(now)" kubo_frozen
  step "I3: counted as a successful execution and one upload timeout" counters_changed "$before" "$(counters)" \
    '$d == {"executions success": 1, "uploads timeout": 1}'
  step "I3 trace: only the ipfs.upload span is marked" trace_matches kubo_frozen "compilation execution ipfs.upload" \
    ipfs.upload
  name_run success kubo_resumed
  step "I3 restore: a new run is shared" run_returns kubo_resumed "$RUN_SUCCEEDS"
  step "I3 restore: its directory is on the gateway" gateway_holds_the_run kubo_resumed
}

# --- I4: the short URL store refuses writes ---

# SQLite creates its rollback journal next to the database, so a write fails while the mapping file stays untouched.
seal_short_url_store() {
  local volume directory
  volume=$(kube -n app get pvc short-urls -o jsonpath='{.spec.volumeName}') || return 1
  directory=$(kube get pv "$volume" -o json | jq -er '.spec.hostPath.path // .spec.local.path') || return 1
  sealed_mode=$(sudo stat -c %a "$directory") || return 1
  sealed_directory=$directory
  sudo chmod 0555 "$directory"
}

backend_is_unchanged() {
  [[ $(running_pod backend) == "$1" && $(backend_restarts "$1") == "$2" ]]
}

short_url_store_sealed() {
  local before pod restarts
  pod=$(running_pod backend) && restarts=$(backend_restarts "$pod") || return 1
  step "I4 baseline: counters read through Grafana" wait_for_signals "$(now)" || return 1
  before=$(counters)
  name_run success store_sealed
  step "I4 inject: the short URL volume refuses new files" seal_short_url_store || return 1
  step "I4: the run is shared by CID only" timed_run_returns store_sealed "$RUN_HAS_NO_SHORT_URL"
  step "I4: its directory is on the gateway" gateway_holds_the_run store_sealed
  step "I4: an earlier short URL still redirects" short_url_redirects baseline
  step "I4 restore: the volume accepts files" undo_faults || return 1
  step "I4: signals of the run reach Grafana" wait_for_signals "$(now)" store_sealed
  step "I4: counted as a successful execution and upload, one short URL error" counters_changed "$before" \
    "$(counters)" '$d == {"executions success": 1, "uploads success": 1, "short_urls error": 1}'
  step "I4 trace: only the short_url.generation span is marked" trace_matches store_sealed "$SUCCESS_STAGES" \
    short_url.generation
  name_run success store_back
  step "I4 restore: a new run gets a short URL" run_returns store_back "$RUN_SUCCEEDS"
  step "I4 restore: it redirects" short_url_redirects store_back
  step "I4: the backend did not restart" backend_is_unchanged "$pod" "$restarts"
}

# --- I5: one telemetry store stopped, the other two keep receiving ---

# Without Tempo a run's trace ID is unknown, so its logs are found by source.hash.
run_is_logged() {
  jq -se --arg hash "$(source_hash "$1")" '[.[] | select((.kind == "source_logs" or .kind == "logs") and .hash == $hash)
    | .body.data.result[]?.stream.event] | contains(["compilation", "execution", "ipfs.upload", "short_url.generation"])' \
    "$work/telemetry.jsonl" >/dev/null
}

other_signals_arrived() {
  local down=$1 since=$2 name=$3
  [[ $down == mimir ]] || counters_sampled_after "$since" || return 1
  [[ $down == tempo ]] || trace_matches "$name" "$SUCCESS_STAGES" "" || return 1
  [[ $down == loki ]] || run_is_logged "$name"
}

wait_for_other_signals() {
  local down=$1 since=$2 name=$3 attempt
  for ((attempt = 1; attempt <= TELEMETRY_ATTEMPTS; attempt++)); do
    UNAVAILABLE_SOURCE=$down query_telemetry "$(source_hash "$name")" && other_signals_arrived "$@" && return 0
    sleep "$TELEMETRY_PAUSE"
  done
  return 1
}

telemetry_store_stopped() {
  local store=$1 before
  step "I5 $store baseline: counters read through Grafana" wait_for_signals "$(now)" || return 1
  before=$(counters)
  step "I5 $store inject: stopped" stop_workload observability "$store" "$store" || return 1
  name_run success "${store}_down"
  step "I5 $store: a run succeeds and is shared" timed_run_returns "${store}_down" "$RUN_SUCCEEDS"
  step "I5 $store: its short URL redirects" short_url_redirects "${store}_down"
  step "I5 $store: the other two signals of the run arrive" wait_for_other_signals "$store" "$(now)" "${store}_down"
  [[ $store == mimir ]] || step "I5 $store: the run is counted during the outage" counters_changed "$before" \
    "$(counters)" '$d == {"executions success": 1, "uploads success": 1, "short_urls success": 1}'
  step "I5 $store: stopped throughout" is_stopped observability "$store" "$store"
  step "I5 $store restore: Ready" restore_stopped || return 1
  name_run success "${store}_back"
  step "I5 $store restore: a new run succeeds" run_returns "${store}_back" "$RUN_SUCCEEDS"
  step "I5 $store restore: its signals reach Grafana" wait_for_signals "$(now)" "${store}_back"
  step "I5 $store restore: both runs are counted" counters_changed "$before" "$(counters)" \
    '$d == {"executions success": 2, "uploads success": 2, "short_urls success": 2}'
}

mimir_stopped() { telemetry_store_stopped mimir; }
loki_stopped() { telemetry_store_stopped loki; }
tempo_stopped() { telemetry_store_stopped tempo; }

# --- I1, I2: the backend ends while a run is in progress ---

# The counters of a new backend process start from 0.
backend_serves_again() {
  local label=$1 name=$2
  step "$label restore: backend Ready" workload_is_ready app backend || return 1
  step "$label restore: an earlier short URL redirects" eventually "$INGRESS_WAIT" short_url_redirects baseline
  BACKEND_START=$(counter_window_start) || { step "read the backend container start time" false; return 1; }
  wait_until_after "$BACKEND_START"
  name_run success "$name"
  step "$label restore: a new run succeeds" run_returns "$name" "$RUN_SUCCEEDS"
}

pod_ends_in_time() {
  local started=$SECONDS
  kube -n app delete pod "$1" --timeout=90s >/dev/null || return 1
  echo "      $1 ended after $((SECONDS - started)) s"
  ((SECONDS - started < TERMINATION_GRACE))
}

backend_deleted() {
  local pod
  pod=$(running_pod backend) || return 1
  step "I2: a run is in progress" start_long_run deleted_inflight "$pod" || return 1
  step "I2 inject: the backend pod ends within its grace period" pod_ends_in_time "$pod"
  step "I2: the run in progress is answered" long_run_ends_as deleted_inflight "$EXECUTION_IS_LIMITED"
  backend_serves_again I2 backend_replaced
}

kill_backend() {
  local first
  first=$(container_process "$1") && sudo kill -KILL "$first"
}

backend_restarted_once() {
  (($(backend_restarts "$1") == $2 + 1))
}

no_workspaces() {
  local left
  left=$(workspaces_of "$1") || return 1
  [[ -z $left ]] || { sed 's/^/      left: /' <<<"$left"; return 1; }
}

# The pause process of the pod runs under the same user.
only_the_backend_runs() {
  local processes
  processes=$(pgrep -a -u "$WORKSPACE_USER" | grep -v ' /pause$')
  [[ $(wc -l <<<"$processes") == 1 && $processes == *" /usr/local/bin/backend" ]] ||
    { sed 's/^/      /' <<<"$processes"; return 1; }
}

restart_panel_shows() {
  local pod=$1 restarts=$2 index
  index=$(jq -e '[.panels[].targets[].expr | contains("kube_pod_container_status_restarts_total")] | index(true)' \
    "$INFRASTRUCTURE_DASHBOARD") || return 1
  query_telemetry "" && jq -se --arg pod "$pod" --argjson restarts "$restarts" --argjson index "$index" \
    '[.[] | select(.kind == "panel_query" and .index == $index)
    | .body.data.result[]? | select(.metric.pod == $pod and .metric.container == "backend")
    | .value[1] | tonumber] | index($restarts) != null' "$work/telemetry.jsonl" >/dev/null
}

backend_killed() {
  local pod restarts
  pod=$(running_pod backend) && restarts=$(backend_restarts "$pod") || return 1
  step "I1: a run is in progress" start_long_run killed_inflight "$pod" || return 1
  step "I1 inject: backend killed" kill_backend "$pod" || return 1
  step "I1: the run in progress is lost" long_run_is_lost
  step "I1: the container restarts in the same pod" eventually 60 backend_restarted_once "$pod" "$restarts" || return 1
  backend_serves_again I1 backend_restarted || return 1
  step "I1: no compiler or guest process is left" only_the_backend_runs
  step "I1: no workspace is left" no_workspaces "$pod"
  step "I1: the restart panel shows it" eventually 90 restart_panel_shows "$pod" $((restarts + 1))
}
