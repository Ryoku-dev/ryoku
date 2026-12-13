#!/usr/bin/env bash
# Mirror imports without connecting an offscreen test to the live compositor.
prepare_probe_shell_tree() {
    local repo=$1 work=$2 child name
    local src="$repo/ryoku/shell/quickshell/shell"
    mkdir -p "$work/Ryoku" "$work/shell/modules" "$work/cfg/ryoku" "$work/home"
    install -d -m 0700 "$work/xdg"
    cp -r "$repo/ryoku/ui" "$work/Ryoku/Ui"
    cat >"$work/Ryoku/Ui/Singletons/Wm.qml" <<'EOF'
pragma Singleton
import Quickshell
Singleton {
    readonly property string focusedOutput: ""
    readonly property var outputs: []
    readonly property var caps: ({})
    function outputHasFullscreen(name) { return false; }
}
EOF
    ln -s "$repo/ryoku/shell/framebars" "$work/Ryoku/FrameBars"
    for child in "$src"/*; do
        name="$(basename "$child")"
        [[ "$name" == modules ]] && continue
        ln -s "$child" "$work/shell/$name"
    done
    for child in "$src/modules"/*; do
        ln -s "$child" "$work/shell/modules/$(basename "$child")"
    done
}
