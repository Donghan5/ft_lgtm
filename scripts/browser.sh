#!/bin/bash
# Runs on the host, not in the VM: opens the sites in Firefox without root. Firefox goes through an SSH SOCKS proxy into
# the VM, whose /etc/hosts holds the three hostnames (make adds them), so the host's hosts file is never touched.
#   scripts/browser.sh [url]    default http://lgtm.local
# A separate profile keeps the usual browsing direct. The proxy started here stops when Firefox closes.
set -euo pipefail
cd "$(dirname "$0")/.."

readonly URL=${1:-http://lgtm.local}
readonly PROXY_PORT=${LGTM_PROXY_PORT:-1080}
# The Firefox snap (Ubuntu's /usr/bin/firefox is a wrapper around it) has a private /tmp and cannot read hidden
# directories of $HOME, so its profile goes under the snap's own directory.
if [[ -x /snap/bin/firefox ]]; then
  readonly DEFAULT_PROFILE=$HOME/snap/firefox/common/lgtm-firefox
else
  readonly DEFAULT_PROFILE=/tmp/lgtm-firefox-$USER
fi
readonly PROFILE=${LGTM_FIREFOX_PROFILE:-$DEFAULT_PROFILE}
readonly PROXY_WAIT=20

proxy_listens() {
  (exec 3<>"/dev/tcp/127.0.0.1/$PROXY_PORT") 2>/dev/null
}

# The proxy answers for the VM only if lgtm.local resolves and responds through it.
proxy_reaches_vm() {
  curl -s -o /dev/null --max-time 5 --socks5-hostname "127.0.0.1:$PROXY_PORT" http://lgtm.local/
}

start_proxy() {
  vagrant ssh -- -N -D "127.0.0.1:$PROXY_PORT" -o ExitOnForwardFailure=yes &
  proxy_pid=$!
  trap 'kill "$proxy_pid" 2>/dev/null || true' EXIT
  local deadline=$((SECONDS + PROXY_WAIT))
  until proxy_listens; do
    if ((SECONDS >= deadline)) || ! kill -0 "$proxy_pid" 2>/dev/null; then
      echo "the SOCKS proxy did not start: is the VM running (vagrant status)?" >&2
      exit 1
    fi
    sleep 1
  done
}

write_profile() {
  mkdir -p "$PROFILE"
  cat >"$PROFILE/user.js" <<EOF
user_pref("network.proxy.type", 1);
user_pref("network.proxy.socks", "127.0.0.1");
user_pref("network.proxy.socks_port", $PROXY_PORT);
user_pref("network.proxy.socks_version", 5);
user_pref("network.proxy.socks_remote_dns", true);
user_pref("browser.shell.checkDefaultBrowser", false);
EOF
}

main() {
  command -v firefox >/dev/null || { echo "firefox not found" >&2; exit 1; }
  if proxy_listens; then
    echo "Using the SOCKS proxy already on 127.0.0.1:$PROXY_PORT"
  else
    start_proxy
  fi
  if ! proxy_reaches_vm; then
    echo "lgtm.local does not answer through 127.0.0.1:$PROXY_PORT: run make inside the VM first," >&2
    echo "or free the port / set LGTM_PROXY_PORT if another program holds it" >&2
    exit 1
  fi
  write_profile
  echo "Opening $URL (profile $PROFILE); close Firefox to stop the proxy"
  firefox --no-remote --profile "$PROFILE" "$URL"
}

main
