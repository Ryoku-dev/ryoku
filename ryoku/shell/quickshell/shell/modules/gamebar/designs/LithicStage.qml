pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../look"

// Lithic's Drafting-Table Stage (matching ryoshot's LithicSelection):
//   - Dimmed backdrop + monitor-edge drafting rulers (top & left edges) +
//     four corner print-register crosses
//   - While dragging: print crop marks (L-brackets) around the grabbed card,
//     dot-plus registration grid, live luminous dimension lines to screen edges,
//     and a crisp snap-lock flash on drop.
Item {
    id: root

    required property Item stage
    readonly property real s: root.stage.s

    property real flashX: -1
    property real flashY: -1
    property real flashOpacity: 0

    function pulse(xLine, yLine) {
        if (GameBarTone.reduceMotion || (xLine < 0 && yLine < 0))
            return;
        root.flashX = xLine;
        root.flashY = yLine;
        flashAnim.restart();
    }

    NumberAnimation {
        id: flashAnim
        target: root
        property: "flashOpacity"
        from: 0.9
        to: 0
        duration: GameBarTone.dur(260)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curveTint
        onFinished: {
            root.flashX = -1;
            root.flashY = -1;
        }
    }

    // Scrim
    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(GameBarTone.scrim.r, GameBarTone.scrim.g, GameBarTone.scrim.b, root.stage.dim)
        opacity: (root.stage.stripUp ? 1 : 0) * root.stage.reveal
        Behavior on opacity {
            NumberAnimation { duration: root.stage.fadeMs; easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curveTint }
        }
    }

    // Drafting-table edge rulers & corner print-register marks (painted once per size/ink)
    Canvas {
        id: edgeRulers
        anchors.fill: parent
        opacity: (root.stage.stripUp ? 1 : 0) * root.stage.reveal
        Behavior on opacity {
            NumberAnimation { duration: root.stage.fadeMs; easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curveTint }
        }

        property color ink: GameBarTone.ink
        property bool dark: GameBarTone.dark
        property real sc: root.s
        onWidthChanged: requestPaint()
        onHeightChanged: requestPaint()
        onInkChanged: requestPaint()
        onDarkChanged: requestPaint()
        onScChanged: requestPaint()

        onPaint: {
            const c = getContext("2d");
            c.reset();
            if (width <= 0 || height <= 0)
                return;

            const minor = Math.max(8, Math.round(16 * sc));
            const tickS = Math.round(4 * sc);
            const tickL = Math.round(9 * sc);
            const dimTick = Lithic.alpha(ink, dark ? 0.16 : 0.22);
            const majTick = Lithic.alpha(ink, dark ? 0.30 : 0.36);

            // Top and bottom drafting ticks
            for (let x = minor, i = 1; x < width - minor; x += minor, i++) {
                const major = i % 5 === 0;
                c.fillStyle = major ? majTick : dimTick;
                const len = major ? tickL : tickS;
                c.fillRect(x, 0, 1, len);
                c.fillRect(x, height - len, 1, len);
            }
            // Left and right drafting ticks
            for (let y = minor, i = 1; y < height - minor; y += minor, i++) {
                const major = i % 5 === 0;
                c.fillStyle = major ? majTick : dimTick;
                const len = major ? tickL : tickS;
                c.fillRect(0, y, len, 1);
                c.fillRect(width - len, y, len, 1);
            }

            // Corner print-register crosses
            const m = Math.round(22 * sc);
            const arm = Math.round(7 * sc);
            c.fillStyle = Lithic.alpha(ink, dark ? 0.38 : 0.42);
            const pts = [[m, m], [width - m, m], [m, height - m], [width - m, height - m]];
            for (let i = 0; i < pts.length; i++) {
                c.fillRect(pts[i][0] - arm, pts[i][1], arm * 2 + 1, 1);
                c.fillRect(pts[i][0], pts[i][1] - arm, 1, arm * 2 + 1);
            }
        }
    }

    // Registration dot-plus matrix while dragging
    Canvas {
        id: dragGrid
        anchors.fill: parent
        visible: root.stage.dragging && root.stage.showGrid && root.stage.gridStep > 0
        opacity: visible ? root.stage.reveal : 0
        property real step: root.stage.gridStep
        property real alpha: root.stage.gridAlpha
        property color ink: GameBarTone.ink3
        onVisibleChanged: if (visible) requestPaint()
        onWidthChanged: if (visible) requestPaint()
        onHeightChanged: if (visible) requestPaint()
        onStepChanged: if (visible) requestPaint()
        onAlphaChanged: if (visible) requestPaint()
        onPaint: {
            const c = getContext("2d");
            c.reset();
            if (!visible || step < 8)
                return;
            const dot = Lithic.alpha(ink, Math.min(1, alpha * 0.85));
            const plus = Lithic.alpha(ink, Math.min(1, alpha * 1.45));
            const arm = Math.max(2, Math.round(3 * root.s));
            let gy = 0;
            for (let y = step; y < height; y += step, gy++) {
                let gx = 0;
                for (let x = step; x < width; x += step, gx++) {
                    if (gx % 3 === 0 && gy % 3 === 0) {
                        c.fillStyle = plus;
                        c.fillRect(Math.round(x) - arm, Math.round(y), arm * 2 + 1, 1);
                        c.fillRect(Math.round(x), Math.round(y) - arm, 1, arm * 2 + 1);
                    } else {
                        c.fillStyle = dot;
                        c.fillRect(Math.round(x), Math.round(y), 2, 2);
                    }
                }
            }
        }
    }

    // Print crop marks (L-brackets) around the snapped landing slot while dragging
    Item {
        visible: root.stage.dragging && root.stage.snapPreview.width > 0
        readonly property rect r: root.stage.snapPreview
        readonly property real off: Math.round(4 * root.s)
        readonly property real arm: Math.round(16 * root.s)
        readonly property real t: Math.max(2, Math.round(2 * root.s))

        // Dashed/faint landing outline
        Rectangle {
            x: parent.r.x
            y: parent.r.y
            width: parent.r.width
            height: parent.r.height
            color: Lithic.alpha(GameBarTone.select, 0.04)
            border.width: 1
            border.color: Lithic.alpha(GameBarTone.select, 0.45)
        }

        Repeater {
            model: [
                { sx: 1, sy: 1 }, { sx: -1, sy: 1 },
                { sx: -1, sy: -1 }, { sx: 1, sy: -1 }
            ]
            delegate: Item {
                required property var modelData
                readonly property real cx: modelData.sx > 0 ? parent.r.x - parent.off : parent.r.x + parent.r.width + parent.off
                readonly property real cy: modelData.sy > 0 ? parent.r.y - parent.off : parent.r.y + parent.r.height + parent.off

                Rectangle {
                    x: modelData.sx > 0 ? cx : cx - parent.parent.arm
                    y: modelData.sy > 0 ? cy : cy - parent.parent.t
                    width: parent.parent.arm
                    height: parent.parent.t
                    color: GameBarTone.select
                }
                Rectangle {
                    x: modelData.sx > 0 ? cx : cx - parent.parent.t
                    y: modelData.sy > 0 ? cy : cy - parent.parent.arm
                    width: parent.parent.t
                    height: parent.parent.arm
                    color: GameBarTone.select
                }
            }
        }
    }

    // Luminous snap sightlines
    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineX >= 0
        x: Math.round(root.stage.snapLineX)
        y: 0
        width: 1
        height: parent.height
        color: GameBarTone.select
        opacity: 0.78
    }
    Rectangle {
        visible: root.stage.dragging && root.stage.snapLineY >= 0
        x: 0
        y: Math.round(root.stage.snapLineY)
        width: parent.width
        height: 1
        color: GameBarTone.select
        opacity: 0.78
    }

    // Lock-flash pulse on drop
    Rectangle {
        visible: root.flashOpacity > 0 && root.flashX >= 0
        x: Math.round(root.flashX)
        y: 0
        width: 2
        height: parent.height
        color: GameBarTone.select
        opacity: root.flashOpacity
    }
    Rectangle {
        visible: root.flashOpacity > 0 && root.flashY >= 0
        x: 0
        y: Math.round(root.flashY)
        width: parent.width
        height: 2
        color: GameBarTone.select
        opacity: root.flashOpacity
    }
}
