pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import "Catalogue.js" as C
import "Layouts.js" as L

Flickable {
    id: root
    required property var studio
    readonly property string section: studio.section
    readonly property var space: studio.space
    readonly property var controls: ({
            General: [["activation", "Launchpad activation", ["Hot corner", "Dock button", "Both"]], ["edge", "Position", ["Bottom", "Left", "Right", "Top"]], ["align", "Alignment", ["Start", "Centre", "End"]], ["hide", "Hide", ["Never", "Smart", "Always"]], ["distance", "Screen distance", 8, 0, 70], ["zoom", "Magnification", 38, 0, 65]],
            Appearance: [["material", "Dock background", ["Glass", "Fill", "Clear"]], ["widgets", "Widget background", ["Automatic / Glass", "Solid colour", "Frosted", "No background"]], ["dock", "Icon size", 48, 30, 80], ["length", "Maximum length", 100, 45, 100]],
            "Dock Items": [["running", "Running apps", ["Hide", "Show"]]],
            Music: [["collapse", "When paused", ["Keep player", "Collapse"]]]
        })
    clip: true
    contentHeight: body.height
    onSectionChanged: contentY = 0
    ScrollBar.vertical: ScrollBar {}
    Column {
        id: body
        width: parent.width - 12
        spacing: 10
        Flow {
            visible: root.section === "Appearance"
            width: parent.width
            spacing: 7
            Repeater {
                model: C.presets
                delegate: Rectangle {
                    id: swatch
                    required property var modelData
                    width: 70
                    height: 38
                    radius: 9
                    color: modelData.fill
                    border.color: root.space.style.fill === modelData.fill ? "white" : "#30ffffff"
                    Rectangle {
                        anchors.centerIn: parent
                        width: 45
                        height: 21
                        radius: 6
                        color: swatch.modelData.tile
                    }
                    TapHandler {
                        onTapped: root.studio.save(Object.assign({}, root.space, {
                            style: Object.assign({}, root.space.style, {
                                tile: swatch.modelData.tile,
                                fill: swatch.modelData.fill,
                                material: 1,
                                widgets: 1
                            })
                        }))
                    }
                }
            }
        }
        Repeater {
            model: root.controls[root.section] || []
            delegate: Rectangle {
                id: setting
                required property var modelData
                readonly property string key: modelData[0]
                readonly property int value: root.space.style[key] ?? (Preferences.limits[key] ? Preferences.get(key) : key === "running" ? 1 : Array.isArray(modelData[2]) ? 0 : modelData[2])
                width: body.width
                height: 58
                radius: 11
                color: "#13ffffff"
                LabelText {
                    x: 14
                    height: parent.height
                    width: parent.width * .45
                    text: setting.modelData[1]
                }
                GlassComboBox {
                    visible: Array.isArray(setting.modelData[2])
                    width: parent.width * .47
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    model: visible ? setting.modelData[2] : []
                    currentIndex: setting.value
                    onActivated: i => root.studio.style(setting.key, i)
                }
                RangeControl {
                    visible: !Array.isArray(setting.modelData[2])
                    width: parent.width * .47
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    from: setting.modelData[3] ?? 0
                    to: setting.modelData[4] ?? 100
                    value: setting.value
                    onMoved: root.studio.style(setting.key, Math.round(value))
                }
            }
        }
        Column {
            width: parent.width
            spacing: 9
            visible: root.section === "Dock Spaces"
            Field {
                width: parent.width
                text: root.space.name
                onEditingFinished: if (text.trim())
                    root.studio.save(Object.assign({}, root.space, {
                        name: text.trim()
                    }))
            }
            Repeater {
                model: root.studio.docks.spaces
                delegate: Chip {
                    required property var modelData
                    required property int index
                    text: modelData.name
                    width: body.width
                    selected: index === root.studio.docks.index
                    onClicked: root.studio.openSpace(index)
                }
            }
            Flow {
                width: parent.width
                spacing: 7
                Chip {
                    text: "New space"
                    enabled: root.studio.docks.spaces.length < 64
                    onClicked: root.studio.append(C.createSpace("Dock " + (root.studio.docks.spaces.length + 1), ["Launcher", "Apps"]))
                }
                Chip {
                    text: "Duplicate"
                    enabled: root.studio.docks.spaces.length < 64
                    onClicked: root.studio.append(Object.assign({}, root.space, {
                        name: root.space.name + " copy"
                    }))
                }
                Chip {
                    text: "Undo"
                    enabled: !!Preferences.previous
                    onClicked: Preferences.restore()
                }
                Chip {
                    property bool confirm: false
                    text: confirm ? "Confirm removal" : "Remove"
                    enabled: root.studio.docks.spaces.length > 1
                    onClicked: {
                        if (!confirm) {
                            confirm = true;
                            return;
                        }
                        const d = root.studio.docks;
                        Preferences.setDocks(root.studio.output, {
                            index: Math.max(0, d.index - 1),
                            spaces: d.spaces.filter((s, i) => i !== d.index)
                        }, true);
                        confirm = false;
                    }
                    Timer {
                        running: parent.confirm
                        interval: 3500
                        onTriggered: parent.confirm = false
                    }
                }
            }
        }
        Flow {
            visible: root.section === "Dock Items"
            width: parent.width
            spacing: 7
            Repeater {
                model: C.extras
                delegate: Chip {
                    required property string modelData
                    text: "+ " + modelData
                    onClicked: root.studio.add(modelData)
                }
            }
        }
        Column {
            visible: ["Dock Items", "Clock", "Music", "Calendar"].includes(root.section)
            width: parent.width
            spacing: 7
            Repeater {
                model: root.space.items
                delegate: Row {
                    id: r
                    required property var modelData
                    required property int index
                    visible: root.section === "Dock Items" || root.section === C.descriptor(modelData.key).group
                    spacing: 7
                    Chip {
                        width: body.width - 96
                        text: C.descriptor(r.modelData.key).name
                        onClicked: {
                            root.studio.uid = r.modelData.id;
                            root.studio.mode = "Inspect";
                        }
                    }
                    Repeater {
                        model: [-1, 1]
                        delegate: Chip {
                            required property int modelData
                            width: 40
                            text: modelData === 1 ? "↓" : "↑"
                            enabled: r.index + modelData >= 0 && r.index + modelData < root.space.items.length
                            onClicked: root.studio.save(Object.assign({}, root.space, {
                                items: L.move(root.space.items, r.index, r.index + modelData)
                            }))
                        }
                    }
                }
            }
            Chip {
                text: "Add widget"
                onClicked: {
                    root.studio.category = root.section === "Dock Items" ? "All" : root.section;
                    root.studio.mode = "Gallery";
                }
            }
        }
        LabelText {
            text: ({
                    "Shortcuts": "Right-click a widget to edit it. Drag the handle above a widget to move it. Middle-click an app for a new instance.",
                    "Permissions": "Weather, calendar and media use the existing Ryoku services. Business accounts are disconnected. No window capture or account tokens are used.",
                    "Help": "Presets create a new Dock space on this display. Use Dock Spaces to return to the previous one. Widgets have their own sizes and backgrounds."
                })[root.section] || ""
            visible: !!text
            width: parent.width
            wrapMode: Text.Wrap
        }
    }
}
