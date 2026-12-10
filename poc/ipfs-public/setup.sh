#!/bin/bash
set -euo pipefail

readonly TOOL_DIR=$HOME/ipfs-poc
readonly VERSION=v0.43.2
readonly ARCHIVE=kubo_${VERSION}_linux-amd64.tar.gz
readonly SHA512=ff9c6ad1220d1eab0eb77b891c02ef986199a730f4ee0b801fc71713c47a799fa98f25d591f628d79427abc26cf7391d78e38ac5424df031b58833436c7eae94

main() {
  mkdir -p "$TOOL_DIR"
  cd "$TOOL_DIR"
  curl -fsSL -o "$ARCHIVE" "https://github.com/ipfs/kubo/releases/download/$VERSION/$ARCHIVE"
  echo "$SHA512  $ARCHIVE" | sha512sum -c -
  tar -xzf "$ARCHIVE"
  export IPFS_PATH=$TOOL_DIR/repo
  if [[ ! -e $IPFS_PATH/config ]]; then
    kubo/ipfs init >/dev/null
  fi
  kubo/ipfs config Addresses.API /ip4/127.0.0.1/tcp/5001
  kubo/ipfs config Addresses.Gateway /ip4/127.0.0.1/tcp/8080
}

main
