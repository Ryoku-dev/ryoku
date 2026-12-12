pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import "Layouts.js" as L

Rectangle {
    id: root
    required property var desk
    signal close
    property int tab: 0
    property string token: desk.widgetToken || ""
    readonly property string kind: L.baseKind(token)
    readonly property bool gallery: desk.page === "Widgets"
    readonly property var card: L.cardLayout(desk.layout, token)
    readonly property var items: [["Music", "Control the active player and show album art."], ["Weather", "Current conditions from Ryoku."], ["Time", "Clock", "Local time and date."], ["Calendar", "This month at a glance."], ["Photo", "Image", "Display a local photograph."], ["Photo Shape", "Frame a photograph in a circle."], ["GIF", "Play an animated image."], ["Pixel Cat", "Animations", "A pixel companion."], ["Affirmation", "Write a reminder to yourself."]]
    readonly property var sliders: [["columns", "Columns"], ["rows", "Rows"], ["size", "Icon size"], ["gap", "Spacing"], ["wallpaperBlur", "Wallpaper blur"], ["type", "Label size"]]
    color: "#f51c1c1f"
    radius: 22
    clip: true
    property bool entered: false
    Component.onCompleted: entered = true
    transform: Translate {
        x: root.entered ? 0 : root.width
        Behavior on x {
            NumberAnimation {
                duration: Preferences.ms(270)
                easing.type: Easing.OutCubic
            }
        }
    }
    MouseArea {
        anchors.fill: parent
    }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    Chip {
        x: 14
        y: 12
        width: 30
        height: 30
        text: root.token ? "‹" : "×"
        onClicked: {
            if (root.token)
                root.token = "";
            else
                root.close();
        }
    }
    LabelText {
        x: 55
        y: 12
        height: 30
        text: root.gallery ? (root.kind || "Add widget") : "Settings"
        font.bold: true
        font.pixelSize: 16
    }
    ListView {
        id: gallery
        visible: root.gallery && !root.token
        anchors.fill: parent
        anchors.margins: 17
        anchors.topMargin: 54
        model: visible ? root.items : []
        spacing: 22
        clip: true
        cacheBuffer: 60
        ScrollBar.vertical: ScrollBar {}
        delegate: Column {
            id: option
            required property var modelData
            readonly property string kind: modelData[0]
            property int shape: ["Music", "Weather"].includes(kind) ? 1 : 0
            width: gallery.width - 8
            spacing: 10
            LabelText {
                text: option.modelData.length === 3 ? option.modelData[1] : option.kind
                font.bold: true
                font.pixelSize: 16
            }
            LabelText {
                width: parent.width
                text: option.modelData[option.modelData.length - 1]
                color: "#bbbbbf"
                font.pixelSize: 12
                wrapMode: Text.Wrap
            }
            Row {
                spacing: 8
                anchors.horizontalCenter: parent.horizontalCenter
                Repeater {
                    model: ["□", "▭", "▯", "▣"]
                    delegate: Chip {
                        required property int index
                        required property string modelData
                        text: modelData
                        width: 43
                        selected: index === option.shape
                        onClicked: option.shape = index
                    }
                }
            }
            Item {
                anchors.horizontalCenter: parent.horizontalCenter
                width: [1, 3].includes(option.shape) ? parent.width : parent.width * .65
                height: option.shape === 2 ? width * 1.35 : option.shape === 1 ? width * .53 : width
                WidgetCard {
                    anchors.fill: parent
                    enabled: false
                    kind: option.kind
                    layout: root.desk.layout
                    clock: tick
                    owner: "launch-preview-" + option.kind
                    presentation: kind === "Music" && option.shape === 2 ? "vinyl" : "cover"
                }
                TapHandler {
                    onTapped: {
                        const changes = L.addWidget(root.desk.layout, option.kind, option.shape);
                        root.desk.update(changes);
                        root.token = changes.widgets[changes.widgets.length - 1];
                    }
                }
            }
        }
    }
    Flickable {
        visible: !gallery.visible
        anchors.fill: parent
        anchors.margins: 16
        anchors.topMargin: 55
        contentHeight: body.height
        clip: true
        ScrollBar.vertical: ScrollBar {}
        Column {
            id: body
            width: parent.width - 6
            spacing: 12
            Column {
                visible: root.gallery
                spacing: 10
                width: parent.width
                Loader {
                    width: parent.width
                    height: 180
                    active: !!root.token
                    sourceComponent: WidgetCard {
                        enabled: false
                        kind: root.kind
                        layout: root.card
                        clock: tick
                        owner: "inspector-" + root.token
                    }
                }
                Row {
                    spacing: 6
                    Repeater {
                        model: ["□", "▭", "▯", "▣"]
                        delegate: Chip {
                            required property int index
                            required property string modelData
                            width: 50
                            text: modelData
                            selected: root.card.shape === index
                            onClicked: root.desk.patchCard(root.token, {
                                shape: index
                            })
                        }
                    }
                }
                Field {
                    visible: ["Photo", "Photo Shape", "GIF", "Notes", "Affirmation"].includes(root.kind)
                    width: parent.width
                    property string key: root.kind === "GIF" ? "decorativeGif" : ["Notes", "Affirmation"].includes(root.kind) ? "notes" : "photo"
                    placeholderText: key === "notes" ? "Your text" : "Absolute file path"
                    text: root.card[key] || ""
                    onEditingFinished: if (root.token)
                        root.desk.patchCard(root.token, {
                            [key]: text
                        })
                }
                Chip {
                    text: "Pin to desktop"
                    selected: !!root.desk.layout.pins?.[root.token]
                    onClicked: root.desk.update({
                        pins: L.togglePin(root.desk.layout, root.token)
                    })
                }
                Chip {
                    text: "Remove"
                    onClicked: {
                        const l = root.desk.layout, cards = Object.assign({}, l.cards), pins = Object.assign({}, l.pins);
                        delete cards[root.token];
                        delete pins[root.token];
                        root.desk.update({
                            widgets: l.widgets.filter(t => t !== root.token),
                            cards,
                            pins
                        });
                        root.token = "";
                    }
                }
            }
            Column {
                visible: !root.gallery
                spacing: 12
                width: parent.width
                Row {
                    spacing: 4
                    Repeater {
                        model: [["⚙", "General"], ["◒", "Appearance"], ["⊞", "Apps"], ["?", "Help"]]
                        delegate: Button {
                            id: tabButton
                            required property int index
                            required property var modelData
                            readonly property bool selected: root.tab === index
                            text: modelData[1]
                            width: (body.width - 12) / 4
                            height: 48
                            padding: 0
                            contentItem: Column {
                                LabelText {
                                    width: parent.width
                                    height: 27
                                    horizontalAlignment: Text.AlignHCenter
                                    font.pixelSize: 18
                                    color: tabButton.selected ? "#45a5ff" : "#d1d1d6"
                                    text: tabButton.modelData[0]
                                }
                                LabelText {
                                    width: parent.width
                                    horizontalAlignment: Text.AlignHCenter
                                    font.pixelSize: 10
                                    text: tabButton.text
                                }
                            }
                            background: Rectangle {
                                color: tabButton.selected || tabButton.hovered ? "#38383c" : "#29292d"
                                radius: 8
                                border.color: tabButton.visualFocus ? "#459fff" : "transparent"
                            }
                            onClicked: root.tab = index
                        }
                    }
                }
                Column {
                    visible: root.tab === 0
                    spacing: 8
                    width: parent.width
                    Chip {
                        text: "Dock settings"
                        width: parent.width
                        onClicked: root.desk.page = "Dock settings"
                    }
                    Chip {
                        text: "Add widget"
                        width: parent.width
                        onClicked: {
                            root.desk.widgetToken = "";
                            root.desk.page = "Widgets";
                        }
                    }
                    Chip {
                        text: "Motion and materials"
                        width: parent.width
                        onClicked: root.desk.page = "Advanced"
                    }
                    Chip {
                        text: "Reduce motion"
                        width: parent.width
                        selected: !!Preferences.get("reduce")
                        onClicked: Preferences.style("reduce", selected ? 0 : 1)
                    }
                    LabelText {
                        text: "Your widgets"
                        font.bold: true
                    }
                    Repeater {
                        model: root.desk.layout.widgets
                        delegate: Chip {
                            required property string modelData
                            text: L.baseKind(modelData)
                            width: body.width
                            onClicked: {
                                root.desk.widgetToken = modelData;
                                root.desk.page = "Widgets";
                            }
                        }
                    }
                }
                Column {
                    visible: root.tab === 1
                    spacing: 7
                    width: parent.width
                    LabelText {
                        text: root.desk.layout.name
                        width: parent.width
                        font.bold: true
                    }
                    Flow {
                        width: parent.width
                        spacing: 6
                        Chip {
                            text: "Glowing"
                            selected: !!root.desk.appearance("glow")
                            onClicked: Preferences.spaceStyle(root.desk.output, "glow", selected ? 0 : 1)
                        }
                        Chip {
                            text: "Use defaults"
                            enabled: Object.keys(root.desk.layout.appearance || {}).length > 0
                            onClicked: {
                                Preferences.previous = Preferences.data
                                root.desk.update({appearance: {}})
                            }
                        }
                    }
                    Rectangle {
                        width: parent.width
                        height: 88
                        radius: 12
                        color: "#2b2b30"
                        Column {
                            anchors.fill: parent
                            anchors.margins: 6
                            Repeater {
                                model: [["glass", "Liquid Glass"], ["iconPlate", "Icon backgrounds"]]
                                delegate: Switch {
                                    required property var modelData
                                    width: parent.width
                                    height: 38
                                    text: modelData[1]
                                    id: toggle
                                    leftPadding: 8
                                    rightPadding: 54
                                    contentItem: LabelText {
                                        text: toggle.text
                                        font.pixelSize: 13
                                    }
                                    indicator: Rectangle {
                                        width: 39
                                        height: 23
                                        radius: 12
                                        x: toggle.width - width - 7
                                        y: (toggle.height - height) / 2
                                        color: toggle.checked ? "#0a84ff" : "#606064"
                                        border.color: toggle.visualFocus ? "white" : "transparent"
                                        Rectangle {
                                            width: 19
                                            height: 19
                                            y: 2
                                            x: 2 + 16 * toggle.visualPosition
                                            color: "white"
                                            radius: 10
                                            Behavior on x {
                                                NumberAnimation { duration: Preferences.ms(140); easing.type: Easing.OutCubic }
                                            }
                                        }
                                    }
                                    checked: !!root.desk.appearance(modelData[0])
                                    enabled: modelData[0] !== "glass" || Preferences.quality === 2 && GraphicsInfo.api !== GraphicsInfo.Software
                                    onClicked: Preferences.spaceStyle(root.desk.output, modelData[0], checked ? 1 : 0)
                                }
                            }
                        }
                    }
                    LabelText {
                        visible: Preferences.quality !== 2 || GraphicsInfo.api === GraphicsInfo.Software
                        text: "Glass needs Optics and shader support"
                        font.pixelSize: 11
                    }
                    Repeater {
                        model: root.sliders
                        delegate: Rectangle {
                            id: setting
                            required property var modelData
                            readonly property string key: modelData[0]
                            visible: setting.key !== "wallpaperBlur" || !root.desk.appearance("glow")
                            color: "#2b2b30"
                            radius: 10
                            width: body.width
                            height: 65
                            LabelText {
                                x: 12
                                y: 9
                                text: setting.modelData[1] + "   " + root.desk.appearance(setting.key)
                            }
                            RangeControl {
                                x: 9
                                y: 32
                                width: parent.width - 18
                                from: Preferences.limits[setting.key][0]
                                to: Preferences.limits[setting.key][1]
                                value: root.desk.appearance(setting.key)
                                stepSize: 1
                                onMoved: Preferences.spaceStyle(root.desk.output, setting.key, value)
                            }
                        }
                    }
                    Chip {
                        text: "App names"
                        selected: !!root.desk.appearance("labels")
                        onClicked: Preferences.spaceStyle(root.desk.output, "labels", selected ? 0 : 1)
                    }
                }
                Column {
                    visible: root.tab === 2
                    spacing: 8
                    width: parent.width
                    Chip {
                        text: "Spaces and workflows"
                        width: parent.width
                        onClicked: root.desk.page = "Spaces"
                    }
                    Chip {
                        text: "Categories"
                        width: parent.width
                        onClicked: {
                            root.desk.toggleCategories();
                            root.close();
                        }
                    }
                    Chip {
                        text: "Hidden applications"
                        width: parent.width
                        onClicked: {
                            root.desk.categoryMode = false;
                            root.desk.hiddenMode = true;
                            root.close();
                        }
                    }
                    Chip {
                        text: "Sort alphabetically"
                        width: parent.width
                        onClicked: root.desk.update({
                            order: []
                        })
                    }
                }
                LabelText {
                    visible: root.tab === 3
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: "Ctrl-click apps to group, hide or add them to a workflow. Drag an app into a folder or right-click it to change its icon, name or group. Use Page Up and Page Down or scroll to change pages. Right-click widgets to resize them. Type / followed by a filename to search."
                }
            }
        }
    }
}
