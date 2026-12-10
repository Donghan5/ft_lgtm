#!/bin/bash
set -euo pipefail

POC_DIR=$(cd "$(dirname "$0")" && pwd)
readonly POC_DIR
readonly TOOL_DIR=$HOME/ipfs-poc
readonly IPFS=$TOOL_DIR/kubo/ipfs
export IPFS_PATH=$TOOL_DIR/repo
readonly LOG=$POC_DIR/logs/browser.log
readonly START_LIMIT=60
readonly PUBLIC_LIMIT=120

ensure_daemon() {
  local deadline=$((SECONDS + START_LIMIT))
  [[ -x $IPFS ]] || "$POC_DIR/setup.sh"
  if ! pgrep -x ipfs >/dev/null; then
    setsid "$IPFS" daemon >>"$TOOL_DIR/daemon.log" 2>&1 </dev/null &
  fi
  until curl -fsS -o /dev/null http://127.0.0.1:5001/debug/metrics/prometheus 2>/dev/null; do
    if ((SECONDS >= deadline)); then
      echo "Kubo did not start in $START_LIMIT s, see $TOOL_DIR/daemon.log" >&2
      return 1
    fi
    sleep 1
  done
}

publish() {
  local directory
  directory=$(mktemp -d)
  printf '#include <stdio.h>\n\nint main(void)\n{\n\tputs("hello %s");\n}\n' "$1" >"$directory/main.c"
  printf 'hello %s\n' "$1" >"$directory/output.txt"
  "$IPFS" add --quieter --recursive --cid-version=1 "$directory"
  rm -r "$directory"
}

check_pinata() {
  local cid=$1 expected=$2 began=$SECONDS body
  while ((SECONDS - began < PUBLIC_LIMIT)); do
    body=$(curl -fsSL --max-time 30 "https://gateway.pinata.cloud/ipfs/$cid/output.txt" 2>/dev/null) || body=
    if [[ $body == "$expected" ]]; then
      echo "ok after $((SECONDS - began)) s"
      return
    fi
    sleep 5
  done
  echo "not reachable in $PUBLIC_LIMIT s"
}

main() {
  local nonce cid
  ensure_daemon
  nonce=$(od -An -N8 -tx8 /dev/urandom | tr -d ' ')
  cid=$(publish "$nonce")
  mkdir -p "$POC_DIR/logs"
  {
    echo "== $(date -Is)"
    echo "link:     https://ipfs.io/ipfs/$cid/"
    echo "expected: main.c and output.txt; output.txt says \"hello $nonce\""
    echo "pinata:   $(check_pinata "$cid" "hello $nonce")"
    echo "peers:    $("$IPFS" swarm peers | wc -l)"
    echo
  } | tee -a "$LOG"
}

main
