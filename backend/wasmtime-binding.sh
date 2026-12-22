#!/bin/bash
# Installs wasmtime-go v51.0.0 with its bundled Wasmtime library replaced by the patched 51.0.1 release
# (GHSA-wpp4-fx5c-2pjv, GHSA-grwg-pjfq-cww7; poc/wasmtime-go/RESULTS.md 6). backend/go.mod replaces the module with
# this copy, so a build without it fails instead of linking the vulnerable library.
set -euo pipefail

readonly CAPI_VERSION=v51.0.1
readonly CAPI_ARCHIVE=wasmtime-$CAPI_VERSION-x86_64-linux-c-api.tar.xz
readonly CAPI_SHA256=a568e7d5e9beb8cd46960dd704409c7ca25d66933549601d3a4351daf4c64ede
readonly CAPI_LIBRARY_SHA256=719b6cbaa8213794bad8122ce2d89913e2165c176b4a1c83b67befb71e40ce74
readonly BINDING=github.com/bytecodealliance/wasmtime-go/v51@v51.0.0
readonly BINDING_SUM=h1:Sg6AZ6Q83fq58wA/WaolAs1vfsBndkw9Eakc7UJStiM=
# The profiler of internal/wasm calls the C API with these objects; the binding keeps their addresses private.
readonly ACCESSORS='package wasmtime

import "C"

import "unsafe"

// NativeAddress returns the address of the C engine, which stays valid until Close.
func (engine *Engine) NativeAddress() uintptr { return uintptr(unsafe.Pointer(engine.ptr())) }

// NativeAddress returns the address of the C module, which stays valid until Close.
func (m *Module) NativeAddress() uintptr { return uintptr(unsafe.Pointer(m.ptr())) }

// NativeAddress returns the address of the C store, which stays valid until Close.
func (store *Store) NativeAddress() uintptr { return uintptr(unsafe.Pointer(store.ptr())) }'
readonly STAMP="$BINDING_SUM $CAPI_SHA256 $(sha256sum <<<"$ACCESSORS")"
readonly LIBRARY=build/linux-x86_64/libwasmtime.a
download=""

usage() {
  echo "usage: $0 <go binary> <target directory>" >&2
  exit 2
}

library_is_patched() {
  echo "$CAPI_LIBRARY_SHA256  $1/$LIBRARY" | sha256sum --status -c - 2>/dev/null
}

is_installed() {
  [[ -f $1/.patched && $(<"$1/.patched") == "$STAMP" ]] && library_is_patched "$1"
}

download_capi() {
  local download=$1
  curl -fsSL -o "$download/$CAPI_ARCHIVE" \
    "https://github.com/bytecodealliance/wasmtime/releases/download/$CAPI_VERSION/$CAPI_ARCHIVE"
  echo "$CAPI_SHA256  $download/$CAPI_ARCHIVE" | sha256sum -c --quiet -
  mkdir "$download/capi"
  tar -xJf "$download/$CAPI_ARCHIVE" -C "$download/capi" --strip-components=1
}

binding_source() {
  local go=$1 listing
  listing=$(GOFLAGS=-mod=mod "$go" mod download -json "$BINDING")
  grep -qF "\"Sum\": \"$BINDING_SUM\"" <<<"$listing"
  sed -n 's/^\t"Dir": "\(.*\)",$/\1/p' <<<"$listing"
}

main() {
  (($# == 2)) || usage
  local go=$1 target=$2 staging source
  if is_installed "$target"; then
    return 0
  fi
  download=$(mktemp -d)
  trap 'rm -rf "$download"' EXIT
  download_capi "$download"
  source=$(binding_source "$go")
  staging=$download/binding
  mkdir "$staging"
  tar -C "$source" --exclude=libwasmtime.a --mode=u+w -cf - . | tar -C "$staging" -xf -
  cp "$download/capi/lib/libwasmtime.a" "$staging/$LIBRARY"
  cp -rT "$download/capi/include" "$staging/build/include"
  echo "$ACCESSORS" >"$staging/native_address.go"
  library_is_patched "$staging"
  echo "$STAMP" >"$staging/.patched"
  rm -rf "$target"
  mkdir -p "$(dirname "$target")"
  cp -a "$staging" "$target"
}

main "$@"
