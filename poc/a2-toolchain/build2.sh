#!/bin/bash
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

readonly ABSOLUTE_PATH_PATTERN='(^|[^a-zA-Z0-9.])/[a-z]'
readonly GREP_NO_MATCH_STATUS=1
readonly MAX_DIAGNOSTIC_COLUMNS=140

compile_main() {
  compile_c -O2 -fno-crash-diagnostics "$CLOCK_COMPILE_FLAG" -c main.c -o main.o 2>build.err
}

link_main() {
  compile_c main.o -o main.wasm "$CLOCK_LINK_FLAG" "$STACK_SIZE_FLAG" 2>build.err
}

print_compact_report() {
  print_import_report main.wasm | sed -E 's/ imports=.*//' | tr '\n' ' '
  report_run main.wasm 0
}

print_leaked_paths() {
  local status=0
  grep -nE "$ABSOLUTE_PATH_PATTERN" build.err | cut -c "1-$MAX_DIAGNOSTIC_COLUMNS" || status=$?
  ((status == 0 || status == GREP_NO_MATCH_STATUS))
}

evaluate_two_step_build() {
  local source_file=$1
  rm -f main.* build.err
  cp "$source_file" main.c
  echo "--- $(basename "$source_file" .c)"
  if compile_main && link_main; then
    print_compact_report
  fi
  print_leaked_paths
}

measure_heap_capacity() {
  compile_c -O0 "$POC_DIR/probe/heap_capacity.c" -o main.wasm "$STACK_SIZE_FLAG"
  run_module main.wasm
}

main() {
  local source_file
  enter_empty_work_dir two
  for source_file in "$POC_DIR"/{ok,edge}/*.c "$POC_DIR"/denied/{undefined,fopen}.c; do
    evaluate_two_step_build "$source_file"
  done
  measure_heap_capacity
}

main
