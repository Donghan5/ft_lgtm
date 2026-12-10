#!/bin/bash
set -uo pipefail

readonly LIMIT=${RELAY_LIMIT:-120}
deadline=$((SECONDS + LIMIT))

until sudo k3s kubectl -n ipfs-poc exec deploy/ipfs -- ipfs id -f '<addrs>' 2>/dev/null | grep -q p2p-circuit; do
  if ((SECONDS >= deadline)); then
    echo "WARN  no relay address after $LIMIT s; public gateways may not reach this node" >&2
    exit 0
  fi
  sleep 2
done
echo "relay ready after $((SECONDS)) s"
