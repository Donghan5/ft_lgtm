#!/usr/bin/env bash
# Removes everything the MS12 PoC created (TS22).
set -euo pipefail
sudo k3s kubectl delete namespace poc-deep-ipfs --ignore-not-found --wait=true
