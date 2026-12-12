pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Ryoku.Ui.Singletons
import shell.services
import "Layouts.js" as L

Item {
    id: root
    required property var desk
    signal close
    readonly property var app: desk.editing
    readonly property var current: desk.layout
    readonly property string page: desk.page
    readonly property var options: L.widgetNames
    function patch(field, value) {
        const map = Object.assign({}, current[field]);
        if (value)
            map[app.id] = value;
        else
            delete map[app.id];
        desk.update({
            [field]: map
        });
    }
    MouseArea {
        anchors.fill: parent
        onClicked: root.close()
    }
    Plate {
        id: panel
        width: Math.min(544, parent.width - 24)
        height: Math.min(parent.height - 40, content.implicitHeight + 102)
        anchors.centerIn: parent
        color: Qt.alpha(Theme.surface, 0.97)
        MouseArea {
            anchors.fill: parent
        }
        Row {
            anchors {
                left: parent.left
                right: parent.right
                top: parent.top
                margins: 20
            }
            LabelText {
                width: parent.width - 50
                height: 36
                font.pixelSize: Theme.fontXl
                text: root.page === "App" ? root.app.name : root.page
            }
            Chip {
                text: "×"
                onClicked: root.close()
            }
        }
        Flickable {
            id: scroll
            anchors {
                fill: parent
                margins: 20
                topMargin: 72
            }
            clip: true
            contentHeight: content.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            ScrollBar.vertical: ScrollBar {}
            Column {
                id: content
                width: scroll.width - 10
                spacing: 12
                Loader {
                    width: parent.width
                    sourceComponent: root.page === "App" ? appForm : root.page === "Spaces" ? spaces : root.page === "Widgets" ? widgets : settings
                }
                LabelText {
                    width: parent.width
                    text: Preferences.message
                    visible: !!text
                    wrapMode: Text.Wrap
                }
            }
        }
    }
    Component {
        id: appForm
        Column {
            spacing: 10
            Field {
                width: parent.width
                placeholderText: "Display name"
                text: root.current.labels[root.app.id] || ""
                onEditingFinished: root.patch("labels", text.trim())
            }
            Field {
                width: parent.width
                placeholderText: "Folder name or leave empty"
                text: root.current.group[root.app.id] || ""
                onEditingFinished: root.patch("group", text.trim())
            }
            Field {
                width: parent.width
                placeholderText: "Theme icon or absolute image path"
                text: root.current.icons[root.app.id] || ""
                onEditingFinished: root.patch("icons", text.trim())
            }
            Flow {
                width: parent.width
                spacing: 8
                Chip {
                    text: root.desk.hiddenMode ? "Unhide" : "Hide"
                    onClicked: {
                        root.desk.update({
                            hidden: L.toggle(root.current.hidden, root.app.id)
                        });
                        root.close();
                    }
                }
                Chip {
                    text: "Toggle pin"
                    onClicked: Dock.togglePin(root.app.id)
                }
                Chip {
                    text: selected ? "Remove from group" : "Add to launch group"
                    selected: root.current.workflow.includes(root.app.id)
                    onClicked: root.desk.update({
                        workflow: L.toggle(root.current.workflow, root.app.id)
                    })
                }
                Chip {
                    text: "Done"
                    onClicked: root.close()
                }
            }
        }
    }
    Component {
        id: spaces
        Column {
            spacing: 12
            Flow {
                width: parent.width
                spacing: 6
                Repeater {
                    model: root.desk.profile.layouts
                    delegate: Chip {
                        required property int index
                        required property var modelData
                        text: modelData.name
                        width: Math.min(160, implicitWidth)
                        selected: root.desk.profile.index === index
                        onClicked: root.desk.switchTo(index)
                    }
                }
            }
            Field {
                width: parent.width
                text: root.current.name
                onEditingFinished: if (text.trim())
                    root.desk.update({
                        name: text.trim()
                    })
            }
            Field {
                width: parent.width
                text: root.current.wallpaper
                placeholderText: "Wallpaper path or use Ryogami"
                onEditingFinished: root.desk.update({
                    wallpaper: text.trim()
                })
            }
            Flow {
                width: parent.width
                spacing: 8
                Chip {
                    text: "New"
                    enabled: root.desk.profile.layouts.length < 32
                    onClicked: {
                        const a = root.desk.profile.layouts;
                        Preferences.setScreen(root.desk.output, {
                            index: a.length,
                            layouts: a.concat(L.layout("Space " + (a.length + 1)))
                        });
                    }
                }
                Chip {
                    text: "Duplicate"
                    enabled: root.desk.profile.layouts.length < 32
                    onClicked: {
                        const a = root.desk.profile.layouts;
                        Preferences.setScreen(root.desk.output, {
                            index: a.length,
                            layouts: a.concat(Object.assign({}, root.current, {
                                name: root.current.name + " copy"
                            }))
                        });
                    }
                }
                Chip {
                    text: "Hidden apps"
                    onClicked: {
                        root.desk.hiddenMode = true;
                        root.desk.folder = "";
                        root.close();
                    }
                }
                Chip {
                    text: "Remove space"
                    enabled: root.desk.profile.layouts.length > 1
                    onClicked: {
                        Preferences.previous = Preferences.data;
                        Preferences.setScreen(root.desk.output, {
                            index: 0,
                            layouts: root.desk.profile.layouts.filter((l, i) => i !== root.desk.profile.index)
                        });
                    }
                }
            }
            LabelText {
                text: "Workspace on switch"
                visible: Wm.caps.workspaces
            }
            Flow {
                width: parent.width
                visible: Wm.caps.workspaces
                spacing: 6
                Chip {
                    text: "Stay"
                    selected: !root.current.workspace
                    onClicked: root.desk.update({
                        workspace: ""
                    })
                }
                Repeater {
                    model: Wm.workspaces.filter(w => w.canActivate && (!w.output || w.output === root.desk.output))
                    delegate: Chip {
                        required property var modelData
                        text: String(modelData.name || modelData.index)
                        selected: root.current.workspace === modelData.id
                        onClicked: root.desk.update({
                            workspace: modelData.id
                        })
                    }
                }
            }
            Chip {
                visible: root.current.workflow.length && Wm.workspaces.some(w => w.id === root.current.workspace && w.canActivate)
                text: "Move open group windows here"
                onClicked: root.desk.gather()
            }
            LabelText {
                text: "Launch group"
                visible: root.current.workflow.length
            }
            Repeater {
                model: root.current.workflow
                delegate: Chip {
                    required property string modelData
                    text: "×   " + (DesktopEntries.byId(modelData)?.name || modelData)
                    width: parent.width
                    onClicked: root.desk.update({
                        workflow: L.toggle(root.current.workflow, modelData)
                    })
                }
            }
        }
    }
    Component {
        id: widgets
        Column {
            spacing: 10
            Flow {
                width: parent.width
                spacing: 6
                Repeater {
                    model: root.options
                    delegate: Chip {
                        required property string modelData
                        text: modelData
                        selected: root.current.widgets.includes(modelData)
                        onClicked: root.desk.update({
                            widgets: L.toggle(root.current.widgets, modelData)
                        })
                    }
                }
            }
            Field {
                visible: root.current.widgets.includes("Notes")
                width: parent.width
                text: root.current.notes
                placeholderText: "Note"
                onEditingFinished: root.desk.update({
                    notes: text
                })
            }
            Field {
                visible: root.current.widgets.includes("Photo")
                width: parent.width
                text: root.current.photo
                placeholderText: "Absolute photo path"
                onEditingFinished: root.desk.update({
                    photo: text.trim()
                })
            }
            Repeater {
                model: root.current.widgets
                delegate: Row {
                    required property int index
                    required property string modelData
                    LabelText {
                        text: parent.modelData
                        width: Math.max(50, content.width - 196)
                        height: 36
                    }
                    Chip {
                        text: "Desktop"
                        selected: !!root.current.pins?.[parent.modelData]
                        onClicked: root.desk.update({
                            pins: L.togglePin(root.current, parent.modelData)
                        })
                    }
                    Chip {
                        text: "↑"
                        enabled: parent.index > 0
                        onClicked: root.desk.update({
                            widgets: L.move(root.current.widgets, parent.index, parent.index - 1)
                        })
                    }
                    Chip {
                        text: "↓"
                        enabled: parent.index < root.current.widgets.length - 1
                        onClicked: root.desk.update({
                            widgets: L.move(root.current.widgets, parent.index, parent.index + 1)
                        })
                    }
                }
            }
        }
    }
    Component {
        id: settings
        SettingsBody {}
    }
}
