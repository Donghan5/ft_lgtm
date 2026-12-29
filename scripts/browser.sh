#!/bin/bash
# Runs on the host, not in the VM: opens the sites in Firefox, Chrome or Chromium without root and without the host's hosts
# file. The browser itself sends the three hostnames to the VM; every other site stays direct.
#   scripts/browser.sh [url]    default http://lgtm.local
# LGTM_BROWSER=<command> selects the browser; without it the first one installed is used.
set -euo pipefail

readonly URL=${1:-http://lgtm.local}
readonly VM_IP=192.168.56.10

find_browser() {
  local candidate
  for candidate in ${LGTM_BROWSER:-firefox google-chrome google-chrome-stable chromium chromium-browser}; do
    if command -v "$candidate" >/dev/null; then
      echo "$candidate"
      return
    fi
  done
  return 1
}

# Firefox has no option to map a hostname, so a proxy rule sends the hostnames to the ingress, which also answers requests
# in proxy form.
open_firefox() {
  local profile=/tmp/lgtm-firefox-$USER
  # The Firefox snap has a private /tmp and cannot read hidden directories of $HOME.
  if [[ -x /snap/bin/firefox ]]; then profile=$HOME/snap/firefox/common/lgtm-firefox; fi
  mkdir -p "$profile"
  cat >"$profile/user.js" <<EOF
user_pref("network.proxy.type", 2);
user_pref("network.proxy.autoconfig_url", "data:,function FindProxyForURL(url, host) { return dnsDomainIs('.' + host, '.lgtm.local') ? 'PROXY $VM_IP:80' : 'DIRECT'; }");
user_pref("browser.shell.checkDefaultBrowser", false);
EOF
  "$1" --no-remote --profile "$profile" "$URL"
}

open_chrome() {
  "$1" --user-data-dir="/tmp/lgtm-chrome-$USER" --no-first-run --no-default-browser-check \
    --host-resolver-rules="MAP lgtm.local $VM_IP, MAP *.lgtm.local $VM_IP" "$URL"
}

if [[ -z ${DISPLAY:-}${WAYLAND_DISPLAY:-} ]] || ! browser=$(find_browser); then
  echo "No browser or no display: open $URL as described in README.md"
  exit
fi

echo "Opening $URL in $browser"
if [[ $browser == *firefox* ]]; then open_firefox "$browser"; else open_chrome "$browser"; fi
