pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import shell.services

Column {
    id: root
    spacing: 10
    property int tab: 0
    readonly property var pages: [
        [
            ["size", "Icons"],
            ["gap", "Spacing"],
            ["width", "Widgets"],
            ["type", "Text"],
            ["minutes", "Timer minutes"],
            ["widgetAlign", "Widget alignment", ["Left", "Centre", "Right"]],
            ["keys", "Player, next space, run group", ["Ctrl M, Tab, Enter", "Alt M, S, Enter"]]
        ],
        [
            ["quality", "Quality", ["Low", "Frost", "Optics"]],
            ["background", "Background", ["Ryogami", "Folds", "Moving folds"]],
            ["palette", "Folds colour", ["Indigo", "Violet", "Teal", "Theme"]],
            ["blur", "Blur"],
            ["opacity", "Opacity"],
            ["curve", "Corners"],
            ["border", "Outline"],
            ["shadow", "Text shadow", ["Off", "On"]],
            ["speed", "Motion speed"],
            ["reduce", "Reduce motion", ["Off", "On"]]
        ],
        [
            ["shelf", "Show dock", ["Off", "On"]],
            ["shelfWeather", "Weather widget", ["Off", "On"]],
            ["shelfMusic", "Music widget", ["Off", "On"]],
            ["dock", "Icon size"],
            ["zoom", "Magnify"],
            ["edge", "Edge", ["Bottom", "Left", "Right", "Top"]],
            ["align", "Alignment", ["Start", "Centre", "End"]],
            ["hide", "Hide", ["Never", "Smart", "Always"]]
        ],
        [
            ["island", "Width"],
            ["inset", "Top margin"],
            ["position", "Alignment", ["Left", "Centre", "Right"]]
        ]
    ]
    Flow {
        width: parent.width
        spacing: 6
        Repeater {
            model: ["Layout", "Material", "Dock", "Island"]
            delegate: Chip {
                required property int index
                required property string modelData
                text: modelData
                selected: index === root.tab
                onClicked: root.tab = index
            }
        }
    }
    Repeater {
        model: root.pages[root.tab]
        delegate: Column {
            id: setting
            required property var modelData
            readonly property string key: modelData[0]
            width: root.width
            spacing: 4
            LabelText {
                text: setting.modelData[1] + (setting.modelData[2] ? "" : "    " + Preferences.get(setting.key))
            }
            Flow {
                width: parent.width
                spacing: 4
                Repeater {
                    model: setting.modelData[2] || []
                    delegate: Chip {
                        required property int index
                        required property string modelData
                        text: modelData
                        selected: Preferences.get(setting.key) === index
                        onClicked: Preferences.style(setting.key, index)
                    }
                }
            }
            RangeControl {
                visible: !setting.modelData[2]
                width: parent.width
                from: Preferences.limits[setting.key][0]
                to: Preferences.limits[setting.key][1]
                stepSize: 1
                value: Preferences.get(setting.key)
                onMoved: Preferences.style(setting.key, value)
            }
        }
    }
    Flow {
        width: parent.width
        spacing: 6
        Chip {
            text: "Export"
            onClicked: Preferences.exportPreset()
        }
        Chip {
            text: "Import"
            onClicked: Preferences.importPreset()
        }
        Chip {
            text: "Reset"
            onClicked: Preferences.reset()
        }
        Chip {
            text: "Restore"
            enabled: !!Preferences.previous
            onClicked: Preferences.restore()
        }
    }
}
