import QtQuick
import Quickshell
import "../components"

// The wallpaper picker route (`ryoku-shell wallpaper-picker`): the picker
// chosen in Hub (kind `wallpaperPicker`), else Ryogami's own picker, its own
// program. Super+W runs `ryogami wallpaper ui`, which hands the toggle here
// while a picker is chosen; `ui builtin` reaches Ryogami's picker without that
// hand-off, so a choice still installing cannot bounce between the two.
// A chosen picker applies wallpapers through WallpaperApply.
Scope {
    id: root

    readonly property bool shown: host.usingContribution && host.shown

    function show(mon) {
        if (host.usingContribution)
            host.show(mon);
        else
            root.ryogamiPicker();
    }
    function hide() {
        if (host.usingContribution)
            host.hide();
    }
    function toggle(mon) {
        if (host.usingContribution)
            host.toggle(mon);
        else
            root.ryogamiPicker();
    }

    function ryogamiPicker() {
        Quickshell.execDetached(["ryogami", "wallpaper", "ui", "builtin"]);
    }

    ComponentHost {
        id: host
        kind: "wallpaperPicker"
        // Ryogami draws the built-in picker, so the shell holds nothing for it
        builtin: Component { Scope {} }
    }
}
