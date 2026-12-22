pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "pillplace.js" as PillPlace

// The agent working on screen: lit screen edges while it has the controls, a
// second pointer that flies to each thing it touches and frames it, and a pill
// at the top that says what it does, asks yes or no, and stops it.
// `ryoku agent` sends all of it in output-local logical pixels.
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
    // the press that sends, pays or deletes is the owner's: they make it in the
    // app, and Done here only says so
    readonly property bool handing: root.status?.state === "waiting" && root.status?.hand === true
    // that, or a step that needs their yes; the agent stands still until then
    readonly property bool asking: root.handing || root.status?.state === "waiting" && root.status?.approve === true
    // the buttons change under the pointer: one that lets the agent go on
    // ignores a click meant for the button that was there before
    readonly property string showing: `${root.status?.state} ${root.asking ? root.status?.detail : ""}`
    onShowingChanged: root.changedAt = Date.now()
    property real changedAt: 0
    function settled(): bool {
        return Date.now() - root.changedAt > 600;
    }
    // a keyboard here can be read, so Esc twice stops the agent
    property bool escStops: false
    readonly property string output: root.at?.output || Wm.focusedOutput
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
        root.escStops = e.esc === true;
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
        // once the owner has the controls the agent's pointer has no business there
        if (st.state === "paused" || st.state === "done" || st.state === "failed")
            root.leave();
        if (st.state === "done" || st.state === "failed")
            statusLife.restart();
        else
            statusLife.stop();
    }

    function leave(): void {
        root.cursorShown = false;
        dropCursor.restart();
    }

    function hide(): void {
        root.leave();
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
        onTriggered: if (!root.working && !root.asking)
            root.leave()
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
        active: root.at !== null || root.status !== null
        PanelWindow {
            id: cursorWin

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property real t: root.eased(root.flight)
            readonly property point p: root.flightAt(t)

            screen: Quickshell.screens.find(scr => scr.name === root.output) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-agent-cursor"
            visible: !root.tucked
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            // the edges are lit exactly while the agent has the controls
            Item {
                id: edges
                property bool ready: false
                Component.onCompleted: ready = true
                anchors.fill: parent
                opacity: ready && root.working ? 1 : 0
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: L.Lithic.duration(320); easing.type: Easing.OutCubic } }
                Repeater {
                    model: [false, true, false, true]
                    delegate: Rectangle {
                        id: edge
                        required property int index
                        required property bool modelData
                        readonly property bool far: index > 1
                        readonly property real deep: 14 * cursorWin.s
                        width: modelData ? deep : edges.width
                        height: modelData ? edges.height : deep
                        x: modelData && far ? edges.width - deep : 0
                        y: !modelData && far ? edges.height - deep : 0
                        gradient: Gradient {
                            orientation: edge.modelData ? Gradient.Horizontal : Gradient.Vertical
                            GradientStop { position: edge.far ? 1 : 0; color: Qt.alpha(L.Lithic.sel, 0.5) }
                            GradientStop { position: edge.far ? 0 : 1; color: Qt.alpha(L.Lithic.sel, 0) }
                        }
                    }
                }
                Rectangle {
                    anchors.fill: parent
                    color: "transparent"
                    border.width: Math.max(1, Math.round(1.5 * cursorWin.s))
                    border.color: L.Lithic.sel
                }
            }

            Item {
                id: drawn
                // false for the first frame, so a new pointer fades and grows in
                property bool ready: false
                readonly property bool on: root.cursorShown && ready
                Component.onCompleted: ready = true
                anchors.fill: parent
                opacity: on ? 1 : 0
                Behavior on opacity { NumberAnimation { duration: L.Lithic.duration(drawn.on ? 140 : 360) } }

                // a frame that closes in on the control the pointer flies to, fills as it is
                // pressed, and beats twice on the one the owner is asked about
                Item {
                    id: target
                    readonly property real lithicScale: cursorWin.s
                    readonly property var box: root.at?.box ?? null
                    // a whole page or canvas is not a thing to frame
                    readonly property bool on: box !== null && box[2] * box[3] < drawn.width * drawn.height * 0.35
                    readonly property real gap: (3 + 16 * (1 - cursorWin.t)) * cursorWin.s
                    property real press: 0
                    visible: on
                    x: on ? box[0] - gap : 0
                    y: on ? box[1] - gap : 0
                    width: on ? box[2] + gap * 2 : 0
                    height: on ? box[3] + gap * 2 : 0
                    opacity: cursorWin.t

                    L.CutRect {
                        anchors.fill: parent
                        anchors.margins: -1.5 * cursorWin.s
                        part: "field"
                        strokeColor: Qt.alpha(L.Lithic.scrim, 0.4)
                        strokeWidth: 5 * cursorWin.s
                    }
                    L.CutRect {
                        anchors.fill: parent
                        part: "field"
                        fill: Qt.alpha(L.Lithic.sel, 0.1 + 0.3 * target.press)
                        strokeColor: L.Lithic.sel
                        strokeWidth: 2 * cursorWin.s
                    }
                    SequentialAnimation {
                        id: pressed
                        NumberAnimation { target: target; property: "press"; to: 1; duration: L.Lithic.duration(90); easing.type: Easing.OutCubic }
                        NumberAnimation { target: target; property: "press"; to: 0; duration: L.Lithic.duration(420); easing.type: Easing.OutCubic }
                    }
                    SequentialAnimation {
                        id: beat
                        loops: 2
                        NumberAnimation { target: target; property: "press"; to: 0.8; duration: L.Lithic.duration(420); easing.type: Easing.InOutSine }
                        NumberAnimation { target: target; property: "press"; to: 0; duration: L.Lithic.duration(420); easing.type: Easing.InOutSine }
                    }
                    Connections {
                        target: root
                        function onArrived(): void { pressed.restart(); }
                        function onAskingChanged(): void {
                            if (root.asking && !L.Lithic.reduceMotion)
                                beat.restart();
                        }
                    }
                }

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
            readonly property bool waiting: pillWin.st === "waiting"
            // a question leads, with the task under it; otherwise the task leads
            readonly property string lead: pillWin.waiting ? root.status?.detail || root.status?.title || "" : root.status?.title ?? ""
            readonly property string under: pillWin.waiting ? (root.asking ? root.status?.title ?? "" : qsTr("Answer in Ryoni or by voice"))
                : pillWin.st === "paused" ? root.status?.say || root.status?.detail || qsTr("You have the controls")
                : root.status?.say || root.status?.detail || ""
            // a question is a card with real buttons, not a passing notice
            readonly property color ink: L.Lithic.paint(pillWin.waiting ? "dialogTitle" : "snackbarInk")
            // the agent's own pointer under the pill: fade and let its click reach the app below
            // never while it waits for an answer
            // over what the owner is to press it goes to the other edge instead
            readonly property bool low: root.handing && root.at?.output === screen?.name && PillPlace.covers(root.at, screen?.width ?? 0, width, height, s)
            readonly property bool stepAside: root.working && root.cursorShown && root.at?.output === screen?.name
                && PillPlace.underPill(root.at, screen?.width ?? 0, width, height, s)

            screen: Quickshell.screens.find(scr => scr.name === Wm.focusedOutput)
                || Quickshell.screens.find(scr => scr.name === root.at?.output) || Quickshell.screens[0]
            color: "transparent"
            // a zone of 0 keeps it under the bar instead of over it
            anchors.top: !low
            anchors.bottom: low
            exclusionMode: ExclusionMode.Normal
            exclusiveZone: 0
            implicitWidth: Math.round(pill.width + 48 * s)
            implicitHeight: Math.round(pill.height + 40 * s)
            // a click meant for its buttons must not land on the app below
            visible: !root.tucked || root.asking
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
                    part: pillWin.waiting ? "dialog" : "snackbar"
                    shadow: "snackbar" // a dialog's reaches past this small window
                    fill: L.Lithic.paint(part)
                    strokeColor: L.Lithic.paint(part + "Stroke")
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
                        strokeColor: Qt.alpha(pillWin.ink, 0.45)
                        strokeWidth: L.LithicTokens.size.hairline
                        fill: pillWin.st === "working" ? pillWin.ink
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
                        // while it works only the title sets the width: Stop must not move under the pointer
                        width: Math.min(420 * pillWin.s, Math.max(title.implicitWidth, pillWin.st === "working" ? 240 * pillWin.s : detail.implicitWidth))
                        L.Label {
                            id: title
                            width: parent.width
                            text: pillWin.lead
                            typeRole: pillWin.waiting ? "row" : "label"
                            ink: pillWin.ink
                            wrapMode: Text.Wrap
                            elide: Text.ElideRight
                            maximumLineCount: pillWin.waiting ? 8 : 2
                        }
                        Item {
                            visible: detail.text !== ""
                            width: parent.width
                            implicitHeight: detail.implicitHeight
                            L.Label {
                                id: detail
                                width: parent.width - (hint.visible ? hint.implicitWidth + L.LithicTokens.space.s3 * pillWin.s : 0)
                                text: pillWin.under
                                typeRole: "detail"
                                ink: pillWin.ink
                                opacity: 0.75
                                elide: Text.ElideRight
                                maximumLineCount: 1
                            }
                            L.Label {
                                id: hint
                                visible: root.working && root.escStops
                                anchors.right: parent.right
                                text: qsTr("Esc twice stops")
                                typeRole: "detail"
                                ink: pillWin.ink
                                opacity: 0.6
                            }
                        }
                    }

                    L.Plaque {
                        visible: !root.asking && (pillWin.st === "working" || pillWin.st === "paused")
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "quiet"
                        small: true
                        focusPolicy: Qt.NoFocus
                        tint: L.Lithic.paint("snackbarAction")
                        text: pillWin.st === "working" ? qsTr("Stop") : qsTr("Continue")
                        onClicked: if (pillWin.st === "working" || root.settled())
                            Quickshell.execDetached(["ryoku", "agent", pillWin.st === "working" ? "stop" : "resume"])
                    }
                    Repeater {
                        // No sits where Stop was: a hand on its way to Stop must not land on Yes
                        model: root.asking ? ["yes", "no"] : []
                        delegate: L.Plaque {
                            required property string modelData
                            anchors.verticalCenter: parent?.verticalCenter
                            // the button that counts is in the app, so none here leads
                            kind: modelData === "yes" && !root.handing ? "gold" : "line"
                            small: true
                            focusPolicy: Qt.NoFocus
                            text: modelData === "no" ? qsTr("No") : root.handing ? qsTr("Done") : qsTr("Yes")
                            onClicked: if (modelData === "no" || root.settled())
                                Quickshell.execDetached(["ryoku", "agent", "task", modelData, root.status?.detail ?? ""])
                        }
                    }
                    L.IconPlaque {
                        visible: pillWin.st === "paused" || pillWin.waiting
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "quiet"
                        small: true
                        focusPolicy: Qt.NoFocus
                        glyph: "close"
                        accessibleName: qsTr("Cancel the task")
                        tint: pillWin.waiting ? pillWin.ink : L.Lithic.paint("snackbarAction")
                        onClicked: Quickshell.execDetached(["ryoku", "agent", "task", "cancel"])
                    }
                }
            }
        }
    }
}
