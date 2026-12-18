#!/usr/bin/env bash
# The AI usage pill starts its collector only while a pill is shown, and says
# when none is installed. Its collectors left with Rashin, so the pill kept
# starting a unit that no longer existed and showed old numbers forever (#1150).
#
#   bash tests/ai-usage-collector.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# The ryoku-shell package carries the collectors on every init, and the unit
# the pill starts on systemd. Stand-in binaries keep this from building Go.
mkdir -p "$tmp/build"
for b in ryoku-shell ryoku-livewall ryoget ryoseek; do printf '#!/bin/sh\n' > "$tmp/build/$b"; done
for init in systemd runit; do
    RYOKU_SRC="$root" RYOKU_BUILD_DIR="$tmp/build" \
        sh "$root/release/packages/ryoku-shell/payload.sh" install "$tmp/$init" "$init"
    for b in ryoku-ai-usage claude-usage codex-usage opencode-usage grok-usage; do
        [[ -x $tmp/$init/usr/bin/$b ]] || { echo "FAIL: ryoku-shell ($init) does not ship $b" >&2; exit 1; }
    done
done
[[ -f $tmp/systemd/usr/lib/systemd/user/ryoku-ai-usage.service ]] \
    || { echo "FAIL: ryoku-shell does not ship ryoku-ai-usage.service" >&2; exit 1; }
echo "ai-usage-collector: the shell package ships the collectors"

command -v qs >/dev/null 2>&1 || { echo "ai-usage-collector: SKIP the pill probe (no quickshell)"; exit 0; }
mkdir -p "$tmp/imports/Ryoku" "$tmp/bin" "$tmp/home/.cache" "$tmp/config" "$tmp/state" "$tmp/data" "$tmp/runtime"
chmod 700 "$tmp/runtime"
cp -R "$root/ryoku/ui" "$tmp/imports/Ryoku/Ui"
: > "$tmp/calls"
printf '0' > "$tmp/code"
# Stands in for ryoku-host: a start is logged, and a working collector writes
# a cache the way claude-usage does.
cat > "$tmp/bin/ryoku-host" <<SH
#!/bin/sh
printf '%s\n' "\$*" >> "$tmp/calls"
code=\$(cat "$tmp/code")
[ "\$code" = 0 ] && printf '{"5h-utilization": 0.25, "5h-reset": 0}\n' > "$tmp/home/.cache/claude-usage.json"
exit "\$code"
SH
chmod +x "$tmp/bin/ryoku-host"
cp "$root/tests/ai-usage-collector.qml" "$tmp/shell.qml"

env -u WAYLAND_DISPLAY -u DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE -u NIRI_SOCKET -u DBUS_SESSION_BUS_ADDRESS \
    LC_ALL=C LANG=C LANGUAGE=C \
    PATH="$tmp/bin:$PATH" HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \
    XDG_CACHE_HOME="$tmp/home/.cache" XDG_DATA_HOME="$tmp/data" XDG_RUNTIME_DIR="$tmp/runtime" \
    PROBE_CALLS="$tmp/calls" PROBE_CODE_FILE="$tmp/code" \
    PROBE_PILL="$root/ryoku/shell/quickshell/shell/subshells/orpheus/qml/modules/Ai.qml" \
    QT_QPA_PLATFORM=offscreen QS_DISABLE_CRASH_HANDLER=1 \
    QML_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML_IMPORT_PATH:-}" \
    QML2_IMPORT_PATH="$tmp/imports:$root/ryoku/shell/quickshell:${QML2_IMPORT_PATH:-}" \
    timeout 60s qs -p "$tmp/shell.qml" > "$tmp/output" 2>&1 || true
grep -a 'PROBE:' "$tmp/output" || tail -20 "$tmp/output"
grep -qa 'FAIL:' "$tmp/output" && exit 1
grep -qa 'PASS:' "$tmp/output" || exit 1
grep -qxF 'svc --user start ryoku-ai-usage.service' "$tmp/calls" \
    || { echo "FAIL: the pill did not start ryoku-ai-usage.service" >&2; exit 1; }
echo "ai-usage-collector: ok"
