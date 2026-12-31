import QtQuick
import Lithic
import "look"

// Lithic 8 px tick ruler (every 5th tick tall) with an optional accent span or
// riding marker. Collapses to a crisp 1 px hairline in non-engraved styles.
Item {
    id: root

    property real pitch: 8
    property real markerRatio: -1
    property real fillRatio: -1
    property color ink: GameBarTone.line
    property color accent: GameBarTone.select

    readonly property real _scale: Lithic.scaleOf(root)
    readonly property bool engraved: GameBarTone.engraved

    implicitHeight: root.engraved ? Math.round(7 * root._scale) : LithicTokens.size.hairline

    Canvas {
        id: ticks
        anchors.fill: parent
        visible: root.engraved

        property color tickInk: root.ink
        onTickInkChanged: requestPaint()
        onWidthChanged: requestPaint()
        onHeightChanged: requestPaint()

        onPaint: {
            const c = getContext("2d");
            c.reset();
            if (width <= 0 || height <= 0)
                return;
            const step = Math.max(4, Math.round(root.pitch * root._scale));
            const h = height;
            const shortTop = Math.round(h * 0.45);
            c.fillStyle = ticks.tickInk;
            for (let i = 0; i * step <= width; i++) {
                const tall = i % 5 === 0;
                const y = tall ? 0 : shortTop;
                c.fillRect(i * step, y, 1, h - y);
            }
            c.fillRect(0, h - 1, width, 1);
        }
    }

    Rectangle {
        visible: !root.engraved
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        height: LithicTokens.size.hairline
        color: root.ink
    }

    Rectangle {
        visible: root.fillRatio >= 0
        anchors.left: parent.left
        anchors.bottom: parent.bottom
        height: root.engraved ? Math.max(2, Math.round(2 * root._scale)) : LithicTokens.size.hairline
        width: Math.max(0, Math.min(1, root.fillRatio)) * parent.width
        color: root.accent

        ChiselNumberBehavior on width { mark: true }
    }

    Rectangle {
        visible: root.markerRatio >= 0 && root.fillRatio < 0
        anchors.bottom: parent.bottom
        x: Math.max(0, Math.min(1, root.markerRatio)) * Math.max(0, parent.width - width)
        width: Math.round(24 * root._scale)
        height: Math.max(2, Math.round(3 * root._scale))
        color: root.accent

        ChiselNumberBehavior on x { mark: true }
    }
}
