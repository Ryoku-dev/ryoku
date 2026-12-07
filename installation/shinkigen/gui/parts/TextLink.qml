import QtQuick
import Lithic

// a quiet text action: an optional glyph and words in the accent, 28u tall. Lights to fg
// under the pointer; activated() on a tap
Item {
    id: root

    property string text: ""
    property string glyph: ""
    property color ink: Lithic.sel
    property real unit: Lithic.scaleOf(root) / 0.92

    signal activated()

    implicitWidth: Math.round(row.width + 8 * root.unit)
    implicitHeight: Math.round(28 * root.unit)
    opacity: root.enabled ? 1 : 0.45

    Magnet {
        id: hover
        label: root.text
        enabled: root.enabled
    }
    TapHandler {
        enabled: root.enabled
        onTapped: root.activated()
    }

    Row {
        id: row
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(6 * root.unit)

        Glyph {
            anchors.verticalCenter: parent.verticalCenter
            visible: root.glyph.length > 0
            name: root.glyph
            size: 14
            ink: hover.hovered ? Lithic.fg : root.ink
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: root.text
            typeRole: "label"
            ink: hover.hovered ? Lithic.fg : root.ink
            font.pixelSize: Math.round(13 * root.unit)
            elide: Text.ElideNone
        }
    }
}
