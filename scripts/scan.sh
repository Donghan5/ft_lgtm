#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

# Called as an if condition, where set -e does not apply: every failure is checked explicitly.
scan_committable_files_for_secrets() (
  copy=$(mktemp -d) || exit 1
  trap 'rm -rf "$copy"' EXIT
  git -c safe.directory="$PWD" ls-files -z -co --exclude-standard |
    rsync -a --from0 --ignore-missing-args --files-from=- ./ "$copy/" || exit 1
  [[ -f $copy/Makefile ]] || exit 1
  trivy fs --quiet --scanners secret --exit-code 1 "$copy"
)

main() {
  step "Trivy misconfiguration scan of k8s/ (K1-K6)" trivy config --quiet --exit-code 1 k8s
  step "Trivy secret scan of committable files (X3)" scan_committable_files_for_secrets
  if has_go_packages "govulncheck"; then
    step "govulncheck" bash -c "cd backend && govulncheck ./..."
  fi
  not_configured "npm audit --omit=dev: Node.js toolchain not approved yet"
  not_configured "Trivy image scan: images not approved yet"
  finish
}

main
