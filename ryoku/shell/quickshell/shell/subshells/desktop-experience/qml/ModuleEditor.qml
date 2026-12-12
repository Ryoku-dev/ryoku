pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services
import "Layouts.js" as L

Column {
    id: root
    required property var desk
    property string surface: "launcher"
    readonly property var current: desk.layout
    readonly property var choices: surface === "dock" ? L.dockOptions : surface === "notch" ? L.notchOptions : L.widgetNames
    readonly property var selected: surface === "dock" ? L.dockModules(current, !!Preferences.get("shelfWeather"), !!Preferences.get("shelfMusic")) : L.modules(current, surface)
    readonly property var previewable: ["Time","Music","Weather","Calendar","Month","System","Battery","Network","Storage","Timer"]
    readonly property string field: surface === "dock" ? "dockModules" : surface === "notch" ? "notchWidgets" : "widgets"
    spacing: 12

    function save(list) {
        desk.update({[field]: list});
    }
    function resize(kind, value) {
        const sizes = Object.assign({}, current.moduleSizes || {});
        sizes[surface + ":" + kind] = value;
        desk.update({moduleSizes: sizes});
    }
    SystemClock { id: previewClock; precision: SystemClock.Minutes }
    Row {
        spacing: 6
        Repeater {
            model: [["launcher","Launchpad"],["notch","Island"],["dock","Dock"]]
            delegate: Chip {
                required property var modelData
                text: modelData[1]
                selected: root.surface === modelData[0]
                onClicked: root.surface = modelData[0]
            }
        }
    }
    LabelText {
        text: "Your layout"
        font.pixelSize: 19
        font.weight: Font.DemiBold
    }
    LabelText {
        width: parent.width
        text: "Drag the handle to reorder. Choose a size or remove a module."
        font.pixelSize: 12
        color: "#b6b6c0"
    }
    Column {
        id: selectedRows
        width: parent.width
        spacing: 7
        Repeater {
            id: selectedRepeater
            model: root.selected
            delegate: Plate {
                id: row
                required property string modelData
                required property int index
                width: selectedRows.width
                height: 66
                cut: 15
                color: "#392f3038"
                z: reorder.active ? 10 : 0
                transform: Translate { y: reorder.active ? reorder.displacement : 0 }
                LabelText {
                    id: handle
                    x: 8
                    width: 34
                    height: parent.height
                    text: "⠿"
                    font.pixelSize: 25
                    horizontalAlignment: Text.AlignHCenter
                    DragHandler {
                        id: reorder
                        target: null
                        xAxis.enabled: false
                        property real displacement: 0
                        onActiveTranslationChanged: if (active) displacement = activeTranslation.y
                        onActiveChanged: {
                            if (active) displacement = 0;
                            else if (Math.abs(displacement) > 8)
                                root.save(L.reorderAt(root.selected, row.index, row.index + Math.round(displacement / (row.height + selectedRows.spacing))));
                        }
                    }
                    HoverHandler { cursorShape: Qt.SizeVerCursor }
                }
                Column {
                    anchors.left: handle.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 3
                    LabelText { text: row.modelData; font.pixelSize: 15; font.weight: Font.DemiBold }
                    Row {
                        spacing: 4
                        Repeater {
                            model: row.modelData === "Apps" || row.modelData === "Launcher" ? [] : ["S","M","L"]
                            delegate: Chip {
                                required property int index
                                required property string modelData
                                text: modelData
                                width: 30
                                implicitHeight: 23
                                padding: 0
                                selected: L.moduleSize(root.current, root.surface, row.modelData) === index + 1
                                onClicked: root.resize(row.modelData, index + 1)
                            }
                        }
                    }
                }
                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 8
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 4
                    Chip { text: "↑"; width: 29; enabled: row.index > 0; onClicked: root.save(L.move(root.selected,row.index,row.index-1)) }
                    Chip { text: "↓"; width: 29; enabled: row.index < root.selected.length-1; onClicked: root.save(L.move(root.selected,row.index,row.index+1)) }
                    Chip { text: "−"; width: 29; onClicked: root.save(L.toggle(root.selected,row.modelData)) }
                }
            }
        }
        LabelText { visible: !root.selected.length; text: "No modules selected"; color: "#b6b6c0" }
    }
    LabelText { text: "Add modules"; font.pixelSize: 19; font.weight: Font.DemiBold }
    Flow {
        width: parent.width
        spacing: 9
        Repeater {
            model: root.choices.filter(k => !root.selected.includes(k))
            delegate: Item {
                id: option
                required property string modelData
                width: Math.floor((root.width - 18) / 3)
                height: 138
                Plate {
                    anchors.fill: parent
                    color: "#302c303a"
                    cut: 14
                    Item {
                        id: previewArea
                        anchors.top: parent.top
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.margins: 7
                        height: parent.height - 35
                        clip: true
                        Loader {
                            anchors.centerIn: parent
                            active: root.previewable.includes(option.modelData)
                            width: option.modelData === "Music" ? 230 : 160
                            height: 145
                            scale: Math.min(previewArea.width / width, previewArea.height / height)
                            sourceComponent: WidgetCard {
                                kind: option.modelData === "Month" ? "Calendar" : option.modelData
                                presentation: option.modelData === "Month" ? "dots" : kind === "Time" && root.surface === "notch" ? "analog" : kind === "Music" && root.surface === "launcher" ? "vinyl" : "cover"
                                layout: root.current
                                owner: "module-preview-" + root.desk.output + "-" + option.modelData
                                clock: previewClock
                                enabled: false
                            }
                        }
                        LabelText {
                            anchors.centerIn: parent
                            visible: !root.previewable.includes(option.modelData)
                            text: ({"Apps":"▦","Launcher":"⌕","Clipboard":"▤","Notes":"✎","Photo":"▧","Shortcuts":"↗"})[option.modelData] || "+"
                            font.pixelSize: 32
                        }
                    }
                    LabelText {
                        anchors.bottom: parent.bottom
                        anchors.bottomMargin: 12
                        anchors.horizontalCenter: parent.horizontalCenter
                        text: option.modelData
                    }
                    Chip {
                        anchors.top: parent.top
                        anchors.right: parent.right
                        anchors.margins: 5
                        width: 24
                        implicitHeight: 24
                        padding: 0
                        text: "+"
                        onClicked: root.save(root.selected.concat(option.modelData))
                    }

                }
            }
        }
    }
}
