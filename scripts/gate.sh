#!/bin/bash
# Sourced by the gate scripts. A gate passes only when every step ran and passed.

readonly GO=/usr/local/go/bin/go
PATH=$(dirname "$GO"):$PATH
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
