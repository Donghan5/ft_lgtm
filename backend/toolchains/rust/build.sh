#!/bin/sh
# Copies rustc and its own linker, and unpacks the wasm32-wasip1 standard library from the archive $1, into the directory
# $2, without cargo and the host's standard library.
set -eu

library=${1:?usage: build.sh <rust-std archive> <directory>}
target=${2:?usage: build.sh <rust-std archive> <directory>}
host_tools=lib/rustlib/x86_64-unknown-linux-gnu/bin

sysroot=$(rustc --print sysroot)
mkdir -p "$target/bin" "$target/$host_tools"
cp "$sysroot/bin/rustc" "$target/bin/"
cp -P "$sysroot"/lib/*.so* "$target/lib/"
cp "$sysroot/$host_tools/rust-lld" "$target/$host_tools/"
unpacked=$(mktemp -d)
tar -xzf "$library" -C "$unpacked" --strip-components=2
cp -r "$unpacked/lib/rustlib/wasm32-wasip1" "$target/lib/rustlib/"
rm -r "$unpacked"
