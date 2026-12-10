#!/bin/bash
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

readonly MAX_OUTPUT_LINES=12
readonly MAX_REPORT_COLUMNS=170

evaluate_case() {
  local label=$1 source_file=$2
  shift 2
  echo "--- $label"
  cp "$POC_DIR/$source_file" main.c
  if ! compile_c "$@" -o main.wasm main.c 2>compile.err; then
    grep -m1 error: compile.err || echo "build failed without an error line"
    return
  fi
  print_import_report main.wasm | cut -c "1-$MAX_REPORT_COLUMNS"
  report_run main.wasm "$MAX_OUTPUT_LINES"
}

evaluate_edge_samples() {
  local source_file sample
  for source_file in "$POC_DIR"/edge/*.c; do
    sample=$(basename "$source_file" .c)
    evaluate_case "$sample" "edge/$sample.c" -O0
  done
}

main() {
  enter_empty_work_dir edge
  evaluate_case abort ok/abort.c -O0
  evaluate_case pthread denied/pthread.c -O2
  evaluate_edge_samples
  evaluate_case bigstack-O2 edge/bigstack.c -O2
  evaluate_case bigstack-1M edge/bigstack.c -O0 "$STACK_SIZE_FLAG"
  evaluate_case recursion-1M edge/recursion.c -O0 "$STACK_SIZE_FLAG"
  evaluate_case clock-emulated edge/clockfn.c -O0 "$CLOCK_COMPILE_FLAG" "$CLOCK_LINK_FLAG"
  evaluate_case signal-emulated edge/signal.c -O0 -D_WASI_EMULATED_SIGNAL -lwasi-emulated-signal
}

main
