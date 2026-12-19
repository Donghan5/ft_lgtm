#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

readonly BUILT_REGISTRY=ft-lgtm.local

# Called as an if condition, where set -e does not apply: every failure is checked explicitly.
scan_committable_files_for_secrets() (
  copy=$(mktemp -d) || exit 1
  trap 'rm -rf "$copy"' EXIT
  git -c safe.directory="$PWD" ls-files -z -co --exclude-standard |
    rsync -a --from0 --ignore-missing-args --files-from=- ./ "$copy/" || exit 1
  [[ -f $copy/Makefile ]] || exit 1
  trivy fs --quiet --scanners secret --exit-code 1 "$copy"
)

# Images of every container, init container and ephemeral container in the rendered k8s/ manifests. The dashboards
# ConfigMap reads ../dashboards, outside the kustomization root.
manifest_images() {
  sudo k3s kubectl kustomize --load-restrictor LoadRestrictionsNone k8s |
    sudo k3s kubectl create --dry-run=client -o json -f - |
    jq -r '.. | objects | (.containers?, .initContainers?, .ephemeralContainers?) | arrays | .[] | objects
      | .image | strings' |
    sort -u
}

# The backend and frontend images built on the VM (ft-lgtm.local/…:unset in k8s/) get their content-addressed tag from
# make deploy and are scanned from their Dockerfiles below (infrastructure.md §3.1, rules/security.md §7).
every_image_pinned_by_digest() {
  local unpinned status=0
  unpinned=$(grep -v -e '@sha256:[0-9a-f]\{64\}$' -e "^$BUILT_REGISTRY/\(backend\|frontend\):unset\$" <<<"$1") || status=$?
  ((status <= 1)) || return 1
  [[ -z $unpinned ]] || { echo "not pinned by digest (SC1): $unpinned"; return 1; }
}

# KSV-0125 matches registries by suffix (evil-docker.io passes as docker.io) and skips names without a registry, so the
# registry host is compared exactly here.
every_image_from_trusted_registry() {
  local trusted image untrusted=""
  trusted=$(jq -er '.ksv0125.trusted_registries[]' scripts/trivy-data/trusted-registries.json) || return 1
  while IFS= read -r image; do
    if [[ $image != */* ]] || ! grep -qxF -- "${image%%/*}" <<<"$trusted"; then
      untrusted+=" $image"
    fi
  done <<<"$1"
  [[ -z $untrusted ]] || { echo "registry not in scripts/trivy-data/trusted-registries.json:$untrusted"; return 1; }
}

# Trivy's default 5 m timeout expires while it analyses the Grafana image's bundled plugin binaries on the VM.
IMAGE_SCAN_TIMEOUT=15m

# Third-party images are reported, not failed (rules/security.md 7); the step fails only when Trivy cannot scan.
report_image_vulnerabilities() {
  local image=$1 count
  count=$(trivy image --quiet --timeout "$IMAGE_SCAN_TIMEOUT" --image-src remote --scanners vuln \
    --severity HIGH,CRITICAL --ignore-unfixed --format json "$image" | jq '[.Results[]?.Vulnerabilities[]?] | length') || return 1
  echo "REPORT  $image: $count HIGH/CRITICAL with a fix available"
}

# Images built from this repository fail the gate on fixable HIGH / CRITICAL findings (rules/security.md 7).
scan_built_image() (
  local dockerfile_dir=$1 archive image
  archive=$(mktemp -d) || exit 1
  image=""
  trap 'sudo rm -rf "$archive"; [[ -z $image ]] || sudo docker image rm "$image" >/dev/null' EXIT
  image=$(sudo docker build --quiet "$dockerfile_dir") || exit 1
  sudo docker save --output "$archive/image.tar" "$image" || exit 1
  sudo chmod a+r "$archive/image.tar" || exit 1
  trivy image --quiet --timeout "$IMAGE_SCAN_TIMEOUT" --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed \
    --exit-code 1 --input "$archive/image.tar"
)

scan_images() {
  local images image
  images=$(manifest_images) || { step "list images in k8s/" false; return 0; }
  if [[ -z $images ]]; then
    not_configured "Trivy image scan: no images in k8s/ yet"
    return 0
  fi
  step "images in k8s/ pinned by digest (SC1)" every_image_pinned_by_digest "$images"
  step "images in k8s/ from a trusted registry (KSV-0125, exact host)" every_image_from_trusted_registry "$images"
  while IFS= read -r image; do
    [[ $image =~ ^$BUILT_REGISTRY/(backend|frontend):unset$ ]] && continue
    step "Trivy report: ${image%@*}" report_image_vulnerabilities "$image"
  done <<<"$images"
}

main() {
  step "Trivy misconfiguration scan of k8s/ (K1-K6)" \
    trivy config --quiet --config-data scripts/trivy-data --ignorefile scripts/trivy-data/k2-exceptions.yaml \
    --exit-code 1 k8s
  step "Trivy secret scan of committable files (X3)" scan_committable_files_for_secrets
  if has_go_packages "govulncheck"; then
    step "govulncheck" bash -c "cd backend && govulncheck ./..."
  fi
  if has_frontend_project "npm audit"; then
    step "npm audit --omit=dev (high or above)" bash -c "cd frontend && npm audit --omit=dev --audit-level=high"
  fi
  if has_npm_project backend/toolchains/assemblyscript "npm audit (AssemblyScript toolchain)"; then
    step "npm audit --omit=dev of the AssemblyScript toolchain (high or above)" \
      bash -c "cd backend/toolchains/assemblyscript && npm audit --omit=dev --audit-level=high"
  fi
  scan_images
  step "Trivy scan of the backend image (fails on fixable HIGH / CRITICAL)" scan_built_image backend
  step "Trivy scan of the frontend image (fails on fixable HIGH / CRITICAL)" scan_built_image frontend
  step "free Docker build storage" free_docker_storage
  step "free Trivy databases" free_trivy_databases
  step "free Go build cache" free_go_build_cache
  finish
}

main
