import QtQuick
import Lithic

// press and hold to confirm: a hairline cut frame whose dot-matrix fill runs left to right
// while it is held (pointer, or Space / Return while focused). Holding for `duration`
// completes it and it stays done until `done` is cleared; letting go early drains the fill
// back in 230 ms. The label reads `text`, `holdingText` while held and `doneText` once done
Item {
    id: root

    property string text: ""
    property string holdingText: ""
    property string doneText: ""
    // "sel" | "gold" | "jasper"
    property string tone: "sel"
    property int duration: 1400
    property bool done: false
    property real unit: 1

    readonly property bool holding: root._holding
    readonly property real progress: root._progress
    readonly property color toneColor: root.tone === "gold" ? Lithic.gold
        : root.tone === "jasper" ? Lithic.jasper : Lithic.sel

    signal completed()
    signal cancelled()

    property bool _holding: false
    property real _progress: root.done ? 1 : 0
    readonly property real _pad: Math.round(20 * root.unit)

    implicitHeight: Math.round(34 * root.unit)
    implicitWidth: Math.max(Math.round(200 * root.unit), label.implicitWidth + root._pad * 2)

    activeFocusOnTab: true

    function press() {
        if (root.done || root._holding || !root.enabled)
            return;
        root._holding = true;
        draining.stop();
        filling.duration = Math.max(1, root.duration * (1 - root._progress));
        filling.start();
    }

    function release() {
        if (!root._holding)
            return;
        root._holding = false;
        filling.stop();
        if (root.done)
            return;
        root.cancelled();
        if (Lithic.reduceMotion)
            root._progress = 0;
        else
            draining.start();
    }

    onDoneChanged: {
        filling.stop();
        if (root.done) {
            draining.stop();
            root._progress = 1;
        } else if (Lithic.reduceMotion) {
            root._progress = 0;
        } else {
            draining.start();
        }
    }

    // the hold runs in real time even with reduced motion: it is the confirmation itself
    NumberAnimation {
        id: filling
        target: root
        property: "_progress"
        to: 1
        easing.type: Easing.Linear
        onFinished: {
            if (root._progress >= 1 && root._holding) {
                root._holding = false;
                root.done = true;
                root.completed();
            }
        }
    }

    NumberAnimation {
        id: draining
        target: root
        property: "_progress"
        to: 0
        duration: 230
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.7, 0, 0.84, 0, 1, 1]
    }

    // a key held on the button is the button's until it is let go, completion or not, so
    // holding past the end never reaches the page; once done, a fresh Return or Space goes
    // on to the page (Return continues)
    property int _key: 0

    function _isHoldKey(key) {
        return key === Qt.Key_Space || key === Qt.Key_Return || key === Qt.Key_Enter;
    }

    Keys.onPressed: event => {
        if (!root._isHoldKey(event.key))
            return;
        if (root._key !== 0) {
            event.accepted = true;
            return;
        }
        if (root.done || event.isAutoRepeat) {
            event.accepted = false;
            return;
        }
        event.accepted = true;
        root._key = event.key;
        root.press();
    }
    Keys.onReleased: event => {
        if (!root._isHoldKey(event.key) || event.key !== root._key) {
            event.accepted = false;
            return;
        }
        event.accepted = true;
        if (!event.isAutoRepeat) {
            root._key = 0;
            root.release();
        }
    }
    onActiveFocusChanged: {
        if (!root.activeFocus) {
            root._key = 0;
            root.release();
        }
    }

    Magnet {
        label: root.text
    }

    TapHandler {
        gesturePolicy: TapHandler.WithinBounds
        onPressedChanged: {
            if (pressed) {
                root.forceActiveFocus();
                root.press();
            } else {
                root.release();
            }
        }
    }

    // the fill: a field of dots revealed from the left
    Item {
        id: fill
        x: 1
        y: 1
        width: Math.round((root.width - 2) * root._progress)
        height: root.height - 2
        clip: true

        Canvas {
            id: dots
            width: root.width - 2
            height: root.height - 2
            readonly property color tone: root.toneColor
            readonly property real pitch: Math.max(3, Math.round(4 * root.unit))
            onToneChanged: dots.requestPaint()
            onWidthChanged: dots.requestPaint()
            onHeightChanged: dots.requestPaint()
            onPaint: {
                const ctx = dots.getContext("2d");
                ctx.clearRect(0, 0, dots.width, dots.height);
                ctx.fillStyle = Lithic.alpha(dots.tone, 0.5);
                const p = dots.pitch;
                const r = Math.max(0.7, p * 0.28);
                const ox = (dots.width % p) / 2 + p / 2;
                const oy = (dots.height % p) / 2 + p / 2;
                ctx.beginPath();
                for (let y = oy; y < dots.height; y += p)
                    for (let x = ox; x < dots.width; x += p) {
                        ctx.moveTo(x + r, y);
                        ctx.arc(x, y, r, 0, Math.PI * 2);
                    }
                ctx.fill();
            }
        }
    }

    // the fill's leading edge: a hairline that rides with the hold
    Rectangle {
        visible: root._progress > 0 && root._progress < 1
        x: Math.round(fill.x + fill.width)
        y: 1
        width: 1
        height: root.height - 2
        color: root.toneColor
    }

    CutRect {
        anchors.fill: parent
        fill: root.done ? Lithic.alpha(root.toneColor, 0.1) : "transparent"
        strokeWidth: 1
        strokeColor: root.activeFocus || root._holding || root.done ? root.toneColor
            : Lithic.alpha(root.toneColor, 0.55)
        cut: Lithic.cut.small
    }

    Label {
        id: label
        anchors.centerIn: parent
        width: Math.min(implicitWidth, root.width - root._pad * 2)
        horizontalAlignment: Text.AlignHCenter
        text: root.done && root.doneText !== "" ? root.doneText
            : root._holding && root.holdingText !== "" ? root.holdingText : root.text
        typeRole: "label"
        ink: root.done ? root.toneColor : Lithic.fg
        font.pixelSize: Math.round(13 * root.unit)
        font.weight: Font.Medium
    }
}
