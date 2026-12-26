pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../look"

Item {
    id: root

    required property Item stage
    readonly property real s: root.stage.s

    function pulse(xLine, yLine) {}

    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(GameBarTone.scrim.r, GameBarTone.scrim.g, GameBarTone.scrim.b, root.stage.dim * 0.9)
        opacity: (root.stage.stripUp ? 1 : 0) * root.stage.reveal
        Behavior on opacity {
            NumberAnimation { duration: root.stage.fadeMs; easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.fluentIn }
        }
    }

    // WinUI 3 Snap-Assist preview pane
    Rectangle {
        visible: root.stage.dragging && root.stage.snapPreview.width > 0
        x: root.stage.snapPreview.x
        y: root.stage.snapPreview.y
        width: root.stage.snapPreview.width
        height: root.stage.snapPreview.height
        radius: Lithic.cornerRadius(LithicTokens.cut.mid * root.s, width, height, "fluent")
        color: Lithic.alpha(GameBarTone.select, 0.12)
        border.width: 1
        border.color: Lithic.alpha(GameBarTone.select, 0.65)
        antialiasing: true

        Behavior on x {
            NumberAnimation { duration: GameBarTone.dur(140); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.fluentIn }
        }
        Behavior on y {
            NumberAnimation { duration: GameBarTone.dur(140); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.fluentIn }
        }
    }

    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineX >= 0
        x: Math.round(root.stage.snapLineX)
        y: 0
        width: 1
        height: parent.height
        color: Lithic.alpha(GameBarTone.select, 0.65)
    }
    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineY >= 0
        x: 0
        y: Math.round(root.stage.snapLineY)
        width: parent.width
        height: 1
        color: Lithic.alpha(GameBarTone.select, 0.65)
    }
}
