import QtQuick
import QtQuick.Shapes as QS
import Lithic
import "look"

// bottom-right grip: two strokes parallel to the corner (they sit in Lithic's cut)
Item {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    readonly property bool hovered: area.containsMouse || area.pressed
    signal moved(real dx, real dy)
    signal released()
    width: Math.round(16 * root.s)
    height: width
    QS.Shape {
        width: 16; height: 16
        scale: root.s
        transformOrigin: Item.TopLeft
        antialiasing: true
        preferredRendererType: QS.Shape.CurveRenderer
        QS.ShapePath {
            strokeColor: root.hovered ? Lithic.fg2 : Lithic.alpha(Lithic.fg3, 0.8); strokeWidth: 1.25; fillColor: "transparent"; capStyle: QS.ShapePath.RoundCap
            startX: 15; startY: 6
            PathLine { x: 6; y: 15 }
        }
        QS.ShapePath {
            strokeColor: root.hovered ? Lithic.fg2 : Lithic.alpha(Lithic.fg3, 0.8); strokeWidth: 1.25; fillColor: "transparent"; capStyle: QS.ShapePath.RoundCap
            startX: 15; startY: 11
            PathLine { x: 11; y: 15 }
        }
    }
    MouseArea {
        id: area
        anchors.fill: parent
        anchors.margins: -Math.round(4 * root.s)
        hoverEnabled: true
        cursorShape: Qt.SizeFDiagCursor
        property point from
        onPressed: mouse => area.from = mapToGlobal(mouse.x, mouse.y)
        onPositionChanged: mouse => {
            if (!pressed) return;
            const g = mapToGlobal(mouse.x, mouse.y);
            root.moved(g.x - area.from.x, g.y - area.from.y);
            area.from = g;
        }
        onReleased: root.released()
    }
}
