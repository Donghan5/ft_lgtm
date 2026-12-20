#!/bin/bash
set -euo pipefail
# Command substitutions such as tag=$(build_and_import …) stop at their first failing command.
shopt -s inherit_errexit
cd "$(dirname "$0")/.."
source scripts/gate.sh

readonly BUILT_REGISTRY=ft-lgtm.local
readonly ROLLOUT_TIMEOUT=300s
readonly ESTABLISHED_TIMEOUT=60
readonly GRAFANA_SECRET=grafana-admin
# Deployment order (infrastructure.md §9): the observability stack first, so the application records telemetry from
# its first start.
readonly OBSERVABILITY_ROLLOUTS=(deployment/mimir deployment/loki deployment/tempo deployment/collector deployment/grafana
  deployment/kube-state-metrics daemonset/node-exporter)
readonly APP_ROLLOUTS=(deployment/ipfs deployment/verification-peer deployment/backend deployment/frontend)

kube() {
  sudo k3s kubectl "$@"
}

# Builds an image with Docker, tags it with its image ID (content-addressed, infrastructure.md §3.1) and imports it
# into k3s's containerd. Prints the tag.
build_and_import() {
  local name=$1 id tag
  id=$(sudo docker build --quiet "$name")
  tag=${id#sha256:}
  tag=${tag:0:12}
  sudo docker tag "$id" "$BUILT_REGISTRY/$name:$tag"
  sudo docker save "$BUILT_REGISTRY/$name:$tag" | sudo k3s ctr images import - >/dev/null
  echo "$tag"
}

# Renders k8s/ with the built image tags through a temporary overlay, as one JSON List.
render() (
  backend_tag=$1
  frontend_tag=$2
  overlay=$(mktemp -d)
  trap 'rm -rf "$overlay"' EXIT
  # kustomize accepts only relative resource paths.
  base=$(realpath --relative-to="$overlay" k8s)
  cat >"$overlay/kustomization.yaml" <<EOF
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: ["$base"]
images:
  - {name: $BUILT_REGISTRY/backend, newTag: "$backend_tag"}
  - {name: $BUILT_REGISTRY/frontend, newTag: "$frontend_tag"}
EOF
  kube kustomize --load-restrictor LoadRestrictionsNone "$overlay" | kube create --dry-run=client -o json -f - |
    jq -s '{apiVersion: "v1", kind: "List", items: [.[] | if .kind == "List" then .items[] else . end]}'
)

# Applies the Namespaces and the objects of one namespace from the rendered List.
apply_matching() {
  jq --arg namespace "$2" '.items |= map(select(.kind == "Namespace" or .metadata.namespace == $namespace))' <<<"$1" |
    kube apply -f -
}

# Applies the cluster-scoped objects (the ClusterRoles and bindings of the metric sources) from the rendered List.
apply_cluster_scoped() {
  jq '.items |= map(select(.kind != "Namespace" and .metadata.namespace == null))' <<<"$1" | kube apply -f -
}

# The Grafana admin password is generated once and never printed (rules/security.md X3, X8). It passes through pipes
# only, never a command line, and must be 48 hex digits.
create_grafana_secret() {
  if kube -n observability get secret "$GRAFANA_SECRET" >/dev/null 2>&1; then
    return 0
  fi
  openssl rand -hex 24 |
    jq -R --arg name "$GRAFANA_SECRET" 'if test("^[0-9a-f]{48}$") then . else error("password generation failed") end
      | {apiVersion: "v1", kind: "Secret", type: "Opaque",
         metadata: {name: $name, namespace: "observability"}, stringData: {password: .}}' |
    kube create -f - >/dev/null
  echo "secret/$GRAFANA_SECRET created"
}

roll_out() {
  local namespace=$1 name
  shift
  for name in "$@"; do
    kube -n "$namespace" rollout status "$name" --timeout="$ROLLOUT_TIMEOUT"
  done
}

# Removes the application images of earlier deployments from k3s's containerd (infrastructure.md §3.1).
remove_previous_images() {
  local images previous
  images=$(sudo k3s crictl images --output json)
  previous=$(jq -r --arg registry "$BUILT_REGISTRY/" '$ARGS.positional as $current | .images[].repoTags[]?
    | select(startswith($registry)) | select(IN($current[]) | not)' --args "$@" <<<"$images")
  [[ -z $previous ]] || xargs sudo k3s crictl rmi <<<"$previous"
}

# kubectl wait (--for=condition and --for=jsonpath) fails at once while a new CRD's status.conditions is still null.
wait_established() {
  local deadline=$((SECONDS + ESTABLISHED_TIMEOUT))
  until [[ $(kube get "$1" -o jsonpath='{.status.conditions[?(@.type=="Established")].status}' 2>/dev/null) == True ]]; do
    if ((SECONDS >= deadline)); then
      echo "$1 not Established after ${ESTABLISHED_TIMEOUT}s" >&2
      return 1
    fi
    sleep 1
  done
}

main() {
  local backend_tag frontend_tag rendered
  # k3s installs Traefik and its CRDs after the node is ready; k8s/ holds a Traefik ServersTransport.
  kube wait --for=create --timeout=240s crd/serverstransports.traefik.io
  wait_established crd/serverstransports.traefik.io
  backend_tag=$(build_and_import backend)
  frontend_tag=$(build_and_import frontend)
  free_docker_storage
  rendered=$(render "$backend_tag" "$frontend_tag")
  kube apply -f k8s/observability/namespace.yaml
  create_grafana_secret
  apply_cluster_scoped "$rendered"
  apply_matching "$rendered" observability
  roll_out observability "${OBSERVABILITY_ROLLOUTS[@]}"
  apply_matching "$rendered" app
  roll_out app "${APP_ROLLOUTS[@]}"
  remove_previous_images "$BUILT_REGISTRY/backend:$backend_tag" "$BUILT_REGISTRY/frontend:$frontend_tag"
  kube -n kube-system wait --for=create deployment/traefik --timeout=240s
  kube -n kube-system rollout status deployment/traefik --timeout=240s
}

main
