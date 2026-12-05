import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui.Singletons
import shell.services

// The voice-command light: a slim luminous ribbon along the bottom edge that
// listens while the Alt+Ctrl hold captures speech, stretches side to side with
// the voice's highs and lows, then follows the spoken command straight through
// to the harness answer. It never becomes a card; it stays a light.
PanelWindow {
    id: root

    readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
    readonly property string state: OniVoice.active ? OniVoice.state : "idle"
    // approval hands the run to the Oni bar; the light steps aside for it
    readonly property bool shown: OniVoice.active && state !== "approval"

    screen: ShellState.screens.find(scr => scr.name === Wm.focusedOutput)
        || ShellState.screens[0] || Quickshell.screens[0]
    color: "transparent"
    anchors { bottom: true; left: true; right: true }
    implicitWidth: screen ? screen.width : 0
    implicitHeight: Math.round(88 * root.s)
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-voice-command"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    mask: Region {}

    Binding {
        target: L.Lithic
        property: "reduceMotion"
        value: Motion.reduce
    }

    // rolling microphone history, and the envelope that drives the ribbon width
    property var hist: []
    property real env: 0
    property real reveal: 0
    property real pulse: 0

    readonly property real level: Math.max(0, Math.min(1, Number(Dictation.activity || 0)))
    readonly property int bars: 128

    Timer {
        interval: 33
        running: root.shown && root.state === "listening"
        repeat: true
        onTriggered: {
            const next = root.hist.slice();
            next.push(root.level);
            while (next.length > root.bars)
                next.shift();
            root.hist = next;
            const target = root.level;
            root.env = target > root.env ? target : root.env * 0.9;
        }
    }

    NumberAnimation on pulse {
        id: pulseAnim
        from: 0
        to: 1
        duration: 900
        loops: Animation.Infinite
        easing.type: Easing.InOutSine
        running: false
    }

    Component.onCompleted: root.syncReveal()
    Connections {
        target: OniVoice
        function onActiveChanged() { root.syncReveal(); }
        function onStateChanged() { root.syncReveal(); }
    }
    function syncReveal() {
        root.reveal = root.shown ? 1 : 0;
        if (root.state === "working")
            pulseAnim.restart();
        else {
            pulseAnim.stop();
            root.pulse = 0;
        }
    }
    Behavior on reveal {
        NumberAnimation {
            duration: Motion.dur(root.reveal > 0 ? 240 : 200)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: L.Lithic.curve
        }
    }

    readonly property real speech: Math.max(0, root.env - 0.02)
    readonly property real edge: Math.round(32 * root.s)
    // listening rides the voice; the settled states hold a calm span
    readonly property real lineWidth: {
        const span = (screen ? screen.width : 1200) - 2 * edge;
        if (state === "listening")
            return Math.round(Math.min(span, 140 * root.s + span * Math.min(1, speech * 2.2)) * reveal);
        return Math.round(span * 0.42 * reveal);
    }

    Item {
        id: ribbon
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(12 * root.s)
        anchors.horizontalCenter: parent.horizontalCenter
        width: root.lineWidth
        height: Math.round(34 * root.s)

        // the halo breathes with the voice, and with the run while working
        Rectangle {
            anchors.centerIn: line
            width: parent.width + Math.round(28 * root.s)
            height: Math.round(16 * root.s)
            radius: height / 2
            color: L.Lithic.sel
            opacity: root.reveal * (0.10 + 0.16 * Math.min(1, root.env * 2) + 0.12 * root.pulse)
        }
        // the light itself
        Rectangle {
            id: line
            anchors.bottom: parent.bottom
            width: parent.width
            height: Math.round(3 * root.s)
            radius: height / 2
            color: root.state === "error" ? L.Lithic.jasper : L.Lithic.sel
            opacity: root.reveal
        }
        // a hairline spectrum riding the light while it listens
        Item {
            anchors.bottom: line.top
            anchors.bottomMargin: Math.round(4 * root.s)
            width: parent.width
            height: Math.round(24 * root.s)
            visible: root.state === "listening"
            opacity: root.reveal
            Repeater {
                model: root.bars
                delegate: Rectangle {
                    required property int index
                    readonly property real v: {
                        const h = root.hist;
                        const at = h.length - root.bars + index;
                        return at >= 0 && at < h.length ? h[at] : 0;
                    }
                    x: Math.round(index * (parent.width / root.bars))
                    anchors.bottom: parent.bottom
                    width: 1
                    height: Math.max(1, Math.round(v * parent.height))
                    color: L.Lithic.sel
                    opacity: 0.25 + 0.6 * Math.min(1, v * 3)
                }
            }
        }
        MouseArea {
            anchors.fill: parent
            anchors.margins: -Math.round(10 * root.s)
            acceptedButtons: Qt.LeftButton
            onClicked: Bus.call("oni.voicecommand.cancel", {}, function() {})
        }
    }

    // one calm caption above the light: what it heard, then what came back
    Text {
        anchors.bottom: ribbon.top
        anchors.bottomMargin: Math.round(10 * root.s)
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.min(implicitWidth, parent.width - 2 * root.edge)
        elide: Text.ElideRight
        horizontalAlignment: Text.AlignHCenter
        text: root.state === "listening" ? I18n.tr("Listening…")
            : root.state === "working" ? OniVoice.text
            : root.state === "answer" || root.state === "error" ? OniVoice.text
            : ""
        color: root.state === "error" ? L.Lithic.jasper
            : root.state === "answer" ? L.Lithic.fg
            : L.Lithic.fg2
        font.family: L.Lithic.font.sans
        font.pixelSize: Math.round(13 * root.s)
        font.weight: root.state === "answer" ? Font.Medium : Font.Normal
        renderType: Text.NativeRendering
        opacity: root.reveal * (root.state === "listening" ? 0.75 : 1)
    }
}
