pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import ".."
import shell.services
import "../../../components"
import Ryoku.Ui.Singletons

// The dock's window-preview strip. Hovering a dock icon that has open windows
// grows this off the rail edge, welded to the icon, with one LIVE tile per
// window (a ScreencopyView of that toplevel). Clicking the icon pins the strip
// open after the pointer leaves, until the icon is clicked again. Click a tile
// to focus its window, the corner X to close it. It rides the shared Popout
// blob's own hover/pin model, driven by the DockPreview singleton the dock
// writes, so it never enters the menu state -- one instance per monitor, hosted
// by DockPreviewHost on its own overlay layer so the tiles stay clickable over
// the desktop.
Popout {
    id: root

    required property string monitorName

    // ---- layout ------------------------------------------------------------
    readonly property real pad: 12 * root.s
    readonly property real tileW: 184 * root.s
    readonly property real previewH: 112 * root.s
    readonly property real titleH: 15 * root.s
    readonly property real headerH: 18 * root.s
    readonly property real tileGap: 8 * root.s
    readonly property real tileH: previewH + 4 * root.s + titleH

    // ---- model: the shown class's mapped windows ----------------------------
    // `cls` is the LIVE class (hover wins, else this monitor's pinned app); it
    // drives open/close. `shownClass` latches the last non-empty one so the
    // strip's content and size survive the close grace. Without it, leaving the
    // icon empties the window list and collapses the body -- and its input mask
    // -- out from under a pointer on its way onto the strip, so the popout
    // shuts the instant you reach for it.
    readonly property bool ownsHover: DockPreview.monitorName === root.monitorName
    readonly property string hoverCls: root.ownsHover ? DockPreview.hoveredClass : ""
    readonly property var pinRec: (DockPreview.pinned || {})[root.monitorName] || null
    readonly property bool pinActive: root.pinRec !== null
    readonly property string cls: root.hoverCls !== "" ? root.hoverCls
        : (root.pinRec ? root.pinRec.className : "")
    property string shownClass: ""
    onClsChanged: if (root.cls !== "") root.shownClass = root.cls;

    // Geometry comes from the hovered icon, else this output's pinned icon,
    // else the last geometry so the close melt retracts from where it stood.
    readonly property bool previewsEnabled: Dock.cfg("windowPreviews", true)
    readonly property real liveGx: root.hoverCls !== "" ? DockPreview.gx : (root.pinRec ? root.pinRec.gx : -1)
    readonly property real liveGy: root.hoverCls !== "" ? DockPreview.gy : (root.pinRec ? root.pinRec.gy : -1)
    readonly property string liveEdge: root.hoverCls !== "" ? DockPreview.edge : (root.pinRec ? root.pinRec.edge : "left")
    readonly property real liveMargin: root.hoverCls !== "" ? DockPreview.margin : (root.pinRec ? root.pinRec.margin : 0)
    property real shownGx: -1
    property real shownGy: -1
    property string shownEdge: "left"
    property real shownMargin: 0
    function syncGeom() {
        if (root.liveGx < 0)
            return;
        root.shownGx = root.liveGx;
        root.shownGy = root.liveGy;
        root.shownEdge = root.liveEdge;
        root.shownMargin = root.liveMargin;
    }
    onLiveGxChanged: root.syncGeom()
    onLiveGyChanged: root.syncGeom()
    onLiveEdgeChanged: root.syncGeom()
    onLiveMarginChanged: root.syncGeom()
    Component.onCompleted: root.syncGeom()

    // Every open window of the shown class, across all workspaces. A window on
    // a hidden workspace reports no live capture yet is real and reachable: it
    // falls back to the app icon tile and a focus click.
    function classWindows(className) {
        return className === "" ? [] : (Wm.windows || []).filter(w => w.appId === className);
    }
    function prunePin() {
        if (!root.pinRec) return;
        if (!root.previewsEnabled || Dock.countFor(root.pinRec.className) === 0)
            DockPreview.unpin(root.monitorName);
    }
    onPinRecChanged: { root.syncGeom(); root.prunePin(); }
    onPreviewsEnabledChanged: root.prunePin()
    Connections {
        target: Dock
        function onClientsChanged() { root.prunePin(); }
    }
    readonly property var windows: root.classWindows(root.shownClass)
    readonly property int n: root.windows.length
    // Tiles are keyed by window id so a title or focus update does not rebuild
    // every capture; each rebuild opens and closes compositor frames.
    readonly property var windowIds: root.windows.map(w => w.id)
    readonly property var windowById: {
        const byId = ({});
        for (const w of root.windows) byId[w.id] = w;
        return byId;
    }

    // desktop-entry app label + icon for the header / capture fallback.
    readonly property var entry: root.shownClass !== "" ? DesktopEntries.heuristicLookup(root.shownClass) : null
    readonly property string appLabel: (root.entry && root.entry.name) ? root.entry.name : root.shownClass
    readonly property string appIcon: (root.entry && root.entry.icon) ? Icons.path(root.entry.icon, true) : ""

    // ---- shared Popout wiring (hover- or pin-driven, welded to the rail) ----
    edge: root.shownEdge
    hoverOpen: false                 // no frame-edge band; the dock icon is the trigger
    closeDelay: 300                  // short close once the strip has been reached
    arrivalDelay: 1200              // enough time to cross from a separate dock surface
    edgeGap: root.shownMargin > 0 ? root.shownMargin : 10 * root.s
    radius: Theme.radiusWindow
    triggerHovered: root.hoverCls !== ""
    pinned: root.pinActive
    onHeldOpenChanged: DockPreview.holds.set(root.monitorName, root.heldOpen)
    Component.onDestruction: DockPreview.holds.set(root.monitorName, false)
    alongCenter: {
        // Hold the last icon's centre through the brief cls-empty tick on
        // icon-exit (so a switch between icons slides rather than snapping to a
        // sentinel); only the truly uninitialised state is -1.
        if (root.shownGx < 0)
            return -1;
        const p = root.mapFromGlobal(root.shownGx, root.shownGy);
        return (root.edge === "left" || root.edge === "right") ? p.y : p.x;
    }
    // Glide along the rail when switching between dock icons, but only while the
    // strip is already open -- a fresh open still appears directly at its icon
    // instead of flying in from the last one's position.
    Behavior on alongCenter {
        enabled: root.heldOpen
        NumberAnimation { duration: Motion.menuSlide; easing.type: Motion.menuSlideCurve }
    }
    openW: root.n > 0 ? (root.pad * 2 + root.n * root.tileW + (root.n - 1) * root.tileGap) : 0
    openH: root.n > 0 ? (root.pad * 2 + root.headerH + 6 * root.s + root.tileH) : 0

    PopoutCard { anchors.fill: parent }

    Column {
        anchors.fill: parent
        anchors.margins: root.pad
        spacing: 6 * root.s

        // header: app name + window count
        Item {
            width: parent.width
            height: root.headerH
            Text {
                id: nameLbl
                anchors { left: parent.left; verticalCenter: parent.verticalCenter }
                width: Math.max(0, parent.width - countLbl.width - 8 * root.s)
                text: root.appLabel
                color: Theme.onSurface
                font.family: Theme.fontPrimary
                font.pixelSize: 12 * root.s
                font.weight: Font.DemiBold
                elide: Text.ElideRight
            }
            Text {
                id: countLbl
                anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                text: root.n === 1 ? I18n.tr("1 window") : I18n.tr("%1 windows").arg(root.n)
                color: Theme.onSurfaceVariant
                font.family: Theme.fontPrimary
                font.pixelSize: 10 * root.s
            }
        }

        // one live tile per window
        Row {
            spacing: root.tileGap
            Repeater {
                model: ScriptModel { values: root.windowIds }
                delegate: Item {
                    id: tile
                    required property string modelData
                    readonly property var win: root.windowById[tile.modelData] ?? null
                    // Set by the X: the capture stops asking for frames, then the
                    // window closes, so no request lands on a window already gone.
                    property bool closing: false
                    readonly property bool hasCapture: !!(tile.win && tile.win.toplevel)
                    // A handle is not a capture. Frames only arrive where the
                    // compositor offers a window-copy protocol, and a window on a
                    // hidden workspace never renders, so the tile must follow real
                    // content: keyed on the handle alone the empty view paints its
                    // surfaceContainer as a black box.
                    readonly property bool shown: tile.hasCapture && sc.hasContent
                    width: root.tileW
                    height: root.tileH

                    Rectangle {
                        id: frame
                        width: root.tileW
                        height: root.previewH
                        radius: 6 * root.s
                        color: Theme.surfaceContainer
                        border.width: Theme.borderWidth
                        border.color: previewHov.hovered ? Theme.primary : Theme.outline
                        clip: true

                        ScreencopyView {
                            id: sc
                            anchors.fill: parent
                            anchors.margins: Theme.borderWidth
                            captureSource: tile.hasCapture ? tile.win.toplevel : null // qmllint disable unresolved-type
                            live: root.prog > 0.004 && !tile.closing
                            visible: tile.shown
                        }
                        Image {
                            anchors.centerIn: parent
                            width: 40 * root.s
                            height: 40 * root.s
                            visible: !tile.shown && root.appIcon !== ""
                            source: root.appIcon
                            sourceSize.width: width
                            sourceSize.height: height
                            smooth: true
                            asynchronous: true
                        }

                        HoverHandler { id: previewHov; cursorShape: Qt.PointingHandCursor }
                        MouseArea {
                            anchors.fill: parent
                            acceptedButtons: Qt.LeftButton
                            // Focus the specific window so a tile for a window on
                            // another workspace switches to it; the provider handles
                            // the unmapped (hidden) case. A tile click closes a
                            // pinned strip, leaving hover previews alone.
                            onClicked: {
                                Wm.focusWindow(tile.modelData);
                                if (root.pinActive && root.cls === root.pinRec.className)
                                    DockPreview.unpin(root.monitorName);
                            }
                        }

                        // close (X), revealed on hover of the tile
                        Rectangle {
                            anchors { top: parent.top; right: parent.right; margins: 5 * root.s }
                            width: 18 * root.s
                            height: 18 * root.s
                            radius: width / 2
                            visible: previewHov.hovered || closeHov.hovered
                            color: closeHov.hovered ? Theme.error : Qt.rgba(0, 0, 0, 0.5)
                            GlyphIcon {
                                anchors.centerIn: parent
                                width: 11 * root.s
                                height: width
                                name: "close"
                                stroke: 2
                                color: "white"
                            }
                            HoverHandler { id: closeHov; cursorShape: Qt.PointingHandCursor }
                            MouseArea {
                                anchors.fill: parent
                                // The X closes the window.
                                onClicked: {
                                    tile.closing = true;
                                    closeTimer.restart();
                                }
                            }
                        }
                    }

                    Text {
                        anchors { top: frame.bottom; topMargin: 4 * root.s; horizontalCenter: frame.horizontalCenter }
                        width: root.tileW
                        text: (tile.win && tile.win.title) || root.appLabel
                        color: Theme.onSurfaceVariant
                        font.family: Theme.fontPrimary
                        font.pixelSize: 10 * root.s
                        elide: Text.ElideRight
                        horizontalAlignment: Text.AlignHCenter
                    }

                    Timer {
                        id: closeTimer
                        interval: 150
                        onTriggered: Wm.closeWindow(tile.modelData)
                    }
                }
            }
        }
    }
}
