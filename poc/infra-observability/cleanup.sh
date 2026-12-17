#!/bin/bash
# Removes everything the PoC created and checks that nothing is left (docs/milestones.md §5.3 DEC-09).
set -euo pipefail
kube() { sudo k3s kubectl "$@"; }
kube delete namespace poc-infra --ignore-not-found --wait=true
kube delete clusterrolebinding poc-infra-kube-state-metrics poc-infra-collector --ignore-not-found
kube delete clusterrole poc-infra-kube-state-metrics poc-infra-collector --ignore-not-found
left=$(kube get clusterrole,clusterrolebinding -o name | grep poc-infra || true)
[[ -z $left ]] && ! kube get namespace poc-infra >/dev/null 2>&1 && echo "PoC removed" || { echo "left: $left"; exit 1; }
