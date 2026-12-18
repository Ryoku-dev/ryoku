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
// window (a ScreencopyView of that toplevel). The header's pin button keeps
// the strip open after the pointer leaves, until it is unpinned; clicking the
// icon of a pinned preview closes it and focuses the app. Click a tile to
// focus its window, the corner X to close it. It rides the shared Popout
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
    // `cls` is the LIVE class -- the hovered icon, else a hovered strip the
    // pointer is still reaching or using, else this monitor's pinned app -- and
    // drives open/close. `shownClass` latches the last non-empty one so the
    // strip's content and size survive the close grace and a walk from icon to
    // pin button. Without the hover latch, an existing pin would snap the strip
    // back to its own app the moment the pointer left a second icon, so that
    // icon's preview could never be pinned. Leaving the strip (or never
    // reaching it) drops the latch and restores the pinned app.
    readonly property bool ownsHover: DockPreview.monitorName === root.monitorName
    readonly property string hoverCls: root.ownsHover ? DockPreview.hoveredClass : ""
    readonly property var pinRec: (DockPreview.pinned || {})[root.monitorName] || null
    readonly property bool pinActive: root.pinRec !== null
    property bool hoverLatched: false
    readonly property string cls: root.hoverCls !== "" ? root.hoverCls
        : (root.hoverLatched ? root.shownClass
        : (root.pinRec ? root.pinRec.className : ""))
    property string shownClass: ""
    onClsChanged: if (root.cls !== "") root.shownClass = root.cls;
    Timer {
        id: hoverRelease
        interval: Math.max(root.closeDelay, root.arrivalDelay)
        onTriggered: root.releaseHover()
    }
    function releaseHover() {
        hoverRelease.stop();
        root.hoverLatched = false;
        root.hoverGeomSet = false;
    }
    onHoverClsChanged: {
        if (root.hoverCls !== "") {
            root.hoverLatched = true;
            hoverRelease.stop();
            root.syncGeom();
        } else if (!root.bodyHovered) {
            hoverRelease.restart();
        }
    }
    onBodyHoveredChanged: {
        if (root.bodyHovered) hoverRelease.stop();
        else if (root.hoverCls === "") root.releaseHover();
    }

    // Geometry follows the visible source: the hovered icon, the hover icon
    // held across the walk to the strip, else this output's pinned icon. Once
    // the hover latch drops, the pinned geometry takes back over.
    readonly property bool previewsEnabled: Dock.cfg("windowPreviews", true)
    readonly property bool pinShown: root.pinActive && root.pinRec.className === root.shownClass
    readonly property bool hovering: root.hoverCls !== ""
    property bool hoverGeomSet: false
    property real hoverGx: 0
    property real hoverGy: 0
    property string hoverEdge: "left"
    property real hoverMargin: 0
    readonly property real liveGx: root.hovering ? DockPreview.gx
        : (root.hoverLatched ? root.hoverGx : (root.pinRec ? root.pinRec.gx : 0))
    readonly property real liveGy: root.hovering ? DockPreview.gy
        : (root.hoverLatched ? root.hoverGy : (root.pinRec ? root.pinRec.gy : 0))
    readonly property string liveEdge: root.hovering ? DockPreview.edge
        : (root.hoverLatched ? root.hoverEdge : (root.pinRec ? root.pinRec.edge : "left"))
    readonly property real liveMargin: root.hovering ? DockPreview.margin
        : (root.hoverLatched ? root.hoverMargin : (root.pinRec ? root.pinRec.margin : 0))
    property real shownGx: 0
    property real shownGy: 0
    property string shownEdge: "left"
    property real shownMargin: 0
    property bool shownGeomSet: false
    function syncGeom() {
        if (root.hovering && DockPreview.hasGeom) {
            root.hoverGx = DockPreview.gx;
            root.hoverGy = DockPreview.gy;
            root.hoverEdge = DockPreview.edge;
            root.hoverMargin = DockPreview.margin;
            root.hoverGeomSet = true;
        }
        const valid = root.hovering ? DockPreview.hasGeom
            : (root.hoverLatched ? root.hoverGeomSet : root.pinRec !== null);
        if (!valid)
            return;
        root.shownGx = root.liveGx;
        root.shownGy = root.liveGy;
        root.shownEdge = root.liveEdge;
        root.shownMargin = root.liveMargin;
        root.shownGeomSet = true;
    }
    onLiveGxChanged: root.syncGeom()
    onLiveGyChanged: root.syncGeom()
    onLiveEdgeChanged: root.syncGeom()
    onLiveMarginChanged: root.syncGeom()
    Component.onCompleted: {
        root.syncGeom();
        if (root.hoverCls !== "") {
            root.hoverLatched = true;
            root.syncGeom();
        }
    }

    function prunePin() {
        if (!root.pinRec) return;
        if (!root.previewsEnabled || Dock.countFor(root.pinRec.className) === 0)
            DockPreview.unpin(root.monitorName);
    }
    onPinRecChanged: {
        // An unpinned strip with no live hover shut now, even if the pointer is
        // still over the dock icon or inside the strip, instead of waiting out
        // the hover-arrival grace.
        if (root.pinRec === null && root.hoverCls === "") {
            root.releaseHover();
            root.heldOpen = false;
        }
        root.syncGeom();
        root.prunePin();
    }
    onPreviewsEnabledChanged: root.prunePin()
    Connections {
        target: Dock
        function onClientsChanged() { root.prunePin(); }
    }
    function togglePin() {
        if (root.shownClass === "" || !root.shownGeomSet) return;
        if (root.pinShown) {
            root.releaseHover();
            DockPreview.unpin(root.monitorName);
            return;
        }
        DockPreview.togglePinned(root.monitorName, root.shownClass, root.shownGx, root.shownGy,
            root.shownEdge, root.shownMargin, DockPreview.hoverOrigin);
    }
    // Every open window of the shown class, across all workspaces, matched
    // through the dock's canonical ids. A window on a hidden workspace reports
    // no live capture yet is real and reachable: it falls back to the app icon
    // tile and a focus click.
    readonly property var windows: DockPreview.previewWindows(root.shownClass)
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
        if (!root.shownGeomSet)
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

        // header: app name, window count and the explicit pin toggle
        Item {
            width: parent.width
            height: root.headerH
            Text {
                id: nameLbl
                anchors { left: parent.left; verticalCenter: parent.verticalCenter }
                width: Math.max(0, parent.width - countLbl.width - pinBtn.width - 14 * root.s)
                text: root.appLabel
                color: Theme.onSurface
                font.family: Theme.fontPrimary
                font.pixelSize: 12 * root.s
                font.weight: Font.DemiBold
                elide: Text.ElideRight
            }
            Text {
                id: countLbl
                anchors { right: pinBtn.left; rightMargin: 6 * root.s; verticalCenter: parent.verticalCenter }
                text: root.n === 1 ? I18n.tr("1 window") : I18n.tr("%1 windows").arg(root.n)
                color: Theme.onSurfaceVariant
                font.family: Theme.fontPrimary
                font.pixelSize: 10 * root.s
            }
            PopoutHeadButton {
                id: pinBtn
                anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                s: root.s
                glyph: "pin"
                active: root.pinShown
                onClicked: root.togglePin()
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
                            // the unmapped (hidden) case. A tile click drops any
                            // pinned strip, leaving plain hover previews alone.
                            onClicked: {
                                Wm.focusWindow(tile.modelData);
                                if (root.pinActive)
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
