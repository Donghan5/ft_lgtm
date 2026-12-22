#!/bin/bash
# Builds the PoC program and the C guests with the product's compiler flags. Usage: build.sh <wasi-sdk directory>
set -euo pipefail
sdk=$(realpath "${1:?wasi-sdk directory}")
cd "$(dirname "$0")"
mkdir -p work
GOTOOLCHAIN=go1.27.5 go build -o work/profiling . &
build=$!
for source in ../../frontend/src/examples/*.c guests/*.c; do
  name=$(basename "$source" .c)
  [[ $name == compile_error ]] && continue
  "$sdk/bin/clang" --target=wasm32-wasip1 -O2 -std=gnu23 -D_WASI_EMULATED_PROCESS_CLOCKS -w "$source" \
    -o "work/$name.wasm" -lwasi-emulated-process-clocks -Wl,-z,stack-size=1048576
done
wait "$build"
