#!/bin/sh
# Prints the clang driver's plan for linking main.o into main.wasm (`clang -###`) with the wasi-sdk named by
# LGTM_TOOLCHAIN_DIR; its last line is the wasm-ld command that the backend runs directly (application.md §4).
# With --link, links the object read from stdin through the driver and writes the module to stdout, so a test can
# check that both links give the same module.
set -eu

toolchain=${LGTM_TOOLCHAIN_DIR:?LGTM_TOOLCHAIN_DIR must name the wasi-sdk directory}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"

link() {
  env -i "$toolchain/bin/clang" --target=wasm32-wasip1 main.o -o main.wasm -lwasi-emulated-process-clocks \
    -Wl,-z,stack-size=1048576 -Wl,--threads=1 "$@"
}

case ${1:-} in
  --link)
    cat >main.o
    link
    cat main.wasm
    ;;
  "")
    : >main.o
    link -### 2>&1
    ;;
  *)
    echo "usage: $0 [--link]" >&2
    exit 2
    ;;
esac
