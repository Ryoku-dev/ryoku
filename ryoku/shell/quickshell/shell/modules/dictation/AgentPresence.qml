pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "pillplace.js" as PillPlace

// The agent working on screen: a second pointer that
// flies to each thing the agent touches, and a status pill at the top with
// a way to stop it. `ryoku agent` sends both in output-local logical pixels.
Scope {
    id: root

    // the last cursor event, and where the pointer flies from
    property var at: null
    property bool cursorShown: false
    property real fromX: 0
    property real fromY: 0
    property real flight: 1
    property var status: null
    readonly property bool working: root.status?.state === "working"
    // hidden while save_screenshot captures, so kept pictures show no agent
    property bool tucked: false

    component DartPath: ShapePath {
        fillColor: "transparent"
        joinStyle: ShapePath.RoundJoin
        capStyle: ShapePath.RoundCap
        PathPolyline { path: [Qt.point(1, 1), Qt.point(8.5, 23), Qt.point(12, 13.5), Qt.point(23, 9.5), Qt.point(1, 1)] }
    }

    BusIpcHandler {
        target: "agentpresence"
        function cursor(json: string): void { root.cursor(JSON.parse(json)); }
        function status(json: string): void { root.setStatus(JSON.parse(json)); }
        function hide(): void { root.hide(); }
        function tuck(): void { root.tucked = true; untuckLater.restart(); }
        function untuck(): void { root.tucked = false; }
    }

    function cursor(e: var): void {
        const fresh = !root.cursorShown || root.at?.output !== e.output;
        if (!fresh) {
            const p = root.flightAt(root.eased(root.flight));
            root.fromX = p.x;
            root.fromY = p.y;
        }
        root.at = e;
        if (fresh) {
            root.fromX = e.x;
            root.fromY = e.y;
        }
        root.cursorShown = true;
        dropCursor.stop();
        idle.restart();
        fly.stop();
        root.flight = 0;
        fly.duration = L.Lithic.duration(Math.max(160, Math.min(320, Math.hypot(e.x - root.fromX, e.y - root.fromY) / 1.8)));
        fly.start();
    }

    function setStatus(st: var): void {
        if (st.state === "idle") {
            root.status = null;
            return;
        }
        root.status = st;
        if (st.state === "done" || st.state === "failed")
            statusLife.restart();
        else
            statusLife.stop();
    }

    function hide(): void {
        root.cursorShown = false;
        dropCursor.restart();
        root.status = null;
    }

    // a quadratic arc that lifts toward the top of the screen, more for a
    // longer trip, at most 110 px
    function flightAt(t: real): point {
        const tx = root.at?.x ?? 0, ty = root.at?.y ?? 0;
        const d = Math.hypot(tx - root.fromX, ty - root.fromY);
        const cx = (root.fromX + tx) / 2, cy = (root.fromY + ty) / 2 - 2 * Math.min(d * 0.22, 110);
        const u = 1 - t;
        return Qt.point(u * u * root.fromX + 2 * u * t * cx + t * t * tx, u * u * root.fromY + 2 * u * t * cy + t * t * ty);
    }
    function eased(t: real): real {
        return t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
    }

    NumberAnimation {
        id: fly
        target: root
        property: "flight"
        to: 1
        onFinished: {
            const a = root.at?.action;
            if (a === "click" || a === "right" || a === "double")
                root.arrived(a === "double" ? 2 : 1);
        }
    }
    signal arrived(int ripples)

    // the pointer stays while the agent works, else fades 10 s after its last move
    onWorkingChanged: if (!root.working) idle.restart()
    Timer {
        id: idle
        interval: 10000
        onTriggered: if (!root.working && root.cursorShown) {
            root.cursorShown = false;
            dropCursor.restart();
        }
    }
    Timer {
        id: dropCursor
        interval: 400
        onTriggered: root.at = null
    }
    Timer {
        id: untuckLater
        interval: 3000
        onTriggered: root.tucked = false
    }

    Timer {
        id: statusLife
        interval: 8000
        onTriggered: root.status = null
    }

    LazyLoader {
        active: root.at !== null
        PanelWindow {
            id: cursorWin

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property real t: root.eased(root.flight)
            readonly property point p: root.flightAt(t)

            screen: Quickshell.screens.find(scr => scr.name === root.at?.output) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-agent-cursor"
            visible: !root.tucked
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            Item {
                id: drawn
                // false for the first frame, so a new pointer fades and grows in
                property bool ready: false
                readonly property bool on: root.cursorShown && ready
                Component.onCompleted: ready = true
                anchors.fill: parent
                opacity: on ? 1 : 0
                Behavior on opacity { NumberAnimation { duration: L.Lithic.duration(drawn.on ? 140 : 360) } }

                // the trail: where the pointer was a moment ago on the same arc
                Repeater {
                    model: 4
                    delegate: Rectangle {
                        required property int index
                        readonly property point q: root.flightAt(root.eased(Math.max(0, root.flight - (index + 1) * 0.07)))
                        x: q.x - width / 2
                        y: q.y - height / 2
                        width: (7 - index) * cursorWin.s
                        height: width
                        radius: width / 2
                        color: L.Lithic.sel
                        opacity: root.flight < 1 ? (0.8 - index * 0.16) * Math.sin(Math.PI * root.flight) : 0
                    }
                }

                // a ring that opens where the pointer pressed, twice for a double click
                Repeater {
                    id: ripples
                    model: 2
                    delegate: Rectangle {
                        id: ring
                        required property int index
                        property real grow: 1
                        x: (root.at?.x ?? 0) - width / 2
                        y: (root.at?.y ?? 0) - height / 2
                        width: (8 + grow * 40) * cursorWin.s
                        height: width
                        radius: width / 2
                        color: "transparent"
                        border.width: 2.5 * cursorWin.s
                        border.color: L.Lithic.sel
                        opacity: 1 - grow
                        SequentialAnimation {
                            id: ripple
                            PauseAnimation { duration: L.Lithic.duration(ring.index * 150) }
                            NumberAnimation { target: ring; property: "grow"; from: 0; to: 1; duration: L.Lithic.duration(460); easing.type: Easing.OutCubic }
                        }
                        Connections {
                            target: root
                            function onArrived(count: int): void {
                                if (ring.index < count && !L.Lithic.reduceMotion)
                                    ripple.restart();
                            }
                        }
                    }
                }

                Item {
                    id: pointer
                    x: cursorWin.p.x
                    y: cursorWin.p.y
                    // it leans a little into the way it travels
                    rotation: Math.max(-14, Math.min(14, ((root.at?.x ?? 0) - root.fromX) / 18)) * Math.sin(Math.PI * root.flight)
                    scale: drawn.on ? 1 : 0.6
                    Behavior on scale { NumberAnimation { duration: L.Lithic.duration(220); easing.type: Easing.OutBack } }

                    // a rounded dart, tip at 0,0: a soft accent halo, a dark
                    // edge and a white line, so it reads on any background
                    Shape {
                        scale: cursorWin.s
                        transformOrigin: Item.TopLeft
                        preferredRendererType: Shape.CurveRenderer
                        DartPath { strokeColor: Qt.alpha(L.Lithic.sel, 0.45); strokeWidth: 9 }
                        DartPath { strokeColor: Qt.alpha(L.Lithic.scrim, 0.55); strokeWidth: 5 }
                        DartPath { strokeColor: L.Lithic.white; strokeWidth: 2.4; fillColor: Qt.alpha(L.Lithic.sel, 0.28) }
                    }

                }

                L.CutRect {
                    visible: (root.at?.label ?? "") !== ""
                    // beside the pointer, or before it near the screen's right edge
                    x: cursorWin.p.x + 22 * cursorWin.s + width * cursorWin.s > cursorWin.width
                        ? cursorWin.p.x - width * cursorWin.s - 6 * cursorWin.s : cursorWin.p.x + 22 * cursorWin.s
                    y: cursorWin.p.y + 22 * cursorWin.s
                    width: tag.implicitWidth + L.LithicTokens.space.s3 * 2
                    height: tag.implicitHeight + L.LithicTokens.space.s1 * 2
                    scale: cursorWin.s
                    transformOrigin: Item.TopLeft
                    part: "tooltip"
                    shadow: "tooltip"
                    fill: L.Lithic.paint("tooltip")
                    strokeColor: L.Lithic.paint("tooltipStroke")
                    strokeWidth: L.LithicTokens.size.hairline
                    L.Label {
                        id: tag
                        anchors.centerIn: parent
                        readonly property string said: String(root.at?.label ?? "")
                        text: said.length > 40 ? said.slice(0, 39) + "…" : said
                        typeRole: "label"
                        ink: L.Lithic.paint("tooltipInk")
                    }
                }
            }
        }
    }

    LazyLoader {
        active: root.status !== null
        PanelWindow {
            id: pillWin

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property string st: root.status?.state ?? ""
            readonly property string under: root.status?.say || root.status?.detail || ""
            // the agent's own pointer under the pill: fade and let its click reach the app below
            readonly property bool stepAside: root.cursorShown && root.at?.output === screen?.name
                && PillPlace.underPill(root.at, screen?.width ?? 0, width, height, s)

            screen: Quickshell.screens.find(scr => scr.name === Wm.focusedOutput)
                || Quickshell.screens.find(scr => scr.name === root.at?.output) || Quickshell.screens[0]
            color: "transparent"
            // a zone of 0 keeps it under the bar instead of over it
            anchors.top: true
            exclusionMode: ExclusionMode.Normal
            exclusiveZone: 0
            implicitWidth: Math.round(pill.width + 48 * s)
            implicitHeight: Math.round(pill.height + 40 * s)
            visible: !root.tucked
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-agent-status"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: stepAside ? clear : solid
            Region { id: solid; item: pill }
            Region { id: clear }

            Item {
                id: pill
                readonly property real lithicScale: pillWin.s
                readonly property real pad: L.LithicTokens.space.s3 * pillWin.s
                x: (pillWin.width - width) / 2
                y: 8 * pillWin.s
                width: row.width + pad * 2
                height: Math.max(48 * pillWin.s, row.height + pad * 1.5)
                opacity: shown && !pillWin.stepAside ? 1 : 0
                property bool shown: false
                Component.onCompleted: shown = true
                Behavior on opacity { NumberAnimation { duration: L.Lithic.duration(180) } }

                L.CutRect {
                    anchors.fill: parent
                    part: "snackbar"
                    shadow: "snackbar"
                    fill: L.Lithic.paint("snackbar")
                    strokeColor: L.Lithic.paint("snackbarStroke")
                    strokeWidth: L.LithicTokens.size.hairline
                }

                Row {
                    id: row
                    anchors.centerIn: parent
                    spacing: L.LithicTokens.space.s3 * pillWin.s

                    L.CutRect {
                        id: orb
                        anchors.verticalCenter: parent.verticalCenter
                        width: 12 * pillWin.s
                        height: width
                        part: "badge"
                        // a faint ring, so a red or green orb still reads on a coloured plane
                        strokeColor: Qt.alpha(L.Lithic.paint("snackbarInk"), 0.45)
                        strokeWidth: L.LithicTokens.size.hairline
                        fill: pillWin.st === "working" ? L.Lithic.paint("snackbarInk")
                            : L.Lithic.stone(pillWin.st === "paused" ? "attention" : pillWin.st === "waiting" ? "becoming"
                                : pillWin.st === "done" ? "alive" : pillWin.st === "failed" ? "failed" : "")
                        SequentialAnimation on opacity {
                            running: pillWin.st === "working" && !L.Lithic.reduceMotion
                            loops: Animation.Infinite
                            onRunningChanged: if (!running) orb.opacity = 1
                            NumberAnimation { to: 0.35; duration: 900; easing.type: Easing.InOutSine }
                            NumberAnimation { to: 1; duration: 900; easing.type: Easing.InOutSine }
                        }
                    }

                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(420 * pillWin.s, Math.max(title.implicitWidth, detail.implicitWidth))
                        L.Label {
                            id: title
                            width: parent.width
                            text: root.status?.title ?? ""
                            typeRole: "label"
                            ink: L.Lithic.paint("snackbarInk")
                            wrapMode: Text.Wrap
                            elide: Text.ElideRight
                            maximumLineCount: 2
                        }
                        L.Label {
                            id: detail
                            visible: text !== ""
                            width: parent.width
                            text: pillWin.under
                            typeRole: "detail"
                            ink: L.Lithic.paint("snackbarInk")
                            opacity: 0.75
                            elide: Text.ElideRight
                            maximumLineCount: 1
                        }
                    }

                    L.Plaque {
                        visible: pillWin.st === "working" || pillWin.st === "paused"
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "quiet"
                        small: true
                        focusPolicy: Qt.NoFocus
                        tint: L.Lithic.paint("snackbarAction")
                        text: pillWin.st === "working" ? qsTr("Stop") : qsTr("Continue")
                        onClicked: Quickshell.execDetached(["ryoku", "agent", pillWin.st === "working" ? "stop" : "resume"])
                    }
                    L.IconPlaque {
                        visible: pillWin.st === "paused"
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "quiet"
                        small: true
                        focusPolicy: Qt.NoFocus
                        glyph: "close"
                        accessibleName: qsTr("Cancel the task")
                        tint: L.Lithic.paint("snackbarAction")
                        onClicked: Quickshell.execDetached(["ryoku", "agent", "task", "cancel"])
                    }
                }
            }
        }
    }
}
