#!/bin/bash

POC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
A2_DIR=$(realpath -m "${A2_ROOT:-$HOME/a2}")
readonly POC_DIR A2_DIR

readonly STACK_SIZE_FLAG=-Wl,-z,stack-size=1048576
readonly CLOCK_COMPILE_FLAG=-D_WASI_EMULATED_PROCESS_CLOCKS
readonly CLOCK_LINK_FLAG=-lwasi-emulated-process-clocks
export STACK_SIZE_FLAG CLOCK_COMPILE_FLAG CLOCK_LINK_FLAG

readonly WASM_TARGET=wasm32-wasip1
readonly MEMORY_LIMIT_BYTES=10485760
readonly GUEST_TIMEOUT=5s
readonly WATCHDOG_TIMEOUT=20
readonly IMPORT_DENIED_STATUS=1

enter_empty_work_dir() {
  local work_dir=$A2_DIR/$1
  rm -rf "$work_dir"
  mkdir -p "$work_dir"
  cd "$work_dir" || return
}

compile_c() {
  env -i "$A2_DIR/wasi-sdk/bin/clang" "--target=$WASM_TARGET" "$@"
}

check_imports() {
  python3 -I "$POC_DIR/imports.py" "$1"
}

print_import_report() {
  local status=0
  check_imports "$1" || status=$?
  ((status == 0 || status == IMPORT_DENIED_STATUS))
}

run_module() {
  timeout "$WATCHDOG_TIMEOUT" "$A2_DIR/wasmtime/wasmtime" run \
    -W "max-memory-size=$MEMORY_LIMIT_BYTES" -W "timeout=$GUEST_TIMEOUT" \
    "$1" </dev/null
}

report_run() {
  local module=$1 max_output_lines=$2 status=0
  run_module "$module" >run.log 2>&1 || status=$?
  head -n "$max_output_lines" run.log
  echo "run=$status"
}
