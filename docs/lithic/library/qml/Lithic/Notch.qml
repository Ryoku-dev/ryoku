import QtQuick
import QtQuick.Shapes

// a small mark that something here needs the reader. Lithic cuts it into a corner of the
// plate; the other styles set a round badge on the glyph
Item {
    id: root

    readonly property var _s: Lithic.styleOf(root)
    readonly property real _scale: Lithic.scaleOf(root)
    readonly property bool dot: _s.look.badge === "dot"
    property real size: LithicTokens.cut.notch * _scale
    property color fill: Lithic.vein
    property alias toneColor: root.fill
    property string corner: "topLeft"
    // the glyph in the middle of the parent that a badge sits on, 0 for none
    property real glyphSize: 0
    // what a badge counts, empty for a plain dot
    property string count: ""

    readonly property bool _right: corner === "topRight" || corner === "bottomRight"
    readonly property bool _bottom: corner === "bottomLeft" || corner === "bottomRight"

    implicitWidth: dot ? Math.max(implicitHeight, countLabel.visible ? countLabel.implicitWidth + 8 * _scale : 0) : size
    implicitHeight: dot ? (count.length > 0 ? 16 : _s.size.badgeDot) * _scale : size
    x: dot && glyphSize > 0 && parent
       ? Math.round((parent.width + glyphSize * _scale) / 2 - (count.length > 0 ? 12 : 6) * _scale) : 0
    y: dot && glyphSize > 0 && parent
       ? Math.round((parent.height - glyphSize * _scale) / 2 - (count.length > 0 ? 2 * _scale : 0)) : 0

    Rectangle {
        visible: root.dot
        anchors.fill: parent
        radius: height / 2
        color: root.fill
        antialiasing: true

        Label {
            id: countLabel
            anchors.centerIn: parent
            visible: root.dot && root.count.length > 0
            text: root.count
            typeRole: "monoSm"
            ink: Lithic.inkOn(root.fill)
        }
    }

    Loader {
        anchors.fill: parent
        active: !root.dot
        sourceComponent: Component {
            Shape {
                antialiasing: true
                ShapePath {
                    fillColor: root.fill
                    strokeColor: "transparent"
                    startX: root._right ? root.width : 0
                    startY: root._bottom ? root.height : 0
                    PathLine {
                        x: root._right ? root.width - root.size : root.size
                        y: root._bottom ? root.height : 0
                    }
                    PathLine {
                        x: root._right ? root.width : 0
                        y: root._bottom ? root.height - root.size : root.size
                    }
                    PathLine { x: root._right ? root.width : 0; y: root._bottom ? root.height : 0 }
                }
            }
        }
    }
}
