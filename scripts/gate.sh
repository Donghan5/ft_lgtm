#!/bin/bash
# Sourced by the gate scripts. A gate passes only when every step ran and passed.

readonly GO=/usr/local/go/bin/go
readonly NODE_BIN=/usr/local/node/bin
PATH=$(dirname "$GO"):$NODE_BIN:$PATH
export PATH

failures=0
missing=0

step() {
  local name=$1
  shift
  if "$@"; then
    echo "PASS  $name"
  else
    failures=$((failures + 1))
    echo "FAIL  $name"
    return 1
  fi
}

not_configured() {
  missing=$((missing + 1))
  echo "NOT CONFIGURED  $1"
}

finish() {
  echo "failures: $failures, not configured: $missing"
  ((failures == 0)) || exit 1
  ((missing == 0)) || exit 2
}

# Removes Docker build cache and images after an image build: the 31 GB VM disk otherwise reaches the kubelet
# disk-pressure threshold and pods are evicted (infrastructure.md §3.1, 2026-12-14).
free_docker_storage() {
  sudo docker builder prune --all --force >/dev/null && sudo docker image prune --all --force >/dev/null
}

# The Go build cache and the Trivy databases are rebuilt or downloaded again by the next gate that needs them.
free_go_build_cache() {
  "$GO" clean -cache
}

free_trivy_databases() {
  trivy clean --quiet --vuln-db --java-db
}

# Returns 0 when backend has Go packages. Otherwise records the gate as not configured (no packages) or as failed
# (package discovery failed) and returns 1.
has_go_packages() {
  local label=$1 packages
  if [[ ! -f backend/go.mod ]]; then
    not_configured "$label: no Go module yet (MS3)"
    return 1
  fi
  if ! packages=$(cd backend && "$GO" list ./...); then
    failures=$((failures + 1))
    echo "FAIL  $label: go list failed"
    return 1
  fi
  if [[ -z $packages ]]; then
    not_configured "$label: no Go packages yet (MS3)"
    return 1
  fi
}

# Returns 0 when a directory has an npm project whose lockfile is tracked by git, staged or committed (SC1). Otherwise
# records the gate as not configured (no project) or as failed (lockfile missing or untracked) and returns 1.
has_npm_project() {
  local directory=$1 label=$2
  if [[ ! -f $directory/package.json ]]; then
    not_configured "$label: no $directory project yet"
    return 1
  fi
  if [[ ! -f $directory/package-lock.json ]] ||
    ! git -c safe.directory="$PWD" ls-files --error-unmatch "$directory/package-lock.json" >/dev/null 2>&1; then
    failures=$((failures + 1))
    echo "FAIL  $label: $directory/package-lock.json is missing or not tracked by git (SC1)"
    return 1
  fi
  if [[ -e $directory/npm-shrinkwrap.json ]]; then
    failures=$((failures + 1))
    echo "FAIL  $label: $directory/npm-shrinkwrap.json overrides package-lock.json; remove it (SC1)"
    return 1
  fi
}

has_frontend_project() {
  has_npm_project frontend "$1"
}

# Installs the locked frontend dependencies without running their install scripts. Runs once per gate.
frontend_dependencies_installed=false
install_frontend_dependencies() {
  if [[ $frontend_dependencies_installed == true ]]; then
    return 0
  fi
  (cd frontend && npm ci --ignore-scripts --no-audit --no-fund) || return 1
  frontend_dependencies_installed=true
}

# Runs a locked frontend tool from frontend/node_modules/.bin.
in_frontend() {
  local tool=$1
  shift
  (cd frontend && "node_modules/.bin/$tool" "$@")
}

# Runs grep "${@:2}" over the committable files matching the git pathspec $1 (gitignored build output and
# dependencies are skipped). Status as grep: 0 found, 1 nothing found, 2 error.
grep_committable() {
  local pathspec=$1 listing file files=()
  shift
  listing=$(git -c safe.directory="$PWD" ls-files -co --exclude-standard -- "$pathspec") || return 2
  while IFS= read -r file; do
    [[ -f $file ]] && files+=("$file")
  done <<<"$listing"
  ((${#files[@]} > 0)) || return 1
  grep -H "$@" -- "${files[@]}"
}

# Succeeds only when grep_committable ran and found nothing.
finds_nothing() {
  local status=0
  grep_committable "$@" || status=$?
  ((status == 1))
}
