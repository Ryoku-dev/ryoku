#!/usr/bin/env bash
# Exercise the real install/recheck processes without a daemon, network or weights.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
source "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"
cp "$here/stage-scene-probe.qml" "$work/shell/probe.qml"
sed -i 's/return BusClient.run(line, cb, stdin);/console.log("PROBE-COMMAND", line);/' \
    "$work/Ryoku/Ui/Singletons/Bus.qml"
mkdir "$work/scripts"
cat >"$work/scripts/ryostage" <<'SCRIPT'
#!/usr/bin/env bash
set -eu
cd "$RYOKU_SHELL_DIR"
case $1 in
    models)
        printf '[{"id":"u2netp","installed":%s}]\n' "$(test -f cut && echo true || echo false)" ;;
    depth-check)
        printf '{"model":"small","models":[{"id":"small","installed":%s}]}\n' \
            "$(test -f depth && echo true || echo false)" ;;
    install)
        echo "$*" >> calls
        if [[ $SCENARIO != unverified ]]; then touch cut; fi ;;
    depth-install)
        echo "$*" >> calls
        touch depth ;;
    *) exit 1 ;;
esac
SCRIPT
chmod +x "$work/scripts/ryostage"

export QML2_IMPORT_PATH="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
export HOME="$work/home" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg"
export QT_QPA_PLATFORM=offscreen RYOKU_SHELL_DIR="$work"
for scenario in generate refresh switch unverified cancel close repair model; do
    rm -f "$work"/{cut,depth,calls}
    if [[ $scenario = repair ]]; then touch "$work/cut"; fi
    SCENARIO="$scenario" timeout 12 qs -p "$work/shell/probe.qml" >"$work/log" 2>&1 || true
    if ! grep -q 'SCENE-PASS' "$work/log"; then
        echo "stage-scene-probe: $scenario failed" >&2
        tail -50 "$work/log" >&2
        exit 1
    fi
    if [[ $scenario = generate || $scenario = refresh || $scenario = repair || $scenario = close ]]; then
        verb=generate
        if [[ $scenario = refresh ]]; then verb=refresh; fi
        diff -u <(printf '%s\n' 'install u2netp' 'depth-install --model small') "$work/calls"
        diff -u <(echo "stage $verb -- /tmp/probe wall.png") <(sed -n 's/.*PROBE-COMMAND stage /stage /p' "$work/log")
    else
        ! grep -q 'PROBE-COMMAND stage ' "$work/log" || exit 1
        if [[ $scenario != cancel ]]; then
            diff -u <(echo 'install u2netp') "$work/calls"
        fi
    fi
done
echo "stage-scene-probe: generation, regeneration, changed inputs, failed verification, cancellation, editor exit and repair passed"
