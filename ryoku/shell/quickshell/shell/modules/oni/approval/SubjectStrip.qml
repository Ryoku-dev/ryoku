pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "logic.js" as Logic

// The exact thing an approval is about, on one line of mono in a well. A long
// one scrolls sideways (wheel, drag, the steppers at its ends, or the arrow
// keys through scrollBy), and `read` turns true once its end has been
// brought into view, so a choice that depends on it can wait for that. While
// it waits, `hint` says so in a foot inside the same well, so the words
// belong to the line they are about; the foot folds away once it is read.
Item {
    id: root

    property string text: ""
    // shown in the foot while the line is long and its end is unread
    property string hint: ""
    property color well: "transparent"
    property color wellStroke: "transparent"
    property color rule: "transparent"

    readonly property real u: Lithic.scaleOf(root)
    readonly property real inset: Math.round(13 * root.u)
    readonly property real stepper: Math.round(26 * root.u)
    readonly property real lineHeight: Math.round(36 * root.u)
    // measured against the well without steppers, so showing them cannot
    // change the answer
    readonly property bool overflow: line.implicitWidth > root.width - root.inset * 2 + 0.5
    readonly property real span: Math.max(0, flick.contentWidth - flick.width)
    readonly property bool atStart: flick.contentX <= 0.5
    readonly property bool atEnd: flick.contentX >= root.span - 0.5
    // Only a scroll the reader made counts: when the text changes, the
    // viewport can land on the new end by itself, and that is not reading.
    property bool reached: false
    readonly property bool read: !root.overflow || root.reached
    readonly property bool hinting: root.hint !== "" && !root.read

    property real footHeight: root.hinting ? Math.round(26 * root.u) : 0
    // the foot only eases away after a read; a strip that opens with it, or
    // takes a new text, stands in its final shape at once
    property bool easeFoot: false
    Behavior on footHeight {
        enabled: root.easeFoot
        NumberAnimation {
            duration: Lithic.duration(LithicTokens.motion.select)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curve
        }
    }

    implicitHeight: root.lineHeight + root.footHeight

    function settle() {
        if (!root.overflow || !root.atEnd || root.reached)
            return;
        root.easeFoot = true;
        root.reached = true;
    }
    function scrollTo(x, eased) {
        const target = Math.max(0, Math.min(root.span, x));
        glide.stop();
        if (eased && !Lithic.reduceMotion) {
            glide.from = flick.contentX;
            glide.to = target;
            glide.start();
            return;
        }
        flick.contentX = target;
        root.settle();
    }
    function scrollBy(distance, eased) {
        root.scrollTo((glide.running ? glide.to : flick.contentX) + distance, eased);
    }
    function toStart() {
        root.scrollTo(0, true);
    }
    function toEnd() {
        root.scrollTo(root.span, true);
    }

    onTextChanged: {
        glide.stop();
        root.easeFoot = false;
        root.reached = false;
        flick.contentX = 0;
    }

    NumberAnimation {
        id: glide
        target: flick
        property: "contentX"
        duration: Lithic.duration(LithicTokens.motion.navigate)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
        onStopped: root.settle()
    }

    CutRect {
        anchors.fill: parent
        cut: LithicTokens.cut.small
        fill: root.well
        strokeColor: root.wellStroke
        strokeWidth: Qt.colorEqual(root.wellStroke, "transparent") ? 0 : LithicTokens.size.hairline * root.u
    }

    Flickable {
        id: flick

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: root.overflow ? root.stepper : root.inset
        anchors.rightMargin: root.overflow ? root.stepper : root.inset
        height: root.lineHeight
        clip: true
        interactive: root.overflow
        contentWidth: line.implicitWidth
        contentHeight: height
        flickableDirection: Flickable.HorizontalFlick
        boundsBehavior: Flickable.StopAtBounds
        onMovementEnded: root.settle()
        onContentXChanged: if (flick.dragging || flick.flicking) root.settle()

        Label {
            id: line
            height: flick.height
            verticalAlignment: Text.AlignVCenter
            text: Logic.oneLine(root.text)
            typeRole: "mono"
            inkRole: "fg"
            font.pixelSize: Math.round(12 * root.u)
            elide: Text.ElideNone
        }
    }

    // A wheel that only turns up and down still moves the line sideways.
    MouseArea {
        width: parent.width
        height: root.lineHeight
        acceptedButtons: Qt.NoButton
        enabled: root.overflow
        onWheel: wheel => {
            const pixels = wheel.pixelDelta.x !== 0 ? wheel.pixelDelta.x : wheel.pixelDelta.y;
            const angle = wheel.angleDelta.x !== 0 ? wheel.angleDelta.x : wheel.angleDelta.y;
            root.scrollBy(pixels !== 0 ? -pixels : -angle / 120 * 64 * root.u, false);
            wheel.accepted = true;
        }
    }

    // a stepper at each end, there only while more of the line lies that way
    component Stepper: Item {
        id: step

        property string glyph: ""
        property bool offered: false
        signal stepped()

        width: root.stepper
        height: root.lineHeight
        opacity: step.offered ? 1 : 0
        visible: step.opacity > 0.01
        Behavior on opacity {
            NumberAnimation { duration: Lithic.duration(LithicTokens.motion.hoverIn) }
        }

        Glyph {
            anchors.centerIn: parent
            name: step.glyph
            size: 18
            ink: stepHover.hovered ? Lithic.fg : Lithic.fg2
            Behavior on ink {
                ColorAnimation { duration: Lithic.duration(LithicTokens.motion.hoverIn) }
            }
        }
        HoverHandler {
            id: stepHover
            enabled: step.offered
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            enabled: step.offered
            onTapped: step.stepped()
        }
    }

    Stepper {
        anchors.left: parent.left
        glyph: "chevron_left"
        offered: root.overflow && !root.atStart
        onStepped: root.scrollBy(-flick.width * 0.8, true)
    }
    Stepper {
        anchors.right: parent.right
        glyph: "chevron_right"
        offered: root.overflow && !root.atEnd
        onStepped: root.scrollBy(flick.width * 0.8, true)
    }

    Item {
        y: root.lineHeight
        width: parent.width
        height: root.footHeight
        visible: root.footHeight > 0.5
        clip: true

        Rectangle {
            x: root.inset
            width: parent.width - root.inset * 2
            height: Qt.colorEqual(root.rule, "transparent") ? 0 : Math.max(1, Math.round(root.u))
            color: root.rule
        }
        Label {
            x: root.inset
            width: parent.width - root.inset * 2
            height: Math.round(24 * root.u)
            verticalAlignment: Text.AlignVCenter
            text: root.hint
            typeRole: "caption"
            inkRole: "fg2"
        }
    }
}
