import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../look"
import "../.."

// A line of text the user types, in the design's row: the title at the left and
// the field at the right, as Lithic's mono plaque, Material's filled field,
// Adwaita's entry and Fluent's text box.
Field {
    id: tr

    property string text: ""
    property string placeholder: ""
    property int maxLength: 32
    signal edited(string v)

    titleWidth: Math.round(84 * tr.u)
    fillTrailing: true

    Item {
        width: parent.width
        height: Math.round((Look.lithic ? 28 : 36) * tr.u)

        CutRect {
            visible: Look.lithic
            anchors.fill: parent
            design: "lithic"
            cut: Look.cutSm * tr.u
            fill: Lithic.alpha(Look.fg, 0.06)
        }
        Rectangle {
            visible: !Look.lithic
            anchors.fill: parent
            radius: (Look.material ? 4 : Look.adwaita ? 6 : 4) * tr.u
            color: Lithic.alpha(Look.fg, 0.06)
        }

        TextInput {
            id: input
            anchors.fill: parent
            anchors.leftMargin: Math.round(10 * tr.u)
            anchors.rightMargin: Math.round(10 * tr.u)
            verticalAlignment: TextInput.AlignVCenter
            clip: true
            text: tr.text
            maximumLength: tr.maxLength
            color: Look.fg
            selectionColor: Look.sel
            selectedTextColor: Look.accentInk
            selectByMouse: true
            font.family: Look.lithic ? Look.mono : Look.sans
            font.pixelSize: Math.round((Look.lithic ? 11 : 13) * tr.u)
            renderType: Text.CurveRendering
            onTextEdited: tr.edited(input.text)
        }
        Text {
            visible: input.text.length === 0 && !input.activeFocus
            anchors.verticalCenter: parent.verticalCenter
            x: input.x
            text: tr.placeholder
            color: Look.fg3
            font.family: input.font.family
            font.pixelSize: input.font.pixelSize
            renderType: Text.CurveRendering
        }
    }
}
