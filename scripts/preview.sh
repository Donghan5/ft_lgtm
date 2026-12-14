#!/bin/bash
# Temporary browser preview of the frontend and backend images until MS7 deploys them behind lgtm.local.
#   scripts/preview.sh start: build both images and serve them on http://192.168.56.10:18080
#   scripts/preview.sh stop:  remove the containers, the images and the Docker build storage
# The backend uploads to the Kubo RPC Service of PREVIEW_KUBO_NAMESPACE (default ipfs-poc, the PoC node).
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/gate.sh

readonly FRONTEND=lgtm-preview-frontend
readonly BACKEND=lgtm-preview-backend
readonly PREVIEW_URL=http://192.168.56.10:18080
readonly BACKEND_ADDRESS=127.0.0.1:18081
readonly KUBO_NAMESPACE=${PREVIEW_KUBO_NAMESPACE:-ipfs-poc}
# K1 for docker run. The tmpfs sizes bound the preview only; the cluster workspace sizeLimit is still D
# (infrastructure.md §5).
readonly HARDENING=(--read-only --cap-drop=ALL --security-opt=no-new-privileges:true)
readonly BACKEND_TMPFS=/tmp:mode=1777,size=512m
readonly FRONTEND_TMPFS=/tmp:mode=1777,size=16m

kubo_rpc_url() {
  local address
  address=$(sudo k3s kubectl -n "$KUBO_NAMESPACE" get service ipfs-rpc -o jsonpath='{.spec.clusterIP}')
  [[ -n $address ]] || { echo "no ipfs-rpc Service in namespace $KUBO_NAMESPACE" >&2; return 1; }
  echo "http://$address:5001"
}

# Succeeds once the URL answers with any HTTP status; fails after 30 s.
wait_until_answering() {
  curl --silent --output /dev/null --max-time 2 --retry 30 --retry-delay 1 --retry-connrefused "$1"
}

run_containers() {
  local rpc_url=$1
  sudo docker run --detach --rm --name "$BACKEND" --network host "${HARDENING[@]}" --user 10050:10050 \
    --tmpfs "$BACKEND_TMPFS" --env LGTM_LISTEN_ADDRESS="$BACKEND_ADDRESS" \
    --env LGTM_WORKSPACE_ROOT=/tmp/workspaces --env LGTM_IPFS_RPC_URL="$rpc_url" "$BACKEND" >/dev/null
  sudo docker run --detach --rm --name "$FRONTEND" --network host "${HARDENING[@]}" --user 101:101 \
    --tmpfs "$FRONTEND_TMPFS" --volume "$PWD/scripts/preview/nginx.conf:/etc/nginx/nginx.conf:ro" \
    "$FRONTEND" >/dev/null
  wait_until_answering "http://$BACKEND_ADDRESS/" && wait_until_answering "$PREVIEW_URL/" &&
    is_running "$BACKEND" && is_running "$FRONTEND"
}

# A container whose server could not bind its port exits; --rm then removes it.
is_running() {
  [[ $(sudo docker container inspect --format '{{.State.Running}}' "$1" 2>/dev/null) == true ]]
}

start() {
  local rpc_url
  rpc_url=$(kubo_rpc_url)
  stop_containers
  sudo docker build --quiet --tag "$FRONTEND" frontend >/dev/null
  sudo docker build --quiet --tag "$BACKEND" backend >/dev/null
  if ! run_containers "$rpc_url"; then
    echo "preview did not start; removing its containers" >&2
    stop_containers
    return 1
  fi
  echo "Preview: $PREVIEW_URL (stop with make preview-stop)"
}

stop_containers() {
  local name running
  for name in "$FRONTEND" "$BACKEND"; do
    running=$(sudo docker ps --all --quiet --filter "name=^${name}\$")
    if [[ -n $running ]]; then
      sudo docker rm --force "$name" >/dev/null
    fi
  done
}

stop() {
  stop_containers
  free_docker_storage
  echo "Preview stopped; Docker images and build storage removed"
}

case ${1:-} in
  start) start ;;
  stop) stop ;;
  *) echo "usage: $0 start|stop" >&2; exit 2 ;;
esac
