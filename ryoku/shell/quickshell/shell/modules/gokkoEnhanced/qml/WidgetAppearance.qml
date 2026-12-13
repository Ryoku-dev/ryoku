pragma ComponentBehavior: Bound
import QtQuick

Column {
    id: root
    property bool launcher: false
    required property var options
    signal changed(string key, var value)
    spacing: 8
    LabelText { text: "Widget background"; font.weight: Font.DemiBold }
    GlassComboBox {
        width: parent.width
        model: root.launcher ? ["Automatic", "Solid colour", "Frosted", "No background"] : ["Automatic", "Solid colour", "Frosted", "No background", "Liquid Glass"]
        currentIndex: root.options.material === undefined && root.options.background === 1 ? 3 : root.launcher && root.options.material === 4 ? 2 : root.options.material || 0
        onActivated: i => {
            root.changed("material", i)
        }
    }
    Flow {
        width: parent.width
        spacing: 7
        Repeater {
            model: ["#17181b", "#292b31", "#eee7dd", "#fafafa", "#183b4d", "#295e56", "#78384d", "#504280", "#df8b36"]
            delegate: Rectangle {
                required property string modelData
                width: 29; height: 29; radius: 8
                color: modelData
                border.width: root.options.tint === modelData ? 2 : 1
                border.color: root.options.tint === modelData ? "#73baff" : "#50ffffff"
                TapHandler {
                    onTapped: {
                        root.changed("material", 1)
                        root.changed("tint", parent.modelData)
                    }
                }
            }
        }
        Chip { text: "Reset colour"; onClicked: root.changed("tint", undefined) }
    }
    Row {
        width: parent.width
        spacing: 8
        LabelText { width: parent.width*.35; height: 32; text: "Opacity" }
        RangeControl {
            width: parent.width*.60; from: 20; to: 100
            value: root.options.opacity ?? (root.options.material === 2 ? 48 : 100)
            onMoved: root.changed("opacity", Math.round(value))
        }
    }
}
