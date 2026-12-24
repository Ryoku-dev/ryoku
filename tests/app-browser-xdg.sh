#!/usr/bin/env bash
# Change the real XDG browser twice in one session. Only synthetic desktop
# entries and argv recorders are visible to the launcher, including on failure.
set -euo pipefail

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
if [[ ${1:-} != --session ]]; then
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  mkdir -p "$work"/{home,run,config,data/applications,share,bin}
  chmod 700 "$work/run"
  # No installed D-Bus services may auto-start from this test.
  cat >"$work/bus.conf" <<'BUS'
<busconfig><type>session</type><listen>unix:tmpdir=/tmp</listen><auth>EXTERNAL</auth>
<policy context="default"><allow send_destination="*"/><allow receive_sender="*"/><allow own="*"/></policy></busconfig>
BUS
  env -i PATH=/usr/bin:/bin HOME="$work/home" QA_WORK="$work" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/config" XDG_CONFIG_DIRS="$work/config" \
    XDG_DATA_HOME="$work/data" XDG_DATA_DIRS="$work/share" XDG_CURRENT_DESKTOP=X-Generic \
    GDK_BACKEND=wayland GSETTINGS_BACKEND=memory GIO_USE_VFS=local GTK_USE_PORTAL=0 NO_AT_BRIDGE=1 \
    DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-system-bus" \
    dbus-run-session --config-file="$work/bus.conf" -- bash "$here/app-browser-xdg.sh" --session
  exit
fi

work=$QA_WORK
launcher="$here/../ryoku/shell/scripts/ryoku-app"
export WAYLAND_DISPLAY=ryoku-xdg-test
weston --no-config --backend=headless-backend.so --shell=kiosk-shell.so \
  --socket="$WAYLAND_DISPLAY" --log="$work/weston.log" &
compositor=$!
trap 'kill "$compositor" 2>/dev/null || true; wait "$compositor" 2>/dev/null || true' EXIT
for ((i = 0; i < 200; i++)); do
  [[ ! -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]] || break
  kill -0 "$compositor" 2>/dev/null || break
  sleep 0.05
done
[[ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]] || { cat "$work/weston.log" >&2; exit 1; }

# Only these system helpers are on the launcher's PATH, never a real browser.
for tool in sh awk basename cat cut dirname env gio grep gtk-launch head jq mv \
    readlink realpath sed tail tr xdg-mime xdg-open; do
  path=$(command -v "$tool")
  ln -s "$path" "$work/bin/$tool"
done
cat >"$work/bin/ryoku-xdg-recorder" <<'RECORDER'
#!/bin/sh
printf '%s\0' "${0##*/}" "$@" >"$QA_WORK/result.$$"
mv "$QA_WORK/result.$$" "$QA_WORK/result"
RECORDER
chmod +x "$work/bin/ryoku-xdg-recorder"
ln -s ryoku-xdg-recorder "$work/bin/firefox"
export PATH="$work/bin:$PATH"

for choice in A B; do
  cat >"$XDG_DATA_HOME/applications/org.ryoku.Test$choice.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Test browser $choice
Exec=ryoku-xdg-recorder --profile "$choice Профиль & QA" %U
MimeType=text/html;x-scheme-handler/http;x-scheme-handler/https;x-scheme-handler/about;x-scheme-handler/unknown;
DESKTOP
done
update-desktop-database "$XDG_DATA_HOME/applications"

expect_launch() {
  local choice=$1 i
  shift
  printf '%s\0' ryoku-xdg-recorder --profile "$choice Профиль & QA" "$@" >"$work/expected"
  rm -f "$work/result"
  local args=(browser)
  if (( $# )); then args+=(-- "$@"); fi
  PATH="$work/bin" "$launcher" "${args[@]}"
  # GTK can return before the desktop entry's process has run.
  for ((i = 0; i < 100; i++)); do
    [[ ! -e "$work/result" ]] || break
    sleep 0.02
  done
  if ! cmp -s "$work/expected" "$work/result"; then
    printf 'wrong browser or argv after selecting %s\nexpected:\n' "$choice" >&2
    tr '\0' '\n' <"$work/expected" >&2
    if [[ -e "$work/result" ]]; then printf 'actual:\n' >&2; tr '\0' '\n' <"$work/result" >&2; fi
    return 1
  fi
}

for choice in A B; do
  desktop="org.ryoku.Test$choice.desktop"
  xdg-settings set default-web-browser "$desktop"
  [[ $(xdg-mime query default x-scheme-handler/https) == "$desktop" ]]
  expect_launch "$choice"
  expect_launch "$choice" 'https://example.invalid/a%20b?x=one%26two&y=2#anchor'
done
printf 'native XDG browser handover: ok\n'
