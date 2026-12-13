pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// one full-height poster for a window manager (the Desktop chapter): a hairline plate holding
// a live Tiling schematic of how it arranges windows, a tick ruler under it, the name in
// display type and one line under it. The chosen poster draws its schematic at full contrast
// (a sel scan line sweeps it up to tone over 700 ms) and carries locked sel brackets; the
// other stands dim in fg3 dots and brightens under the pointer. It is a control: a Magnet
// claims it for the Reticle, a tap picks it
Item {
    id: root

    // the schematic: "dwindle" or "scroll"
    property string mode: "dwindle"
    property string name: ""
    property string line: ""
    // the instrument tag in the header strip (upper case readout)
    property string tag: ""
    property int number: 1
    property int total: 1
    property bool chosen: false
    property real unit: 1
    // the schematic plays (a step every 2.4 s) only while this is set
    property bool ambient: false

    signal picked()

    readonly property bool hovered: magnet.hovered
    readonly property real _u: root.unit
    readonly property real _pad: Math.round(16 * root._u)
    readonly property real _line: Math.max(1, Math.round(2 * root._u))

    // how bright the schematic stands: chosen full, hovered half, else dim. `_tone` follows
    // it; becoming chosen runs it up with the scan line
    readonly property real _goal: root.chosen ? 1 : root.hovered ? 0.55 : 0
    property real _tone: 0
    property real _sweep: 0

    function _settle() {
        sweep.stop();
        toneTo.stop();
        if (Lithic.reduceMotion) {
            root._tone = root._goal;
            root._sweep = 0;
            return;
        }
        if (root.chosen && root._tone < 0.99) {
            sweep.start();
            return;
        }
        toneTo.to = root._goal;
        toneTo.duration = root._goal > root._tone ? 240 : 420;
        toneTo.start();
    }
    on_GoalChanged: {
        if (!rise.running)
            root._settle();
    }

    NumberAnimation {
        id: toneTo
        target: root
        property: "_tone"
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
    }
    ParallelAnimation {
        id: sweep
        NumberAnimation {
            target: root
            property: "_tone"
            to: 1
            duration: 700
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
        }
        SequentialAnimation {
            NumberAnimation {
                target: root
                property: "_sweep"
                from: 0
                to: 1
                duration: 700
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
            }
            PropertyAction { target: root; property: "_sweep"; value: 0 }
        }
    }

    // the reveal on enter: the plate rises in after `delay` ms, then the chosen one sweeps
    // up to full tone
    function enter(delay) {
        rise.stop();
        sweep.stop();
        toneTo.stop();
        if (Lithic.reduceMotion) {
            root._in = 1;
            root._tone = root._goal;
            return;
        }
        root._tone = 0;
        root._in = 0;
        riseDelay.duration = Math.max(0, delay || 0);
        rise.start();
    }

    property real _in: 1
    opacity: root._in
    transform: Translate { y: Math.round((1 - root._in) * 14 * root._u) }

    SequentialAnimation {
        id: rise
        PauseAnimation { id: riseDelay; duration: 0 }
        NumberAnimation {
            target: root
            property: "_in"
            to: 1
            duration: 420
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
        }
        ScriptAction { script: root._settle() }
    }

    // a poster made after its page entered (the facts came late) stands settled
    Component.onCompleted: root._tone = root._goal

    Magnet {
        id: magnet
        label: root.name
    }

    TapHandler {
        onTapped: root.picked()
    }

    // the plate: ground under the picture so the dot field never reads through it, one
    // hairline round it that brightens under the pointer
    Rectangle {
        anchors.fill: parent
        color: Lithic.ground
        border.width: 1
        border.color: root.hovered || root.chosen ? Lithic.edge : Lithic.vein
        Behavior on border.color {
            ColorAnimation { duration: Lithic.duration(root.hovered ? 120 : 230) }
        }
    }

    // the header strip: plate number left, tag right, mono readouts on one line
    Label {
        id: plateNo
        x: root._pad
        y: root._pad
        text: (root.number < 10 ? "0" : "") + root.number + " / " + (root.total < 10 ? "0" : "") + root.total
        typeRole: "monoSm"
        numeric: true
        ink: root.chosen ? Lithic.sel : Lithic.fg3
        font.pixelSize: Math.max(8, Math.round(10 * root._u))
        lineHeight: Math.round(12 * root._u)
        elide: Text.ElideNone
    }
    Label {
        anchors.right: parent.right
        anchors.rightMargin: root._pad
        y: plateNo.y
        text: root.tag
        typeRole: "monoSm"
        ink: Lithic.fg3
        font.pixelSize: Math.max(8, Math.round(10 * root._u))
        lineHeight: Math.round(12 * root._u)
        elide: Text.ElideNone
    }

    // the picture, cropped to cover its box
    Item {
        id: frame
        x: root._pad
        y: plateNo.y + plateNo.height + Math.round(10 * root._u)
        width: Math.max(0, root.width - root._pad * 2)
        height: Math.max(0, root.height - frame.y - footer.height)
        clip: true

        Tiling {
            anchors.fill: parent
            mode: root.mode
            tone: root._tone
            unit: root.unit
            running: root.ambient
        }

        // the scan line that sweeps the chosen schematic up to tone
        Rectangle {
            visible: root._sweep > 0 && root._sweep < 1
            y: Math.round(root._sweep * (frame.height - 2))
            width: frame.width
            height: 2
            color: Lithic.sel
        }
    }

    // a tick ruler hung from the picture's lower edge: minor ticks every 24u, major every 120u
    Item {
        id: ruler
        x: frame.x
        y: frame.y + frame.height
        width: frame.width
        height: Math.round(8 * root._u)

        readonly property real step: 24 * root._u

        Rectangle {
            width: parent.width
            height: 1
            color: Lithic.vein
        }
        Repeater {
            model: Math.max(0, Math.floor(ruler.width / ruler.step) + 1)

            Rectangle {
                required property int index
                readonly property bool major: index % 5 === 0
                x: Math.min(ruler.width - 1, Math.round(index * ruler.step))
                width: 1
                height: major ? ruler.height : Math.round(ruler.height / 2)
                color: major ? Lithic.fg3 : Lithic.vein
            }
        }
    }

    // the name and its line, with the plate's state on the right
    Item {
        id: footer
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: Math.round(18 * root._u) + nameText.height + Math.round(4 * root._u) + lineText.height + root._pad

        Label {
            id: nameText
            x: root._pad
            y: Math.round(18 * root._u)
            width: Math.max(0, parent.width - root._pad * 2 - stateRow.width - root._pad)
            text: root.name
            typeRole: "title"
            font.pixelSize: Math.round(34 * root._u)
            font.weight: Font.Medium
            lineHeight: Math.round(40 * root._u)
        }
        Label {
            id: lineText
            x: root._pad
            y: nameText.y + nameText.height + Math.round(4 * root._u)
            width: Math.max(0, parent.width - root._pad * 2)
            text: root.line
            typeRole: "body"
            inkRole: "fg2"
            font.pixelSize: Math.round(13 * root._u)
            lineHeight: Math.round(18 * root._u)
        }

        // a dot and a readout on the name's centre line: chosen in sel, else hollow
        Row {
            id: stateRow
            anchors.right: parent.right
            anchors.rightMargin: root._pad
            y: Math.round(nameText.y + (nameText.height - height) / 2)
            spacing: Math.round(8 * root._u)

            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(10 * root._u)
                height: width
                radius: width / 2
                color: root.chosen ? Lithic.sel : "transparent"
                border.width: root.chosen ? 0 : 1
                border.color: root.hovered ? Lithic.fg2 : Lithic.fg3
                Behavior on color { ColorAnimation { duration: Lithic.duration(230) } }
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: footer.width >= Math.round(320 * root._u)
                text: root.chosen ? "CHOSEN" : "STANDBY"
                typeRole: "monoSm"
                ink: root.chosen ? Lithic.sel : Lithic.fg3
                font.pixelSize: Math.max(8, Math.round(10 * root._u))
                lineHeight: Math.round(12 * root._u)
                elide: Text.ElideNone
            }
        }
    }

    // the locked brackets of the chosen plate: they drop in onto its corners
    Brackets {
        id: lock
        anchors.fill: parent
        arm: Math.round(28 * root._u)
        line: root._line
        color: Lithic.sel
        outset: root.chosen ? 0 : Math.round(16 * root._u)
        opacity: root.chosen ? 1 : 0
        Behavior on outset {
            enabled: !Lithic.reduceMotion
            NumberAnimation {
                duration: 360
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
            }
        }
        Behavior on opacity {
            enabled: !Lithic.reduceMotion
            NumberAnimation { duration: 230 }
        }
    }
}
