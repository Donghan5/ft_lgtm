#!/bin/bash
# Runs on the host: shows the Grafana login. The password goes to a terminal only, so that no redirected output or log
# holds it.
set -euo pipefail
cd "$(dirname "$0")/.."

readonly READ_PASSWORD="sudo k3s kubectl -n observability get secret grafana-admin -o jsonpath='{.data.password}' | base64 -d"

if [[ ! -t 1 ]]; then
  echo "Grafana password not shown: the output is not a terminal. Run make password in one."
  exit 0
fi
password=$(vagrant ssh -c "$READ_PASSWORD")
[[ -n $password ]] || { echo "no Grafana password found: run make first" >&2; exit 1; }
printf 'Grafana: http://grafana.lgtm.local  user: admin  password: %s\n' "$password"
