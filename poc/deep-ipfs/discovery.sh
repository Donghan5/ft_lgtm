#!/usr/bin/env bash
# MS12 PoC, option 2 (docs/milestones.md §5.4): public DHT provider discovery by the filtered verifier, repeated, and the
# parent-based sampler against Kubo's background traces. Run inside the VM: bash /vagrant/poc/deep-ipfs/discovery.sh [N]
set -uo pipefail
cd "$(dirname "$0")"
NS=poc-deep-ipfs
runs=${1:-10}
out=out/discovery-$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$out"
k() { sudo k3s kubectl -n "$NS" "$@"; }
in_pod() { local pod=$1; shift; k exec "deploy/$pod" -- "$@"; }
log() { printf '%s %s\n' "$(date -u +%T)" "$*" | tee -a "$out/run.log"; }
now() { date +%s.%N; }
hex() { head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'; }

SAMPLER=parentbased_always_off envsubst '${SAMPLER}' <base.yaml | sudo k3s kubectl apply -f - >/dev/null
for d in tempo collector source verifier-filtered; do
  k rollout status "deploy/$d" --timeout=240s >/dev/null || { log "rollout $d failed"; exit 1; }
done
k scale deploy/verifier-open --replicas=0 >/dev/null
for d in source verifier-filtered; do
  for _ in $(seq 60); do
    [[ $(in_pod "$d" ipfs swarm peers 2>/dev/null | wc -l) -ge 8 ]] && break
    sleep 5
  done
done
source_id=$(in_pod source ipfs id -f '<id>')
started=$(date +%s)
log "source $source_id; sampler parentbased_always_off; $runs runs"

for i in $(seq "$runs"); do
  cid=$(in_pod source sh -c 'head -c 300000 /dev/urandom >/tmp/c && ipfs add -Q --pin=true --cid-version=1 /tmp/c')
  connected=0 samples=0 found=no
  t0=$(now)
  while (($(echo "$(now) - $t0 < 300" | bc))); do
    in_pod verifier-filtered ipfs swarm peers 2>/dev/null | grep -qF "$source_id" && connected=$((connected + 1))
    samples=$((samples + 1))
    if in_pod verifier-filtered ipfs --timeout=5s routing findprovs --num-providers=1 "$cid" 2>/dev/null |
      grep -qF "$source_id"; then
      found=yes
      break
    fi
  done
  printf '%s\t%s\t%s\t%s\t%s\n' "$i" "$cid" "$found" "$(echo "$(now) - $t0" | bc)" "$connected/$samples" >>"$out/discovery.tsv"
  log "run $i: found $found after $(echo "$(now) - $t0" | bc) s; samples with the source connected before: $connected/$samples"
done

trace=$(hex 16)
parent=$(hex 8)
in_pod source sh -c "printf -- '--B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"p\"\r\n\r\n$(hex 16)\r\n--B--\r\n' \
  >/tmp/body && wget -q -O- --header 'traceparent: 00-$trace-$parent-01' \
  --header 'Content-Type: multipart/form-data; boundary=B' --post-file /tmp/body \
  'http://127.0.0.1:5001/api/v0/add?pin=true&cid-version=1'" >"$out/add.json"
sleep 20
tempo() { sudo k3s kubectl get --raw "/api/v1/namespaces/$NS/services/tempo:3200/proxy$1"; }
tempo "/api/traces/$trace" >"$out/trace-add.json" 2>&1
tempo "/api/search?limit=1000&start=$started&end=$(date +%s)&q=$(jq -rn '"{resource.service.name=\"Kubo\"}" | @uri')" \
  >"$out/search.json" 2>&1
log "sampled add trace: $(jq '[.batches[]?.scopeSpans[]?.spans[]?] | length' "$out/trace-add.json") spans; \
Kubo traces in Tempo since start: $(jq '.traces | length' "$out/search.json") over $(($(date +%s) - started)) s"
log "done: $out"
