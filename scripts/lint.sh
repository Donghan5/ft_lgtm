#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

readonly SUPPRESSIONS='//nolint|//revive:disable|//gocyclo:ignore|#nosec|eslint-disable|stylelint-disable|@ts-ignore|@ts-expect-error|Code generated .* DO NOT EDIT'
readonly FOREIGN_BUILD_TAG='^\s*//go:build(?! integration$)|^\s*//\s*\+build'

gofmt_is_clean() {
  local unformatted
  unformatted=$("$(dirname "$GO")/gofmt" -l backend) || return 1
  [[ -z $unformatted ]] || { echo "$unformatted"; return 1; }
}

in_backend() {
  (cd backend && "$@")
}

core_builds_without_cgo() {
  in_backend env CGO_ENABLED=0 "$GO" build ./internal/run/...
}

recover_only_in_httpapi() {
  local matches status=0
  matches=$(grep_committable 'backend/*.go' -n 'recover(') || status=$?
  ((status <= 1)) || return 1
  matches=$(awk '!/^backend\/internal\/httpapi\//' <<<"$matches")
  [[ -z $matches ]] || { echo "$matches"; return 1; }
}

lint_go() {
  step "gofmt" gofmt_is_clean
  step "go vet" in_backend "$GO" vet -tags=integration ./...
  step "golangci-lint" in_backend golangci-lint run --config ../.golangci.yml ./...
  step "golangci-lint advisory pass ran (F4-F6 findings never fail the gate)" \
    in_backend golangci-lint run --config ../.golangci-advisory.yml --issues-exit-code=0 ./...
  if compgen -G 'backend/internal/run/*.go' >/dev/null; then
    step "internal/run builds with CGO_ENABLED=0" core_builds_without_cgo
  else
    not_configured "CGO_ENABLED=0 build of internal/run: no Go files yet"
  fi
}

main() {
  step "recover( only in internal/httpapi (R8)" recover_only_in_httpapi
  step "no lint suppression directive (F13)" finds_nothing 'backend' -nE "$SUPPRESSIONS"
  step "no lint suppression directive in frontend (F13)" finds_nothing 'frontend' -nE "$SUPPRESSIONS"
  step "no build tag other than integration (F13)" finds_nothing 'backend/*.go' -nP "$FOREIGN_BUILD_TAG"
  if has_go_packages "Go lint"; then
    lint_go
  fi
  not_configured "tsc, ESLint, stylelint, Prettier: Node.js toolchain not approved yet"
  not_configured "contrast table script (DESIGN.md 11): needs frontend tokens.css"
  finish
}

main
