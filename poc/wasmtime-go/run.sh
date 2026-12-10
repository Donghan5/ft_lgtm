#!/bin/bash
set -euo pipefail

POC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly POC_DIR
readonly TOOL_DIR=$HOME/wgo
readonly CLANG=$HOME/a2/wasi-sdk/bin/clang
export GUEST_DIR=$TOOL_DIR/guests
export PATH=$TOOL_DIR/go/bin:$PATH

build_guests() {
  local source_file
  mkdir -p "$GUEST_DIR"
  for source_file in "$POC_DIR"/guests/*.c; do
    env -i "$CLANG" --target=wasm32-wasip1 -O1 -Wno-infinite-recursion \
      -Wl,-z,stack-size=1048576 -o "$GUEST_DIR/$(basename "$source_file" .c).wasm" "$source_file"
  done
}

main() {
  build_guests
  "$POC_DIR/generate_a10.sh"
  cd "$POC_DIR"
  go vet ./...
  go test -count=1 -v -run PatchedRuntime .
  go test -count=1 -v -timeout 3600s .
  go test -count=1 -race -v -timeout 600s -run 'PatchedRuntime|A8|A9BlockedHostCall|A9ConcurrentSpinners|Traps' .
  go test -c -o "$TOOL_DIR/child.test" .
  POC_CHILD=$TOOL_DIR/child.test go test -count=1 -race -v -timeout 600s \
    -run 'TestChild(MatchesInProcess|MemoryIsCapped|InitTimeout|StopsOnCancel|Misbehaviour|Attacks)' .
}

main
