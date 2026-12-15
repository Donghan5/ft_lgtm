#!/bin/bash
set -euo pipefail

readonly WASI_SDK_URL=https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-x86_64-linux.tar.gz
readonly WASI_SDK_SHA256=b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4
readonly WASI_SDK_DIR=$HOME/a2/wasi-sdk

main() {
  archive=$(mktemp)
  trap 'rm -f "$archive"' EXIT
  curl -fsSL -o "$archive" "$WASI_SDK_URL"
  echo "$WASI_SDK_SHA256  $archive" | sha256sum -c -
  mkdir -p "$WASI_SDK_DIR"
  tar -xzf "$archive" -C "$WASI_SDK_DIR" --strip-components=1
}

main
