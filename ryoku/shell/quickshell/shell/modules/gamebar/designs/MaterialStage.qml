pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../look"

// Material 3 Expressive Stage:
//   - Soft tonal scrim
//   - While dragging: a springing, rounded translucent `container` landing
//     silhouette that snaps fluidly to where the card will land before drop!
Item {
    id: root

    required property Item stage
    readonly property real s: root.stage.s

    function pulse(xLine, yLine) {}

    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(GameBarTone.scrim.r, GameBarTone.scrim.g, GameBarTone.scrim.b, root.stage.dim * 0.88)
        opacity: (root.stage.stripUp ? 1 : 0) * root.stage.reveal
        Behavior on opacity {
            NumberAnimation { duration: root.stage.fadeMs; easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curveTint }
        }
    }

    // Soft dot grid while dragging
    Canvas {
        id: dotGrid
        anchors.fill: parent
        visible: root.stage.dragging && root.stage.showGrid && root.stage.gridStep > 0
        opacity: visible ? 0.65 : 0
        property real step: root.stage.gridStep
        property real alpha: root.stage.gridAlpha
        property color ink: GameBarTone.ink3
        onVisibleChanged: if (visible) requestPaint()
        onWidthChanged: if (visible) requestPaint()
        onHeightChanged: if (visible) requestPaint()
        onStepChanged: if (visible) requestPaint()
        onPaint: {
            const c = getContext("2d");
            c.reset();
            if (!visible || step < 12)
                return;
            c.fillStyle = Lithic.alpha(ink, Math.min(1, alpha * 0.9));
            const r = Math.max(1.5, 1.5 * root.s);
            for (let y = step; y < height; y += step) {
                for (let x = step; x < width; x += step) {
                    c.beginPath();
                    c.arc(x, y, r, 0, Math.PI * 2);
                    c.fill();
                }
            }
        }
    }

    // Springing M3 Expressive snap landing ghost
    Rectangle {
        visible: root.stage.dragging && root.stage.snapPreview.width > 0
        x: root.stage.snapPreview.x
        y: root.stage.snapPreview.y
        width: root.stage.snapPreview.width
        height: root.stage.snapPreview.height
        radius: Lithic.cornerRadius(LithicTokens.cut.large * root.s, width, height, "material")
        color: Lithic.alpha(GameBarTone.container, 0.28)
        border.width: Math.max(2, Math.round(2 * root.s))
        border.color: Lithic.alpha(GameBarTone.select, 0.72)
        antialiasing: true

        Behavior on x {
            NumberAnimation { duration: GameBarTone.dur(220); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springDefault }
        }
        Behavior on y {
            NumberAnimation { duration: GameBarTone.dur(220); easing.type: Easing.BezierSpline; easing.bezierCurve: GameBarTone.springDefault }
        }
    }
}
