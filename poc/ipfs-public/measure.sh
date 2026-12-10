#!/bin/bash
set -euo pipefail

readonly IPFS=$HOME/ipfs-poc/kubo/ipfs
export IPFS_PATH=$HOME/ipfs-poc/repo
readonly LIMIT=${LIMIT:-300}
readonly REQUEST_TIMEOUT=60
readonly RETRY_DELAY=5
readonly GATEWAYS=(https://gateway.pinata.cloud https://ipfs.filebase.io https://w3s.link https://nftstorage.link https://4everland.io)

publish() {
  local directory
  directory=$(mktemp -d)
  printf '#include <stdio.h>\n\nint main(void)\n{\n\tputs("hello %s");\n}\n' "$1" >"$directory/main.c"
  printf 'hello %s\n' "$1" >"$directory/output.txt"
  "$IPFS" add --quieter --recursive --cid-version=1 "$directory"
}

elapsed() {
  awk "BEGIN{printf \"%.1f\", $EPOCHREALTIME-$1}"
}

wait_for_provider() {
  local cid=$1 began=$2 peer
  peer=$("$IPFS" id -f '<id>')
  while (($(printf '%.0f' "$(elapsed "$began")") < LIMIT)); do
    if curl -fsS --max-time 20 "https://delegated-ipfs.dev/routing/v1/providers/$cid" 2>/dev/null | grep -qF "$peer"; then
      echo "provider record found after $(elapsed "$began") s"
      return
    fi
    sleep "$RETRY_DELAY"
  done
  echo "provider record not found in $LIMIT s"
}

wait_for_gateway() {
  local gateway=$1 cid=$2 expected=$3 began=$4 code=- attempts=0 body
  body=$(mktemp)
  while (($(printf '%.0f' "$(elapsed "$began")") < LIMIT)); do
    attempts=$((attempts + 1))
    code=$(curl -sSL -o "$body" -w '%{http_code}' --max-time "$REQUEST_TIMEOUT" "$gateway/ipfs/$cid/output.txt" 2>/dev/null) || code="$code(timeout)"
    if [[ $code == 200 && $(<"$body") == "$expected" ]]; then
      code=$(curl -sSL -o "$body" -w '%{http_code}' --max-time "$REQUEST_TIMEOUT" "$gateway/ipfs/$cid/" 2>/dev/null) || true
      echo "$gateway file ok after $(elapsed "$began") s, attempts=$attempts, listing=$code main.c=$(grep -c 'main\.c' "$body")"
      return
    fi
    if [[ $code == 4[0-2]? && $code != 404 ]]; then
      break
    fi
    sleep "$RETRY_DELAY"
  done
  echo "$gateway FAILED in $(elapsed "$began") s, attempts=$attempts, last=$code"
}

main() {
  local nonce cid began gateway
  nonce=$(od -An -N8 -tx8 /dev/urandom | tr -d ' ')
  began=$EPOCHREALTIME
  cid=$(publish "$nonce")
  echo "cid $cid added in $(elapsed "$began") s"
  wait_for_provider "$cid" "$began" &
  for gateway in "${GATEWAYS[@]}"; do
    wait_for_gateway "$gateway" "$cid" "hello $nonce" "$began" &
  done
  wait
}

main
