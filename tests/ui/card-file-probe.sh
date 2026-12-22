#!/usr/bin/env bash
# The card file warning sheet and the add flow, offscreen, in an isolated profile. Set
# CARD_PROBE_SHOTS=<folder> to leave pictures of the sheet there.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{bin,qml,home,run,cache,data,state,config,Ryoku}
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/card-file-probe.qml" "$work/hub/Probe.qml"
cp "$here/card-file-fixture.json" "$work/card-file-fixture.json"

# A stand-in ryoku-hub: it answers a check with the fixture, logs every call, and records the
# QR text it read from stdin so the probe can tell stdin from argv.
cat >"$work/bin/ryoku-hub" <<'STUB'
#!/usr/bin/env bash
log="$CARD_PROBE_DIR/hub.log"
echo "argv: $*" >>"$log"
case "$1 $2" in
  "cardfile check")
    echo "stdin:$(cat)" >>"$log"
    python3 -c "
import json,sys
d=json.load(open('$CARD_PROBE_DIR/card-file-fixture.json'))['good']
d['sha256']='9f2c'+'0'*60
print(json.dumps(d))" ;;
  "cardfile accept")
    echo "stdin:$(cat)" >>"$log"
    echo '{"ok":true,"cardId":"1fdd1c6f81af6ace","rendered":true}' ;;
  *) echo '{}' ;;
esac
STUB
for tool in ryoku ryoku-shell ryostore ryoku-host xdg-open wl-copy; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$work/bin/$tool"
done
# the scan must hand its text over on stdout: the clipboard is saved to a history file
printf '#!/usr/bin/env bash\n[[ $* == --print ]] && echo "ryocard:2:%s"\n' "$(printf 'A%.0s' {1..60})" >"$work/bin/ryoku-cmd-qr-scan"
printf '#!/usr/bin/env bash\nexit 1\n' >"$work/bin/wl-paste"
chmod +x "$work/bin/"*

env -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u WAYLAND_DISPLAY -u DISPLAY \
    PATH="$work/bin:$PATH" HOME="$work/home" XDG_RUNTIME_DIR="$work/run" \
    XDG_CONFIG_HOME="$work/config" XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" \
    XDG_CACHE_HOME="$work/cache" QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    LC_ALL=C.UTF-8 QML_XHR_ALLOW_FILE_READ=1 QML_DISABLE_DISK_CACHE=1 \
    CARD_PROBE_DIR="$work" CARD_PROBE_SHOTS="${CARD_PROBE_SHOTS:-}" \
    QML2_IMPORT_PATH="$work/qml:$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
    timeout -k 2 90 dbus-run-session -- qs -p "$work/hub/Probe.qml" >"$work/log" 2>&1 || {
        cat "$work/log"
        exit 1
    }
if grep -Eq 'TypeError|ReferenceError|Binding loop|CARD-FILE-FAIL' "$work/log" || ! grep -q CARD-FILE-PASS "$work/log"; then
    cat "$work/log"
    exit 1
fi
grep CARD-FILE-PASS "$work/log"
