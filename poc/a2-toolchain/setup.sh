#!/bin/bash
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

readonly WASI_SDK_URL=https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-x86_64-linux.tar.gz
readonly WASI_SDK_SHA256=b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4
readonly WASMTIME_URL=https://github.com/bytecodealliance/wasmtime/releases/download/v51.0.1/wasmtime-v51.0.1-x86_64-linux.tar.xz
readonly WASMTIME_SHA256=8c811009ab8a6eb455848db88de26b4f907fda6369327eb8f836e2c1c05f48f8

download_verified() {
  local url=$1 archive=$2 sha256=$3
  curl -fsSL -o "$archive" "$url"
  echo "$sha256  $archive" | sha256sum -c -
}

extract_archive() {
  local archive=$1 target_dir=$2
  mkdir -p "$target_dir"
  tar -xf "$archive" -C "$target_dir" --strip-components=1
}

main() {
  local download_dir=$A2_DIR/dl
  mkdir -p "$download_dir"
  download_verified "$WASI_SDK_URL" "$download_dir/wasi-sdk.tar.gz" "$WASI_SDK_SHA256"
  download_verified "$WASMTIME_URL" "$download_dir/wasmtime.tar.xz" "$WASMTIME_SHA256"
  extract_archive "$download_dir/wasi-sdk.tar.gz" "$A2_DIR/wasi-sdk"
  extract_archive "$download_dir/wasmtime.tar.xz" "$A2_DIR/wasmtime"
}

main
