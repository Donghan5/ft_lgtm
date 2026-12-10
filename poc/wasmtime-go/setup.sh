#!/bin/bash
set -euo pipefail

POC_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly POC_DIR
readonly TOOL_DIR=$HOME/wgo
readonly GO_ARCHIVE=go1.27.5.linux-amd64.tar.gz
readonly GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
readonly CAPI_VERSION=v51.0.1
readonly CAPI_ARCHIVE=wasmtime-$CAPI_VERSION-x86_64-linux-c-api.tar.xz
readonly CAPI_SHA256=a568e7d5e9beb8cd46960dd704409c7ca25d66933549601d3a4351daf4c64ede
readonly CAPI_LIBRARY_SHA256=719b6cbaa8213794bad8122ce2d89913e2165c176b4a1c83b67befb71e40ce74
readonly BINDING=github.com/bytecodealliance/wasmtime-go/v51@v51.0.0
readonly BINDING_SUM=h1:Sg6AZ6Q83fq58wA/WaolAs1vfsBndkw9Eakc7UJStiM=
BINDING_DIR=$(sed -n 's/^replace .* => //p' "$POC_DIR/go.mod")
readonly BINDING_DIR
readonly BINDING_STAMP="$BINDING_SUM $CAPI_SHA256"
readonly LIBRARY=build/linux-x86_64/libwasmtime.a

download_verified() {
  local url=$1 archive=$2 sha256=$3
  curl -fsSL -o "$archive" "$url"
  echo "$sha256  $archive" | sha256sum -c -
}

is_patched() {
  echo "$CAPI_LIBRARY_SHA256  $1/$LIBRARY" | sha256sum --status -c - 2>/dev/null
}

is_installed() {
  [[ -f $BINDING_DIR/.patched && $(<"$BINDING_DIR/.patched") == "$BINDING_STAMP" ]] && is_patched "$BINDING_DIR"
}

copy_binding_without_libraries() {
  tar -C "$1" --exclude=libwasmtime.a --mode=u+w -cf - . | tar -C "$2" -xf -
}

install_patched_binding() {
  local download source staging
  if is_installed; then
    return
  fi
  download=$("$TOOL_DIR/go/bin/go" mod download -json "$BINDING")
  grep -qF "\"Sum\": \"$BINDING_SUM\"" <<<"$download"
  source=$(sed -n 's/^\t"Dir": "\(.*\)",$/\1/p' <<<"$download")
  staging=$(mktemp -d "$BINDING_DIR.part.XXXXXX")
  copy_binding_without_libraries "$source" "$staging"
  cp "$TOOL_DIR/capi/lib/libwasmtime.a" "$staging/$LIBRARY"
  cp -rT "$TOOL_DIR/capi/include" "$staging/build/include"
  is_patched "$staging"
  echo "$BINDING_STAMP" > "$staging/.patched"
  if [[ -e $BINDING_DIR ]]; then
    mv -T "$BINDING_DIR" "$staging.replaced"
  fi
  mv -T "$staging" "$BINDING_DIR"
}

main() {
  sudo apt-get install -y -qq --no-install-recommends gcc libc6-dev
  mkdir -p "$TOOL_DIR/dl" "$TOOL_DIR/capi"
  cd "$TOOL_DIR/dl"
  download_verified "https://go.dev/dl/$GO_ARCHIVE" "$GO_ARCHIVE" "$GO_SHA256"
  download_verified "https://github.com/bytecodealliance/wasmtime/releases/download/$CAPI_VERSION/$CAPI_ARCHIVE" \
    "$CAPI_ARCHIVE" "$CAPI_SHA256"
  tar -xzf "$GO_ARCHIVE" -C "$TOOL_DIR"
  tar -xJf "$CAPI_ARCHIVE" -C "$TOOL_DIR/capi" --strip-components=1
  install_patched_binding
}

main
