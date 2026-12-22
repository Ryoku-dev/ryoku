#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/Ryoku" "$work/bin" "$work/run"
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
mkdir -p "$work/qml"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"

# Settings asks its backends for settings and remembers the last page; stub
# them so the probe never reads or writes the real configuration.
for tool in ryoku-hub ryoku ryoku-shell ryostore ryogami; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done

run_probe() {
    cp "$here/$1.qml" "$work/hub/probe.qml"
    env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY RYOKU_HUB_START="${HUB_START:-}" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$work/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/no-bus" \
    PATH="$work/bin:$PATH" \
    XDG_RUNTIME_DIR="$work/run" \
    XDG_CONFIG_HOME="$work/config" \
    XDG_STATE_HOME="$work/state" \
    XDG_CACHE_HOME="$work/cache" \
    QT_QPA_PLATFORM=offscreen \
    QML_XHR_ALLOW_FILE_READ=1 \
    QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
        timeout 30 qs -p "$work/hub/probe.qml" >"$work/log" 2>&1 || true
    if ! grep -q "$2" "$work/log" || grep -qE "WM-FLOW-FAILED|TypeError:|ReferenceError:" "$work/log"; then
        sed -n '1,140p' "$work/log"
        exit 1
    fi
}

run_probe hub-pages-probe HUB-PAGES-PROBE-PASS
LITHIC_DESIGN=material run_probe hub-sidebar-probe HUB-SIDEBAR-PASS

cat >"$work/bin/ryoku-hub" <<'EOF'
#!/bin/bash
case "$*" in
  'desktop get')
    if [[ ! -f "$XDG_RUNTIME_DIR/desktop-read" ]]; then
      touch "$XDG_RUNTIME_DIR/desktop-read"
      exit 1
    elif [[ ! -f "$XDG_RUNTIME_DIR/desktop-retry" ]]; then
      touch "$XDG_RUNTIME_DIR/desktop-retry"
      echo '[]'
      exit 0
    fi
    echo '{"desktop":{"appearance":{"rounding":9}}}' ;;
  'desktop schema') echo '[]' ;;
esac
EOF
run_probe hub-navigation-probe HUB-NAV-PASS
HUB_START=binder run_probe hub-navigation-probe HUB-NAV-PASS

cat >"$work/bin/ryoku" <<'EOF'
#!/bin/bash
case "$*" in
  version)
    if [[ -f "$XDG_RUNTIME_DIR/first-read" ]]; then
      echo v2.0.0
    else
      touch "$XDG_RUNTIME_DIR/first-read"
      echo v1.1.1
    fi ;;
  'version --branch') echo 'unstable-dev · abc1234' ;;
esac
EOF
LANG=C.UTF-8 run_probe version-probe VERSION-PROBE-PASS

cat >"$work/bin/ryoku-hub" <<'EOF'
#!/bin/bash
case "$*" in
  'wm list')
    echo '[
      {"name":"current","active":true,"selectable":true,"installed":true},
      {"name":"sample","active":false,"installed":false,"deployed":false,"selectable":true,"requiresUpgrade":true},
      {"name":"fresh","active":false,"installed":false,"deployed":false,"selectable":true},
      {"name":"local","active":false,"installed":true,"deployed":true,"selectable":true},
      {"name":"missing","active":false,"selectable":false}
    ]';;
  'wm preview sample'|'wm preview fresh')
    upgrade=false
    [[ $3 = sample ]] && upgrade=true
    printf '{"target":"%s","active":"current","selectable":true,"installed":false,"deployed":false,"requiresUpgrade":%s,"keybindCount":7,"reclaim":{"removable":true,"count":3,"size":15000000}}\n' "$3" "$upgrade";;
esac
EOF
run_probe window-manager-flow-probe WM-FLOW-PASS
echo "hub-pages-probe: Settings pages load, version labels match the build and window manager installs require confirmation"

cat >"$work/bin/ryoku-hub" <<'EOF'
#!/bin/bash
cd "$XDG_RUNTIME_DIR" || exit 1
case "$*" in
  'svc --user enable --now ryoku-hub-mobile.service') touch serving ;;
  'svc --user disable --now ryoku-hub-mobile.service') rm -f serving invite ;;
  'svc --user is-enabled ryoku-hub-mobile.service') [[ -e serving ]] ;;
  'mobile status')
    running=false pairing=false clipboard=true preview=true locked=false networks='[]'
    [[ -e serving ]] && running=true
    [[ -e invite ]] && pairing=true
    [[ -e hidden ]] && preview=false
    if [[ -e denied ]]; then
        clipboard=false
        networks='[{"kind":"tailscale","host":"100.64.0.8"},{"kind":"lan","host":"192.168.1.22"}]'
    fi
    [[ -e offline ]] && networks='[{"kind":"lan","host":"192.168.1.22"}]'
    [[ -e locked-control ]] && locked=true
    printf '{"name":"Test","running":%s,"pairing":%s,"clipboard":%s,"preview":%s,"networks":%s,"controls":true,"devices":[{"id":"phone-a","name":"A long phone name that should wrap without pushing the switch out of its settings row","lockedControls":%s},{"id":"phone-b","name":"B"}]}\n' \
        "$running" "$pairing" "$clipboard" "$preview" "$networks" "$locked" ;;
  'mobile allow lockedControls on phone-a') touch locked-control ;;
  'mobile allow lockedControls off phone-a') rm -f locked-control ;;
  'mobile allow lockedControls on phone-b') echo 'Unlock the desktop first' >&2; exit 1 ;;
  'mobile allow clipboard off') touch denied ;;
  'mobile allow preview off') touch hidden ;;
  'mobile pair --host 192.168.1.22'|'mobile pair --host 100.64.0.8')
    [[ ! -e invite ]] || exit 1
    touch invite
    [[ "$4" = 100.64.0.8 ]] && touch offline
    printf '{"uri":"%s","expires":%s}\n' "$4" "$(( $(date +%s) + 120 ))" ;;
  'mobile cancel') rm -f invite ;;
  *) exit 1 ;;
esac
EOF
ln -s ryoku-hub "$work/bin/ryoku-host"
run_probe mobile-link-probe MOBILE-LINK-PASS
[[ ! -e "$work/run/serving" && ! -e "$work/run/invite" && -e "$work/run/denied" ]]
[[ -e "$work/run/hidden" && -e "$work/run/offline" && ! -e "$work/run/locked-control" ]]
echo "hub-pages-probe: phone permissions, locked controls, LAN and Tailscale selection, expiry and pairing cancellation passed"
