#!/bin/bash
# Builds the Go guest toolchain into the directory named by $1: the compiler, the linker and the standard library for
# wasip1/wasm. wasi-imports.patch replaces the WASI imports that the sandbox denies (rules/security.md I1) by Go code.
set -euo pipefail

target=${1:?usage: build.sh <directory>}
patch=$(dirname "$(realpath "$0")")/wasi-imports.patch
cache=$(mktemp -d)
trap 'rm -rf "$cache"' EXIT
export GOOS=wasip1 GOARCH=wasm GOCACHE=$cache GOTOOLCHAIN=local

cd "$(go env GOROOT)/src"
git apply --verbose "$patch"
mkdir -p "$target/pkg"
go list -export -trimpath -f '{{if .Export}}{{.ImportPath}} {{.Export}}{{end}}' std |
  while read -r package archive; do
    mkdir -p "$target/pkg/$(dirname "$package")"
    cp "$archive" "$target/pkg/$package.a"
    echo "packagefile $package=$target/pkg/$package.a"
  done >"$target/importcfg.link"
# The compiler gets no internal and vendored packages, which the go command would refuse to a user program.
grep -vE '^packagefile (vendor/|([^=]*/)?internal(/|=))' "$target/importcfg.link" >"$target/importcfg"
cp "$(go tool -n compile)" "$(go tool -n link)" "$target/"
