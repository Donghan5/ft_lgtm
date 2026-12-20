#!/usr/bin/env bash
# MS12 PoC DI1–DI5 on the development VM (docs/milestones.md §5.4). Run inside the VM: bash /vagrant/poc/deep-ipfs/run.sh
# Raw output goes to poc/deep-ipfs/out/ (not in Git); the observations go to docs/poc/deep-ipfs.md.
set -uo pipefail
cd "$(dirname "$0")"
NS=poc-deep-ipfs
out=out/$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$out"
k() { sudo k3s kubectl -n "$NS" "$@"; }
in_pod() { local pod=$1; shift; k exec "deploy/$pod" -- "$@"; }
log() { printf '%s %s\n' "$(date -u +%T)" "$*" | tee -a "$out/run.log"; }
now() { date +%s.%N; }
hex() { head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'; }

sudo k3s kubectl apply -f <(SAMPLER=always_on envsubst '${SAMPLER}' <base.yaml) >/dev/null
for d in tempo collector source verifier-open verifier-filtered; do
  k rollout status "deploy/$d" --timeout=240s >/dev/null || { log "rollout $d failed"; exit 1; }
done

for d in source verifier-open verifier-filtered; do
  for _ in $(seq 60); do
    [[ $(in_pod "$d" ipfs swarm peers 2>/dev/null | wc -l) -ge 8 ]] && break
    sleep 5
  done
  in_pod "$d" ipfs id >"$out/id-$d.json"
  log "$d: $(jq -r .ID "$out/id-$d.json"), $(in_pod "$d" ipfs swarm peers | wc -l) peers"
done
source_id=$(jq -r .ID "$out/id-source.json")

# DI4, DI5: a fresh CID per verifier; the peer lists of both sides are sampled every second during the measurement.
sample_peers() {
  local v=$1 file=$2
  while :; do
    printf '%s verifier %s\n' "$(now)" "$(in_pod "$v" ipfs swarm peers 2>/dev/null | grep -F "$source_id" | tr '\n' ' ')"
    sleep 1
  done >>"$file"
}

measure() {
  local v=$1 cid t0 t1 t2 found="" bytes verifier_id sampler
  verifier_id=$(jq -r .ID "$out/id-$v.json")
  cid=$(in_pod source sh -c 'head -c 300000 /dev/urandom >/tmp/c && ipfs add -Q --pin=true --cid-version=1 /tmp/c')
  log "$v: cid $cid; source connected before: $(in_pod "$v" ipfs swarm peers | grep -cF "$source_id")"
  sample_peers "$v" "$out/peers-$v.txt" &
  sampler=$!
  t0=$(now)
  for _ in $(seq 30); do
    in_pod "$v" ipfs --timeout=10s routing findprovs --num-providers=1 "$cid" >>"$out/providers-$v.txt" 2>&1
    grep -qF "$source_id" "$out/providers-$v.txt" && { found=yes; break; }
  done
  t1=$(now)
  log "$v: source found as provider: ${found:-no} after $(echo "$t1 - $t0" | bc) s"
  bytes=$(in_pod "$v" sh -c "ipfs --timeout=30s cat $cid 2>/tmp/err | wc -c; cat /tmp/err >&2" 2>>"$out/cat-$v.err")
  t2=$(now)
  kill "$sampler"
  log "$v: retrieved $bytes of 300000 bytes in $(echo "$t2 - $t1" | bc) s"
  log "$v: samples with the source connected: $(grep -c '/p2p/\|/ip' "$out/peers-$v.txt") of $(wc -l <"$out/peers-$v.txt")"
  in_pod source ipfs swarm peers | grep -F "$verifier_id" >"$out/source-sees-$v.txt"
  log "$v: source lists the verifier after: $(wc -l <"$out/source-sees-$v.txt")"
  echo "$cid" >"$out/cid-$v"
}

measure verifier-filtered
measure verifier-open

# Control: the open verifier dials the source's pod address, then retrieves a fresh CID over that direct connection.
source_ip=$(k get pod -l role=source -o jsonpath='{.items[0].status.podIP}')
in_pod verifier-open ipfs swarm connect "/ip4/$source_ip/tcp/4001/p2p/$source_id" >>"$out/direct.txt" 2>&1
direct_cid=$(in_pod source sh -c 'head -c 300000 /dev/urandom >/tmp/c && ipfs add -Q --pin=true --cid-version=1 /tmp/c')
t0=$(now)
bytes=$(in_pod verifier-open sh -c "ipfs --timeout=30s cat $direct_cid | wc -c" 2>>"$out/direct.txt")
log "direct control: retrieved $bytes of 300000 bytes in $(echo "$(now) - $t0" | bc) s; connection: $(in_pod verifier-open \
  ipfs swarm peers | grep -F "$source_id" | tr '\n' ' ')"

# DI1–DI3: RPC calls carrying a known traceparent; Tempo is read through the API server proxy.
rpc() {
  local pod=$1 trace=$2 path=$3 body=${4:-} post="--post-data ''"
  [[ -z $body ]] || post="--header 'Content-Type: multipart/form-data; boundary=B' --post-file /tmp/body"
  in_pod "$pod" sh -c "printf '%b' '$body' >/tmp/body && wget -q -O- --header 'traceparent: 00-$trace-01' \
    $post 'http://127.0.0.1:5001/api/v0/$path'"
}
add_trace=$(hex 16)
add_parent=$(hex 8)
part='--B\r\nContent-Disposition: form-data; name="file"; filename="poc.txt"\r\nContent-Type: application/octet-stream\r\n\r\n'
rpc source "$add_trace-$add_parent" 'add?pin=true&cid-version=1' "$part$(hex 32)\r\n--B--\r\n" >"$out/add.json"
add_cid=$(jq -r .Hash "$out/add.json")
log "add: trace $add_trace parent $add_parent cid $add_cid"

find_trace=$(hex 16)
rpc verifier-open "$find_trace-$(hex 8)" "routing/findprovs?arg=$add_cid&num-providers=1&timeout=30s" >"$out/findprovs.json"
cat_trace=$(hex 16)
rpc verifier-open "$cat_trace-$(hex 8)" "cat?arg=$add_cid&timeout=30s" >"$out/cat.out"
log "findprovs trace $find_trace; cat trace $cat_trace ($(wc -c <"$out/cat.out") bytes)"

sleep 20
tempo() { sudo k3s kubectl get --raw "/api/v1/namespaces/$NS/services/tempo:3200/proxy$1"; }
for t in add:$add_trace findprovs:$find_trace cat:$cat_trace; do
  tempo "/api/traces/${t#*:}" >"$out/trace-${t%%:*}.json" 2>&1
done
# Kubo sets service.name itself (OTEL_SERVICE_NAME is not applied), so every peer reports as "Kubo".
tempo "/api/search?limit=1000&start=$(($(date +%s) - 3600))&end=$(date +%s)&q=$(jq -rn \
  '"{resource.service.name=\"Kubo\"}" | @uri')" >"$out/search.json" 2>&1
mkdir -p "$out/all"
for id in $(jq -r '.traces[]?.traceID' "$out/search.json"); do
  tempo "/api/traces/$id" >"$out/all/$id.json" 2>/dev/null
done
log "Kubo traces in Tempo: $(jq '.traces | length' "$out/search.json")"
k top pods >"$out/top.txt" 2>&1
log "done: $out"
