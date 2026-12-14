import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// a colour: one of the card's own with a press, or any other typed or picked
Column {
    id: root
    property string title: ""
    // undefined while the chosen layers differ
    property var value: undefined
    property var swatches: []
    property Item overlayParent: null
    signal picked(string hex)

    spacing: LithicTokens.space.s1
    Label {
        visible: root.title !== ""
        width: parent.width
        text: root.value === undefined ? I18n.tr("%1: mixed").replace("%1", root.title) : root.title
        typeRole: "label"
        inkRole: "fg2"
    }
    // the field drops to a line of its own where the colour's code would not fit beside the four
    Flow {
        id: line
        readonly property real beside: width - own.count * (28 + spacing)
        width: parent.width
        spacing: LithicTokens.space.s1
        Repeater {
            id: own
            model: root.swatches
            delegate: Swatch {
                required property var modelData
                color: modelData.color
                label: modelData.label
                chosen: !!root.value && Qt.colorEqual(root.value, modelData.color)
                onPicked: root.picked(String(modelData.color))
            }
        }
        ColorField {
            id: field
            width: line.beside >= 150 ? line.beside : line.width
            swatches: root.swatches
            overlayParent: root.overlayParent
            accessibleName: root.title
            Binding on color {
                value: root.value || "#ffffff"
            }
            onPicked: c => root.picked(field.formatHex(c))
        }
    }
}
