import QtQuick
import QtQuick.Shapes

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string tone: "idle"
    property real fillFraction: tone === "idle" ? 0 : 1
    property alias progress: root.fillFraction
    property real size: root._s.size.flakeNominal
    property color outline: Lithic.vein
    property real outlineWidth: root._s.size.flakeOutline
    property color fill: Lithic.stone(tone)
    readonly property real _halfOutline: outlineWidth / 2
    implicitWidth: size * root._s.size.flakeWidthRatio
    implicitHeight: size * root._s.size.flakeHeightRatio

    // the round styles show a dot: a ring while idle, and the dot growing in it
    Rectangle {
        anchors.centerIn: parent
        visible: root._s.look.layer && root.fillFraction < 1
        width: root.height
        height: width
        radius: width / 2
        color: "transparent"
        border.color: root.tone === "idle" ? Lithic.fg3 : root.outline
        border.width: root.outlineWidth
    }
    Rectangle {
        anchors.centerIn: parent
        visible: root._s.look.layer && width > 0
        width: root.height * Math.max(0, Math.min(1, root.fillFraction))
        height: width
        radius: width / 2
        color: root.fill
    }

    Shape {
        visible: !root._s.look.layer
        anchors.fill: parent
        antialiasing: true
        ShapePath {
            fillColor: "transparent"
            strokeColor: root.outline
            strokeWidth: root.outlineWidth
            joinStyle: ShapePath.MiterJoin
            startX: root.height
            startY: root._halfOutline
            PathLine { x: root.width - root._halfOutline; y: root._halfOutline }
            PathLine { x: root.width - root.height; y: root.height - root._halfOutline }
            PathLine { x: root._halfOutline; y: root.height - root._halfOutline }
            PathLine { x: root.height; y: root._halfOutline }
        }
    }

    Item {
        width: Math.max(0, Math.min(1, root.fillFraction)) * root.width
        height: root.height
        clip: true
        visible: width > 0 && !root._s.look.layer

        Shape {
            width: root.width
            height: root.height
            antialiasing: true
            ShapePath {
                fillColor: root.fill
                strokeColor: "transparent"
                startX: root.height
                startY: 0
                PathLine { x: root.width; y: 0 }
                PathLine { x: root.width - root.height; y: root.height }
                PathLine { x: 0; y: root.height }
                PathLine { x: root.height; y: 0 }
            }
        }
    }
}
