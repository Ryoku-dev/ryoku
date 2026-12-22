#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# shellcheck source=installation/backend/lib/deploy.sh
source "$repo/installation/backend/lib/deploy.sh"

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
RYOKU_USERNAME=tester
RYOKU_TARGET_CHROOT=record_chroot
log() { :; }
record_chroot() {
  printf '%s\n' "$@" >>"$calls"
  return "$xdg_status"
}

check_browser() (
  local choice=$1 installed=$2 expected=$3 existing=${4:-0} xdg_status=${5:-0}
  local target apps store calls
  target=$(mktemp -d "$tmp/target.XXXXXX")
  apps=$target/usr/share/applications
  store=$target/home/tester/.config/ryoku/desktop.json
  calls=$target/calls
  mkdir -p "$apps"
  if [[ -n $installed ]]; then touch "$apps/$installed"; fi
  if [[ $existing == 1 ]]; then
    mkdir -p "${store%/*}"
    printf '%s\n' '{"desktop":{"apps":{"browser":"my-browser --private", "terminal":"my-term"}}}' >"$store"
    cp "$store" "$target/original"
  fi

  RYOKU_BROWSER=$choice ryoku_default_browser "$target"
  if [[ -n $expected ]]; then
    diff -u <(printf '%s\n' "$target" runuser -u tester -- env HOME=/home/tester USER=tester LOGNAME=tester \
      xdg-mime default "$expected" x-scheme-handler/http x-scheme-handler/https text/html) "$calls"
  else
    [[ ! -e $calls ]] || { printf 'unexpected chroot for %s\n' "$choice" >&2; return 1; }
  fi
  if [[ $existing == 1 ]]; then
    cmp "$store" "$target/original"
  else
    [[ ! -e $store ]] || { printf 'browser choice created %s\n' "$store" >&2; return 1; }
  fi
)

check_browser '' firefox.desktop firefox.desktop
check_browser chromium chromium.desktop chromium.desktop 1
for desktop in zen.desktop zen-browser.desktop app.zen_browser.zen.desktop; do
  check_browser zen "$desktop" "$desktop"
done
check_browser none firefox.desktop '' 1
check_browser zen firefox.desktop ''
check_browser firefox firefox.desktop firefox.desktop 1 1

printf 'installer browser choices seed only XDG: ok\n'
