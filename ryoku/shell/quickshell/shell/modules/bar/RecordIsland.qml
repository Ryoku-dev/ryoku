pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import "../../components"
import Ryoku.Ui.Singletons

// The floating recording island, ported from iNiR's recording OSD into the Ryoku
// look. A standalone layer-shell surface, not part of the frame, so it is the one
// recording HUD on every bar style. It shows only while a capture runs (or during
// the pre-record countdown): a crisp Ryoku card -- the shell surface + hairline
// outline, matching the frame-edge cards rather than a blob -- carrying a grab
// handle, a pulsing record dot, the elapsed clock (or the countdown number), the
// live audio state, and a stop button. Drag it anywhere; let go and it snaps to
// the nearest screen edge, turning vertical on a side edge. Save + notify on stop
// is the backend's job; this surface never opens an editor.
//
// The stop button must always be reachable, so the island sits on the overlay
// layer -- the layer store docks use (0xta's is overlay), above Ryoku's own dock
// (bottom, or top while autohiding) -- and it maps only when a capture starts,
// so it stacks above any dock already mapped there. It also keeps out of the
// dock's lane (`dockLane`), so it never covers the dock either.
PanelWindow {
    id: win

    required property var modelData
    // This output's dock window (UniversalDockHost.item: Ryoku's DockSurface or a
    // store dock's `surface`), or null when the design draws inside a bigger
    // window or a subshell owns the dock.
    property var dockSurface: null

    // The work area on this output, in logical pixels. The layer surface respects
    // exclusive zones (exclusiveZone 0 below), so win.width/height already exclude
    // the bars, the dock and the frame band on every bar style. modelData's sizes
    // are the full physical output and must NOT position the pill -- on a fractional
    // scale (1.0667 here) that pushes it under the bottom edge.
    readonly property real areaW: win.width
    readonly property real areaH: win.height

    // ── the dock's lane: the edge a dock occupies and how far into this work
    // area it reaches. Read from the dock's own layer surface: its single-edge
    // anchor names the edge, its size across that edge the depth, minus what it
    // already reserves (a reserved zone is outside this work area already). A
    // dock with no readable window (drawn inside a full-screen panel, or by a
    // subshell that owns the dock) gets a generous lane on the edge Ryoku
    // resolves for docks. The resting size is used, not the reveal, so an
    // autohiding dock that slides in never lands on the island.
    readonly property real fallbackLane: 96
    readonly property var dockLane: {
        const none = { edge: "", size: 0 };
        const subshellDock = Shells.owns("dock") && Shells.selected("dock") === null;
        const ryokuDock = Dock.cfg("enabled", false) && Dock.design !== "none";
        if (!subshellDock && !ryokuDock)
            return none;
        const fallback = { edge: Dock.resolvedEdge(), size: win.fallbackLane };
        const s = subshellDock ? null : win.dockSurface;
        if (!s || s.anchors === undefined)
            return fallback;
        if (s.visible === false)
            return none;
        const a = s.anchors;
        const edge = (a.bottom && !a.top) ? "bottom" : (a.top && !a.bottom) ? "top"
            : (a.left && !a.right) ? "left" : (a.right && !a.left) ? "right" : "";
        const across = (edge === "top" || edge === "bottom");
        const depth = across ? Number(s.height) : Number(s.width);
        const span = across ? win.areaH : win.areaW;
        if (edge === "" || !(depth > 0) || (span > 0 && depth > span / 2))
            return fallback;
        const reserved = s.exclusionMode === ExclusionMode.Auto ? depth
            : s.exclusionMode === ExclusionMode.Normal ? Math.max(0, Number(s.exclusiveZone) || 0)
            : 0;
        return { edge: edge, size: Math.max(0, depth - reserved) };
    }
    readonly property real insetL: win.dockLane.edge === "left" ? win.dockLane.size : 0
    readonly property real insetR: win.dockLane.edge === "right" ? win.dockLane.size : 0
    readonly property real insetT: win.dockLane.edge === "top" ? win.dockLane.size : 0
    readonly property real insetB: win.dockLane.edge === "bottom" ? win.dockLane.size : 0

    readonly property bool shown: Recorder.anyActive || Recorder.countingDown
    readonly property bool counting: Recorder.countingDown && !Recorder.anyActive

    // audio state the pill reflects: the live mode while recording, else the
    // configured toggles so the pre-record countdown already shows what it will be.
    readonly property string audioMode: Recorder.anyActive ? Recorder.activeAudioMode
        : (Recorder.optDesktopAudio && Recorder.optMic ? "both"
            : Recorder.optDesktopAudio ? "system"
            : Recorder.optMic ? "microphone" : "none")
    readonly property bool usesSystem: audioMode === "system" || audioMode === "both"
    readonly property bool usesMic: audioMode === "microphone" || audioMode === "both"

    screen: modelData
    visible: win.shown || win.reveal > 0.01
    color: "transparent"
    exclusiveZone: 0
    // Overlay, above every dock; only under a fullscreen window does it drop to
    // the top layer, as before, so it never draws over a fullscreen capture.
    WlrLayershell.layer: Wm.outputHasFullscreen(win.modelData ? win.modelData.name : "")
        ? WlrLayer.Top : WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    WlrLayershell.namespace: "ryoku-record-island"

    anchors { top: true; bottom: true; left: true; right: true }

    // only the pill takes input; the rest of the screen stays click-through.
    mask: Region { item: card }

    readonly property real margin: 14
    // which edge the island rests on; a side edge turns the pill vertical.
    property string edge: "bottom"
    readonly property bool vertical: edge === "left" || edge === "right"

    // a pulse the record dot rides while live, and an "arming" pulse in the count.
    property real pulse: 1
    SequentialAnimation on pulse {
        running: win.shown
        loops: Animation.Infinite
        NumberAnimation { to: 0.2; duration: 620; easing.type: Easing.InOutSine }
        NumberAnimation { to: 1.0; duration: 620; easing.type: Easing.InOutSine }
    }

    // ── position. Before the user drags, the pill sits bottom-centre of the work
    // area as a live binding (defaultX/Y), so it is placed correctly the instant the
    // surface has a size -- there is no seed timing to miss. A drag latches `placed`
    // and px/py take over; clampX/clampY keep it fully inside the work area,
    // re-evaluated whenever that area changes (a bar reveal, an output or scale
    // change), so it can never end up under an edge.
    property real px: 0
    property real py: 0
    property bool placed: false
    property bool dragging: false

    function clampX(x) { return Math.max(win.margin + win.insetL, Math.min(win.areaW - win.insetR - card.width - win.margin, x)); }
    function clampY(y) { return Math.max(win.margin + win.insetT, Math.min(win.areaH - win.insetB - card.height - win.margin, y)); }

    readonly property real defaultX: win.clampX((win.areaW + win.insetL - win.insetR - card.width) / 2)
    readonly property real defaultY: win.clampY(win.areaH - win.insetB - card.height - win.margin)
    readonly property real cx: win.placed ? win.clampX(win.px) : win.defaultX
    readonly property real cy: win.placed ? win.clampY(win.py) : win.defaultY

    // snap to the nearest edge of the dock-free area on release, then clamp along it.
    function snap() {
        const centerX = win.px + card.width / 2;
        const centerY = win.py + card.height / 2;
        const dl = centerX - win.insetL;
        const dr = win.areaW - win.insetR - centerX;
        const dt = centerY - win.insetT;
        const db = win.areaH - win.insetB - centerY;
        const m = Math.min(dl, dr, dt, db);
        win.edge = m === dl ? "left" : m === dr ? "right" : m === dt ? "top" : "bottom";
        Qt.callLater(function () {
            if (win.edge === "left")
                win.px = win.margin + win.insetL;
            else if (win.edge === "right")
                win.px = win.areaW - win.insetR - card.width - win.margin;
            else if (win.edge === "top")
                win.py = win.margin + win.insetT;
            else
                win.py = win.areaH - win.insetB - card.height - win.margin;
            win.px = win.clampX(win.px);
            win.py = win.clampY(win.py);
        });
    }

    // enter/exit: scale + fade. `shown` drives reveal; the window stays mapped
    // through the fade-out (visible tracks reveal), so the exit is never cut off.
    property real reveal: 0
    onShownChanged: win.reveal = win.shown ? 1 : 0
    // The island is lazy-built once a capture is already live, so `shown` is
    // already true at creation and onShownChanged never fires -- seed reveal here
    // so the pill fades in instead of staying at opacity 0.
    Component.onCompleted: win.reveal = win.shown ? 1 : 0
    Behavior on reveal { NumberAnimation { duration: 280; easing.type: Easing.OutCubic } }

    Rectangle {
        id: card
        x: win.cx
        y: win.cy
        width: (win.vertical ? col.implicitWidth : row.implicitWidth) + 20
        height: (win.vertical ? col.implicitHeight : row.implicitHeight) + 14
        radius: Theme.radiusWindow
        color: Theme.surface
        border.width: Theme.borderWidth
        border.color: Theme.outline
        opacity: win.reveal
        scale: 0.9 + 0.1 * win.reveal
        transformOrigin: Item.Center

        Behavior on x { enabled: !win.dragging; NumberAnimation { duration: 420; easing.type: Easing.InOutCubic } }
        Behavior on y { enabled: !win.dragging; NumberAnimation { duration: 420; easing.type: Easing.InOutCubic } }
        Behavior on width { NumberAnimation { duration: 260; easing.type: Easing.InOutCubic } }
        Behavior on height { NumberAnimation { duration: 260; easing.type: Easing.InOutCubic } }


        // grab handle: a dot grid that drags the whole island. Release snaps to the
        // nearest edge. Reused for both orientations.
        component Grip: Item {
            implicitWidth: gripGrid.implicitWidth + 6
            implicitHeight: gripGrid.implicitHeight + 6
            Grid {
                id: gripGrid
                anchors.centerIn: parent
                columns: win.vertical ? 3 : 2
                rowSpacing: 3
                columnSpacing: 3
                Repeater {
                    model: 6
                    Rectangle {
                        required property int index
                        width: 3
                        height: 3
                        radius: 1.5
                        color: gripHov.hovered ? Theme.onSurface : Theme.onSurfaceVariant
                    }
                }
            }
            HoverHandler { id: gripHov; cursorShape: Qt.SizeAllCursor }
            DragHandler {
                target: null
                dragThreshold: 6
                property real sx: 0
                property real sy: 0
                onActiveChanged: {
                    if (active) {
                        sx = win.cx;
                        sy = win.cy;
                        win.px = sx;
                        win.py = sy;
                        win.placed = true;
                        win.dragging = true;
                    } else {
                        win.dragging = false;
                        win.snap();
                    }
                }
                onCentroidChanged: {
                    if (!active)
                        return;
                    win.px = win.clampX(sx + centroid.scenePosition.x - centroid.scenePressPosition.x);
                    win.py = win.clampY(sy + centroid.scenePosition.y - centroid.scenePressPosition.y);
                }
            }
        }

        // pulsing record dot.
        component Dot: Rectangle {
            width: 9
            height: 9
            radius: 4.5
            color: win.counting ? Theme.onSurfaceVariant : Theme.vermLit
            opacity: win.pulse
        }

        // the elapsed clock, or the countdown number before capture.
        component Clock: Text {
            text: win.counting ? Recorder.countdownSec : Recorder.elapsedText
            color: Theme.onSurface
            font.family: Theme.fontPrimary
            font.pixelSize: 13
            font.features: ({ "tnum": 1 })
        }

        // a small round action button (stop).
        component IslandButton: Rectangle {
            id: ib
            property string glyph: ""
            property color tint: Theme.onSurface
            signal tapped()
            width: 26
            height: 26
            radius: 7
            color: ibTap.pressed ? Theme.threadBg : ibHov.hovered ? Theme.frameBg : "transparent"
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            GlyphIcon {
                anchors.centerIn: parent
                width: 14
                height: 14
                name: ib.glyph
                color: ib.tint
                stroke: 1.9
            }
            HoverHandler { id: ibHov; cursorShape: Qt.PointingHandCursor }
            TapHandler { id: ibTap; onTapped: ib.tapped() }
        }

        // audio-state glyphs: desktop + mic, dimmed when that source is off. Hidden
        // during the countdown, where only the arming state matters.
        component AudioState: Row {
            spacing: 4
            visible: !win.counting
            GlyphIcon {
                anchors.verticalCenter: win.vertical ? undefined : parent.verticalCenter
                width: 13
                height: 13
                name: win.usesSystem ? "speaker" : "speaker-off"
                color: win.usesSystem ? Theme.onSurface : Theme.onSurfaceVariant
                stroke: 1.7
            }
            GlyphIcon {
                anchors.verticalCenter: win.vertical ? undefined : parent.verticalCenter
                width: 13
                height: 13
                name: win.usesMic ? "mic" : "mic-off"
                color: win.usesMic ? Theme.onSurface : Theme.onSurfaceVariant
                stroke: 1.7
            }
        }

        // horizontal layout (top / bottom edge).
        Row {
            id: row
            visible: !win.vertical
            anchors.centerIn: parent
            spacing: 8
            Grip { anchors.verticalCenter: parent.verticalCenter }
            Dot { anchors.verticalCenter: parent.verticalCenter }
            Clock { anchors.verticalCenter: parent.verticalCenter }
            IslandButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: Recorder.active
                glyph: Recorder.paused ? "play" : "pause"
                Accessible.name: Recorder.paused ? I18n.tr("Resume recording") : I18n.tr("Pause recording")
                onTapped: Recorder.togglePause()
            }
            AudioState { anchors.verticalCenter: parent.verticalCenter }
            IslandButton {
                anchors.verticalCenter: parent.verticalCenter
                glyph: "stop"
                tint: Theme.vermLit
                onTapped: Recorder.stop()
            }
        }

        // vertical layout (left / right edge).
        Column {
            id: col
            visible: win.vertical
            anchors.centerIn: parent
            spacing: 8
            Grip { anchors.horizontalCenter: parent.horizontalCenter }
            Dot { anchors.horizontalCenter: parent.horizontalCenter }
            Clock { anchors.horizontalCenter: parent.horizontalCenter }
            IslandButton {
                anchors.horizontalCenter: parent.horizontalCenter
                visible: Recorder.active
                glyph: Recorder.paused ? "play" : "pause"
                Accessible.name: Recorder.paused ? I18n.tr("Resume recording") : I18n.tr("Pause recording")
                onTapped: Recorder.togglePause()
            }
            AudioState { anchors.horizontalCenter: parent.horizontalCenter }
            IslandButton {
                anchors.horizontalCenter: parent.horizontalCenter
                glyph: "stop"
                tint: Theme.vermLit
                onTapped: Recorder.stop()
            }
        }
    }
}
