import QtQuick
import Quickshell
import shell.services
import "../components"

// The cheatsheet route (Super+K, `ryoku-shell cheatsheet`): the cheatsheet
// chosen in Hub (kind `cheatsheet`), else Kit, the separate on-demand program.
// A bar style that owns the cheatsheet answers the bind itself, so Kit stays
// shut for it. Nothing loads here until a cheatsheet is chosen.
Scope {
    id: root

    readonly property bool shown: host.usingContribution && host.shown

    function show(mon) {
        if (host.usingContribution)
            host.show(mon);
        else if (!Shells.owns("cheatsheet"))
            ShellState.openKit(mon);
    }
    function hide() {
        if (host.usingContribution)
            host.hide();
        else
            ShellState.closeKit();
    }
    function toggle(mon) {
        if (host.usingContribution)
            host.toggle(mon);
        else if (!Shells.owns("cheatsheet"))
            ShellState.toggleKit(mon);
    }

    ComponentHost {
        id: host
        kind: "cheatsheet"
        // Kit runs as its own program, so the shell holds nothing for it
        builtin: Component { Scope {} }
    }
}
