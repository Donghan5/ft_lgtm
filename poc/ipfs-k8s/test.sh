#!/bin/bash
set -uo pipefail

readonly NAMESPACE=ipfs-poc
readonly ADDRESS=192.168.56.10
readonly PUBLIC_GATEWAY=ipfs.orbitor.dev
readonly PUBLIC_LIMIT=${PUBLIC_LIMIT:-120}
failures=0

kube() {
  sudo k3s kubectl -n "$NAMESPACE" "$@"
}

report() {
  local name=$1 expected=$2 actual=$3
  if [[ $actual == "$expected" ]]; then
    echo "PASS  $name"
  else
    failures=$((failures + 1))
    echo "FAIL  $name: expected [$expected], got [$actual]"
  fi
}

in_pod() {
  local pod=$1
  shift
  kube exec "$pod" -- curl -sS --max-time 10 "$@" 2>/dev/null
}

from_browser() {
  curl -sS --max-time 20 --resolve "ipfs.lgtm.local:80:$ADDRESS" "http://ipfs.lgtm.local$1" 2>/dev/null
}

browser_status() {
  curl -sS --max-time 20 --resolve "ipfs.lgtm.local:80:$ADDRESS" -o /dev/null -w '%{http_code}' "http://ipfs.lgtm.local$1"
}

upload() {
  kube exec backend -- sh -c '
    printf "#include <stdio.h>\n\nint main(void)\n{\n\tputs(\"hello $1\");\n}\n" >/tmp/main.c
    printf "hello $1\n" >/tmp/output.txt
    curl -sS --max-time 30 \
      -F "file=@/tmp/main.c;filename=run%2Fmain.c" -F "file=@/tmp/output.txt;filename=run%2Foutput.txt" \
      "http://ipfs-rpc:5001/api/v0/add?pin=true&cid-version=1"' sh "$1" |
    sed -n 's/.*"Name":"run","Hash":"\([^"]*\)".*/\1/p'
}

check_local() {
  local cid=$1 nonce=$2 listing
  listing=$(from_browser "/ipfs/$cid/")
  report "ipfs.lgtm.local lists main.c" 1 "$(grep -q 'main\.c' <<<"$listing" && echo 1)"
  report "ipfs.lgtm.local lists output.txt" 1 "$(grep -q 'output\.txt' <<<"$listing" && echo 1)"
  report "output.txt content matches" "hello $nonce" "$(from_browser "/ipfs/$cid/output.txt")"
}

check_isolation() {
  report "RPC not served on ipfs.lgtm.local" 404 "$(browser_status /api/v0/id)"
  report "other pod cannot reach RPC" 000 "$(in_pod stranger -o /dev/null -w '%{http_code}' -X POST http://ipfs-rpc:5001/api/v0/id)"
  report "other pod cannot reach gateway" 000 "$(in_pod stranger -o /dev/null -w '%{http_code}' http://ipfs-gateway:8080/)"
  report "kubo runs as non-root" 1000 "$(kube exec deploy/ipfs -- id -u)"
  report "root filesystem is read-only" blocked "$(kube exec deploy/ipfs -- sh -c 'touch /probe 2>/dev/null && echo written || echo blocked')"
}

check_restart() {
  kube delete pod -l app=ipfs --wait=true >/dev/null
  kube rollout status deploy/ipfs --timeout=120s >/dev/null
  for _ in {1..30}; do
    [[ $(browser_status "/ipfs/$1/output.txt") == 200 ]] && break
    sleep 1
  done
  report "content survives pod restart" "hello $2" "$(from_browser "/ipfs/$1/output.txt")"
}

check_public() {
  local nonce cid began actual=
  nonce=$(new_nonce)
  cid=$(upload "$nonce")
  began=$SECONDS
  while ((SECONDS - began < PUBLIC_LIMIT)) && [[ $actual != "hello $nonce" ]]; do
    actual=$(curl -fsSL --max-time 40 "https://$PUBLIC_GATEWAY/ipfs/$cid/output.txt" 2>/dev/null)
    sleep 1
  done
  report "new file opens on $PUBLIC_GATEWAY after $1 (waited $((SECONDS - began)) s)" "hello $nonce" "$actual"
  echo "INFO  open on another device: https://$PUBLIC_GATEWAY/ipfs/$cid/"
}

new_nonce() {
  od -An -N8 -tx8 /dev/urandom | tr -d ' '
}

main() {
  local nonce cid
  nonce=$(new_nonce)
  echo "== $(date -Is)"
  cid=$(upload "$nonce")
  [[ -n $cid ]] || { echo "FAIL  upload through RPC"; exit 1; }
  echo "PASS  upload through RPC: http://ipfs.lgtm.local/ipfs/$cid/"
  check_local "$cid" "$nonce"
  check_isolation
  check_restart "$cid" "$nonce"
  check_public "pod restart"
  "$(dirname "$0")/wait_relay.sh"
  check_public "relay ready"
  echo "failures: $failures"
  ((failures == 0))
}

main
