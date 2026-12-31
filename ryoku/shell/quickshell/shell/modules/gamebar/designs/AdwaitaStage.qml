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
        color: Qt.rgba(GameBarTone.scrim.r, GameBarTone.scrim.g, GameBarTone.scrim.b, root.stage.dim * 0.92)
        opacity: (root.stage.stripUp ? 1 : 0) * root.stage.reveal
        Behavior on opacity {
            NumberAnimation { duration: root.stage.fadeMs; easing.type: Easing.OutQuad }
        }
    }

    // Calm landing outline
    Rectangle {
        visible: root.stage.dragging && root.stage.snapPreview.width > 0
        x: root.stage.snapPreview.x
        y: root.stage.snapPreview.y
        width: root.stage.snapPreview.width
        height: root.stage.snapPreview.height
        radius: Lithic.cornerRadius(LithicTokens.cut.large * root.s, width, height, "adwaita")
        color: Lithic.alpha(GameBarTone.ink, 0.06)
        border.width: 1
        border.color: Lithic.alpha(GameBarTone.ink, 0.28)
        antialiasing: true
    }

    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineX >= 0
        x: Math.round(root.stage.snapLineX)
        y: 0
        width: 1
        height: parent.height
        color: Lithic.alpha(GameBarTone.ink, 0.28)
    }
    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineY >= 0
        x: 0
        y: Math.round(root.stage.snapLineY)
        width: parent.width
        height: 1
        color: Lithic.alpha(GameBarTone.ink, 0.28)
    }
}
