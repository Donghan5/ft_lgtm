#!/bin/bash
set -euo pipefail

# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

readonly MAX_OUTPUT_LINES=5

print_tool_versions() {
  compile_c --version | sed -n 1p
  "$A2_DIR/wasmtime/wasmtime" --version
}

print_first_error() {
  echo "BUILD-FAIL: $(grep -m1 error: "$1" | sed "s#$POC_DIR/##")"
}

report_import_check() {
  local status=0
  check_imports "$1" || status=$?
  echo "check=$status"
}

evaluate_sample() {
  local optimization=$1 category=$2 source_file=$3
  local sample module
  sample=$(basename "$source_file" .c)
  module=$category-$sample$optimization.wasm
  echo "--- $optimization $category/$sample"
  if ! compile_c "$optimization" -Wall -Wextra -Werror \
    -o "$module" "$source_file" 2>"$module.err"; then
    print_first_error "$module.err"
    return
  fi
  report_import_check "$module"
  if [[ $category == ok ]]; then
    report_run "$module" "$MAX_OUTPUT_LINES"
  fi
}

main() {
  local optimization category source_file
  enter_empty_work_dir out
  print_tool_versions
  for optimization in -O0 -O2; do
    for category in ok denied; do
      for source_file in "$POC_DIR/$category"/*.c; do
        evaluate_sample "$optimization" "$category" "$source_file"
      done
    done
  done
}

main
