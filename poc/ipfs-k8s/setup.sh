#!/bin/bash
set -euo pipefail

readonly VERSION=v1.37.3+k3s1
readonly BINARY_SHA256=08ff1663d3e1aa392785c3d8928a33b296ccb6753037e00b490ce35a9810ec3c
readonly INSTALLER_SHA256=ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b

main() {
  local directory
  directory=$(mktemp -d)
  cd "$directory"
  curl -fsSL -o k3s "https://github.com/k3s-io/k3s/releases/download/$VERSION/k3s"
  curl -fsSL -o install.sh "https://raw.githubusercontent.com/k3s-io/k3s/$VERSION/install.sh"
  printf '%s  k3s\n%s  install.sh\n' "$BINARY_SHA256" "$INSTALLER_SHA256" | sha256sum -c -
  sudo install -m 755 k3s /usr/local/bin/k3s
  sudo env INSTALL_K3S_SKIP_DOWNLOAD=true sh install.sh
  sudo k3s kubectl wait --for=create --timeout=120s "node/$(hostname)"
  sudo k3s kubectl wait --for=condition=Ready --timeout=120s nodes --all
  rm -r "$directory"
}

main
