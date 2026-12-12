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
            ["breakMinutes","Break minutes"],
            ["widgetAlign", "Widget alignment", ["Left", "Centre", "Right"]],
            ["keys", "Player, next space, run group", ["Ctrl M, Tab, Enter", "Alt M, S, Enter"]]
        ],
        [
            ["quality", "Quality", ["Low", "Frost", "Optics"]],
            ["wallpaperBlur", "Wallpaper blur"],
            ["blur", "Launcher glass refraction"],
            ["glassTint", "Liquid glass tint"],
            ["glassLiquid", "Liquid glass strength"],
            ["glassBlur", "Liquid glass blur"],
            ["opacity", "Opacity"],
            ["curve", "Corners"],
            ["border", "Outline"],
            ["shadow", "Text shadow", ["Off", "On"]],
            ["speed", "Motion speed"],
            ["reduce", "Reduce motion", ["Off", "On"]]
        ],
        [
            ["shelf", "Show dock", ["Off", "On"]],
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
        delegate: Rectangle {
            id: setting
            required property var modelData
            readonly property string key: modelData[0]
            width: root.width
            height: setting.modelData[2] ? 64 : 58
            radius: 12
            color: "#13ffffff"
            LabelText {
                x: 14
                width: parent.width * 0.46
                anchors.verticalCenter: parent.verticalCenter
                text: setting.modelData[1]
                font.pixelSize: 14
            }
            Flow {
                anchors.right: parent.right
                anchors.rightMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width * 0.51
                spacing: 4
                Repeater {
                    model: setting.modelData[2] || []
                    delegate: Chip {
                        required property int index
                        required property string modelData
                        text: modelData
                        implicitHeight: 30
                        selected: Preferences.get(setting.key) === index
                        onClicked: Preferences.style(setting.key, index)
                    }
                }
            }
            RangeControl {
                visible: !setting.modelData[2]
                anchors.right: valueLabel.left
                anchors.rightMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width * 0.40
                from: Preferences.limits[setting.key][0]
                to: Preferences.limits[setting.key][1]
                stepSize: 1
                value: Preferences.get(setting.key)
                onMoved: Preferences.style(setting.key, value)
            }
            LabelText {
                id: valueLabel
                visible: !setting.modelData[2]
                anchors.right: parent.right
                anchors.rightMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                width: 32
                text: Preferences.get(setting.key)
                horizontalAlignment: Text.AlignRight
                color: "#bbbbc2"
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
            property bool confirming: false
            text: confirming ? "Confirm" : "Reset"
            onClicked: {
                if (confirming) Preferences.reset();
                confirming = !confirming;
            }
            Timer { running: parent.confirming; interval: 3500; onTriggered: parent.confirming=false }
        }
        Chip {
            text: "Restore"
            enabled: !!Preferences.previous
            onClicked: Preferences.restore()
        }
    }
}
