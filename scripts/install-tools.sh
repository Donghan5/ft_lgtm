#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

readonly GO_VERSION=go1.27.5
readonly GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
readonly GOLANGCI_VERSION=2.16.0
readonly GOLANGCI_SHA256=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
readonly TRIVY_VERSION=0.77.0
readonly TRIVY_SHA256=c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6
readonly NODE_VERSION=v26.15.0
readonly NODE_SHA256=8cca2e7a67e8e7d21ba7929638b18c5ad1c77a3229c1105b687dd1522b7c3fc6
readonly GO=/usr/local/go/bin/go
readonly NODE_DIR=/usr/local/node

download_verified() {
  local url=$1 sha256=$2 target=$3
  curl -fsSL -o "$target" "$url"
  echo "$sha256  $target" | sha256sum -c --quiet -
}

install_go() (
  if [[ -x $GO && $($GO env GOVERSION) == "$GO_VERSION" ]]; then
    exit 0
  fi
  archive=$(mktemp)
  trap 'rm -f "$archive"' EXIT
  download_verified "https://go.dev/dl/$GO_VERSION.linux-amd64.tar.gz" "$GO_SHA256" "$archive"
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf "$archive"
)

install_golangci_lint() (
  name=golangci-lint-$GOLANGCI_VERSION-linux-amd64
  if command -v golangci-lint >/dev/null && golangci-lint version | grep -q "version $GOLANGCI_VERSION "; then
    exit 0
  fi
  archive=$(mktemp)
  trap 'rm -f "$archive"' EXIT
  download_verified "https://github.com/golangci/golangci-lint/releases/download/v$GOLANGCI_VERSION/$name.tar.gz" \
    "$GOLANGCI_SHA256" "$archive"
  sudo tar -C /usr/local/bin --strip-components=1 -xzf "$archive" "$name/golangci-lint"
)

install_govulncheck() {
  (cd tools && sudo env GOBIN=/usr/local/bin GOTOOLCHAIN=local GOFLAGS=-mod=readonly "$GO" install tool)
}

install_trivy() (
  if command -v trivy >/dev/null && trivy --version | grep -q "Version: $TRIVY_VERSION\$"; then
    exit 0
  fi
  archive=$(mktemp)
  trap 'rm -f "$archive"' EXIT
  download_verified "https://github.com/aquasecurity/trivy/releases/download/v$TRIVY_VERSION/trivy_${TRIVY_VERSION}_Linux-64bit.tar.gz" \
    "$TRIVY_SHA256" "$archive"
  sudo tar -C /usr/local/bin -xzf "$archive" trivy
)

install_node() (
  if [[ -x $NODE_DIR/bin/node && $("$NODE_DIR/bin/node" --version) == "$NODE_VERSION" ]]; then
    exit 0
  fi
  archive=$(mktemp)
  trap 'rm -f "$archive"' EXIT
  download_verified "https://nodejs.org/dist/$NODE_VERSION/node-$NODE_VERSION-linux-x64.tar.xz" "$NODE_SHA256" "$archive"
  sudo rm -rf "$NODE_DIR"
  sudo mkdir -p "$NODE_DIR"
  sudo tar -C "$NODE_DIR" --strip-components=1 -xJf "$archive"
)

# Patched Wasmtime binding that backend/go.mod replaces the published one with (backend/wasmtime-binding.sh).
install_wasmtime_binding() {
  ../backend/wasmtime-binding.sh "$GO" "$PWD/../backend/third_party/wasmtime-go"
}

main() {
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq gcc xz-utils >/dev/null
  sudo apt-get clean
  install_go
  install_wasmtime_binding
  install_golangci_lint
  install_govulncheck
  install_trivy
  install_node
}

main
