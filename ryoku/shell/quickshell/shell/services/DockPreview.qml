pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons
import shell.services

// Shared hover state for the dock's window-preview strip. The dock writes the
// hovered app class and the hovered icon's screen-centre on hover; each
// DockPreviewPopout (DockPreviewHost for the built-in dock, FrameMenuManager
// for frame bars) reads them to grow a live preview welded to that icon. Empty
// `hoveredClass` = nothing hovered, which lets the popout's own hover-grace
// melt it shut. Only the dock writes here, so a second dock instance on another
// rail simply retargets it.
Singleton {
    id: root

    // The app class currently hovered on the dock ("" = none). The popout shows
    // one live tile per open window of this class.
    property string hoveredClass: ""
    // Hovered icon centre, in global (screen) coordinates. The popout maps these
    // into its own space to weld the strip to the icon along the rail.
    property real gx: -1
    property real gy: -1
    // Whether gx/gy carry a real hovered icon position. Global X/Y can be
    // negative on a monitor left of or above the primary, so -1 cannot double
    // as the unset sentinel.
    property bool hasGeom: false
    // The rail edge the dock sits on ("left" | "right" | "top" | "bottom"), so
    // the strip grows off the correct side.
    property string edge: "left"
    // Depth (px, from the screen edge) a hovering dock reserves, so the preview
    // popout can clear it instead of overlapping. 0 for the thin frame rails.
    property real margin: 0

    // The output whose dock owns the current hover ("" = none). The strip is
    // hosted once per output, so only the popout on this output may open;
    // without it every output opens a copy, welded to the wrong icon.
    property string monitorName: ""
    // The owning dock's tag for the current hover ("builtin" or "rail:<edge>"),
    // so a pin started from the strip's own pin button is still cleared by the
    // dock that owns the icon if that dock goes away.
    property string hoverOrigin: ""

    // Per-output hold: the strip on that output is open, or the pointer is on
    // it. PreviewHold owns the map, so the logic lives in one place while this
    // preview keeps its own state.
    PreviewHold { id: holdMap }
    readonly property var holds: holdMap

    // Clear the hovered class, but only when that output owns the hover: a
    // dock on another output has already published its own hover by now, and
    // a stale leave must not erase it.
    function clearHover(monitor) {
        if (root.monitorName === String(monitor ?? "")) {
            root.hoveredClass = "";
            root.hasGeom = false;
        }
    }

    // Windows the strip can list for a class, matched the way the dock counts
    // them: through canonical ids, so a resolved or title-matched app (a
    // Quickshell app such as Ryoku Settings) lists its windows too. A class
    // whose only presence is a toplevel the daemon has not reported yet lists
    // none, so a click falls through to Dock.activate() and its direct
    // toplevel instead of opening an empty strip.
    function previewWindows(className) {
        if (className === "")
            return [];
        return (Wm.windows || []).filter(w => Dock.sameApp(Dock.classOf(w), className));
    }

    // Pinned preview strips, one per output: clicking the strip's pin button
    // toggles its strip open after the pointer leaves. Each record carries the
    // icon's geometry so that output's popout opens there without relying on
    // the global hover fields, and the owning dock's tag so a dock going away
    // clears only the pin it owns (the built-in dock and a rail dock can share
    // a monitor).
    property var pinned: ({})

    function togglePinned(monitor, className, gx, gy, edge, margin, origin) {
        const key = String(monitor ?? "");
        const cur = root.pinned[key];
        if (cur && cur.className === className) {
            root.unpin(key);
            return;
        }
        const next = Object.assign({}, root.pinned);
        next[key] = {
            className: String(className ?? ""),
            gx: gx,
            gy: gy,
            edge: String(edge ?? "left"),
            margin: Number(margin) || 0,
            origin: String(origin ?? "")
        };
        root.pinned = next;
    }

    function unpin(monitor) {
        const key = String(monitor ?? "");
        const cur = root.pinned[key];
        if (!cur)
            return;
        // Also drop the hover copy of that icon so clicking it again closes the
        // strip even while the pointer stays on the icon.
        if (root.monitorName === key && root.hoveredClass === cur.className) {
            root.hoveredClass = "";
            root.hasGeom = false;
        }
        const next = Object.assign({}, root.pinned);
        delete next[key];
        root.pinned = next;
    }
    // A dock clears only the pin it owns: one dock disappearing must not drop
    // another dock's strip on the same monitor.
    function unpinFrom(monitor, origin) {
        const key = String(monitor ?? "");
        const cur = root.pinned[key];
        if (!cur || cur.origin !== String(origin ?? ""))
            return;
        root.unpin(key);
    }
}
