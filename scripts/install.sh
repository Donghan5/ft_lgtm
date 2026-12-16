#!/bin/bash
set -euo pipefail

readonly K3S_VERSION=v1.37.3+k3s1
readonly K3S_BINARY_SHA256=08ff1663d3e1aa392785c3d8928a33b296ccb6753037e00b490ce35a9810ec3c
readonly K3S_INSTALLER_SHA256=ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b
# Image builder (infrastructure.md §3.1). Used through sudo only: no user joins the root-equivalent docker group.
readonly DOCKER_KEY_SHA256=1500c1f56fa9e26b9b8f42452a553675796ade0807cdce11975eb98170b3a570
readonly DOCKER_REPOSITORY="https://download.docker.com/linux/ubuntu noble stable"
readonly DOCKER_PACKAGES=(
  docker-ce=5:29.10.2-1~ubuntu.24.04~noble
  docker-ce-cli=5:29.10.2-1~ubuntu.24.04~noble
  containerd.io=2.4.3-1~ubuntu.24.04~noble
  docker-buildx-plugin=0.39.1-1~ubuntu.24.04~noble
)
readonly INGRESS_ADDRESS=192.168.56.10
readonly HOSTNAMES="lgtm.local grafana.lgtm.local ipfs.lgtm.local"
readonly HOSTS_MARKER="# ft_lgtm"

install_packages() {
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ca-certificates curl jq >/dev/null
}

# Current only when every pinned package is fully installed at its version and held, and the daemon runs.
docker_is_current() {
  local package held
  held=$(apt-mark showhold) || return 1
  for package in "${DOCKER_PACKAGES[@]}"; do
    [[ $(dpkg-query -W -f '${db:Status-Status} ${Version}' "${package%%=*}" 2>/dev/null) == "installed ${package#*=}" ]] ||
      return 1
    grep -qxF -- "${package%%=*}" <<<"$held" || return 1
  done
  systemctl is-active --quiet docker
}

install_docker() (
  if docker_is_current; then
    echo "Docker Engine already installed and running"
    exit 0
  fi
  download=$(mktemp -d)
  trap 'rm -rf "$download"' EXIT
  curl -fsSL -o "$download/docker.asc" https://download.docker.com/linux/ubuntu/gpg
  (cd "$download" && printf '%s  docker.asc\n' "$DOCKER_KEY_SHA256" | sha256sum -c --quiet -)
  sudo install -D -m 644 "$download/docker.asc" /etc/apt/keyrings/docker.asc
  echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] $DOCKER_REPOSITORY" |
    sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --allow-downgrades --allow-change-held-packages \
    "${DOCKER_PACKAGES[@]}" >/dev/null
  sudo apt-mark hold "${DOCKER_PACKAGES[@]%%=*}" >/dev/null
)

k3s_is_current() {
  command -v k3s >/dev/null && [[ $(k3s --version | head -1) == "k3s version $K3S_VERSION "* ]] &&
    systemctl is-active --quiet k3s
}

install_k3s() (
  if k3s_is_current; then
    echo "k3s $K3S_VERSION already installed and running"
    exit 0
  fi
  download=$(mktemp -d)
  trap 'rm -rf "$download"' EXIT
  curl -fsSL -o "$download/k3s" "https://github.com/k3s-io/k3s/releases/download/$K3S_VERSION/k3s"
  curl -fsSL -o "$download/install.sh" "https://raw.githubusercontent.com/k3s-io/k3s/$K3S_VERSION/install.sh"
  (cd "$download" && printf '%s  k3s\n%s  install.sh\n' "$K3S_BINARY_SHA256" "$K3S_INSTALLER_SHA256" | sha256sum -c --quiet -)
  sudo install -m 755 "$download/k3s" /usr/local/bin/k3s
  sudo env INSTALL_K3S_SKIP_DOWNLOAD=true sh "$download/install.sh"
)

wait_for_node() {
  sudo k3s kubectl wait --for=create --timeout=120s "node/$(hostname)"
  sudo k3s kubectl wait --for=condition=Ready --timeout=120s nodes --all
}

set_hosts() {
  local entries
  entries=$(grep -v "$HOSTS_MARKER\$" /etc/hosts)
  printf '%s\n%s %s %s\n' "$entries" "$INGRESS_ADDRESS" "$HOSTNAMES" "$HOSTS_MARKER" | sudo tee /etc/hosts.ft_lgtm >/dev/null
  sudo mv /etc/hosts.ft_lgtm /etc/hosts
}

main() {
  install_packages
  install_docker
  sudo apt-get clean
  install_k3s
  wait_for_node
  set_hosts
}

main
