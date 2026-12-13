pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import "Catalogue.js" as C

Flickable {
    id: root
    required property var studio
    required property var clock
    readonly property var item: studio.current || {
        key: "Separator",
        options: {},
        size: 1
    }
    readonly property var d: C.descriptor(item.key)
    readonly property var o: item.options
    clip: true
    contentHeight: body.height
    ScrollBar.vertical: ScrollBar {}
    Column {
        id: body
        width: parent.width - 4
        spacing: 12
        Rectangle {
            width: parent.width
            height: designs.height + 120
            color: "#13ffffff"
            radius: 15
            DockTile {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 18
                instance: root.item
                clock: root.clock
                preview: true
                enabled: false
                style: root.studio.space.style
                width: Math.min(parent.width - 24, design.span * 62)
                height: 62
            }
            Grid {
                id: designs
                columns: 2
                spacing: 6
                x: 10
                y: 100
                Repeater {
                    model: root.d.group === "Items" ? [] : C.designs.filter(d => d.group === root.d.group && (d.key === "Clock:0") === (root.item.key === "Clock:0"))
                    delegate: Rectangle {
                        id: choice
                        required property var modelData
                        width: (body.width - 26) / 2
                        height: 33
                        radius: 8
                        color: "transparent"
                        GlassPanel {
                            anchors.fill: parent
                            radius: 8
                            Rectangle {
                                anchors.fill: parent
                                radius: 8
                                color: choice.chosen ? "#601381ff" : over.hovered ? "#26ffffff" : "transparent"
                            }
                        }
                        readonly property bool chosen: root.item.key === modelData.key
                        border.color: chosen ? "#1388ff" : "transparent"
                        LabelText {
                            x: 9
                            width: parent.width - 13
                            height: parent.height
                            text: choice.modelData.name + (["Vinyl Adaptive", "Vinyl", "Horizon"].includes(choice.modelData.name) ? " " + choice.modelData.span + "×" : "")
                            font.pixelSize: 12
                        }
                        HoverHandler {
                            id: over
                        }
                        TapHandler {
                            onTapped: root.studio.change({
                                key: choice.modelData.key
                            })
                        }
                    }
                }
            }
        }
        Row {
            spacing: 5
            Repeater {
                model: ["Small", "Medium", "Large"]
                delegate: Chip {
                    required property string modelData
                    required property int index
                    text: modelData
                    width: (body.width - 10) / 3
                    selected: root.item.size === index + 1
                    onClicked: root.studio.change({
                        size: index + 1
                    })
                }
            }
        }
        Column {
            visible: root.d.group === "Clock" && root.d.style !== 0
            width: parent.width
            spacing: 6
            LabelText {
                text: "Time zone"
            }
            GlassComboBox {
                width: parent.width
                model: ["System time zone"].concat(Array.from({
                    length: 105
                }, (_, i) => "UTC " + ((i - 48) / 4 >= 0 ? "+" : "") + (i - 48) / 4))
                currentIndex: root.o.zone === undefined ? 0 : root.o.zone / 15 + 49
                onActivated: i => root.studio.option("zone", i === 0 ? undefined : (i - 49) * 15)
            }
            Row {
                spacing: 8
                Chip {
                    text: "24-hour time"
                    selected: !root.o.hour12
                    onClicked: root.studio.option("hour12", root.o.hour12 ? 0 : 1)
                }
                Chip {
                    text: "Show date"
                    visible: [1, 2].includes(root.d.style)
                    selected: !root.o.noDate
                    onClicked: root.studio.option("noDate", root.o.noDate ? 0 : 1)
                }
            }
        }
        Field {
            visible: root.d.group === "Weather"
            width: parent.width
            maximumLength: 80
            text: root.o.city || ""
            placeholderText: "City (blank follows Ryoku)"
            onEditingFinished: if (root.d.group === "Weather" && text.trim() !== (root.o.city || ""))
                root.studio.option("city", text.trim())
        }
        LabelText {
            visible: root.d.group === "Weather"
            text: "Custom cities are sent to Open-Meteo for forecasts."
            font.pixelSize: 12
            wrapMode: Text.Wrap
            width: parent.width
        }
        Chip {
            visible: root.d.group === "Weather"
            text: root.o.fahrenheit ? "Fahrenheit" : "Celsius"
            onClicked: root.studio.option("fahrenheit", root.o.fahrenheit ? 0 : 1)
        }
        Field {
            visible: root.d.group === "GIF" || root.item.key === "Folder" || root.d.group === "Music" && root.d.style >= 10
            width: parent.width
            placeholderText: "Absolute path"
            text: root.o.path || ""
            onEditingFinished: root.studio.option("path", text.trim())
        }
        Field {
            visible: root.item.key === "App Folder"
            width: parent.width
            placeholderText: "Launchpad folder name"
            text: root.o.folder || ""
            onEditingFinished: root.studio.option("folder", text.trim())
        }
        Row {
            spacing: 8
            visible: root.d.group === "GIF"
            Chip {
                text: ["Crop", "Fit", "Zoom"][root.o.fit || 0]
                onClicked: root.studio.option("fit", ((root.o.fit || 0) + 1) % 3)
            }
            RangeControl {
                width: 122
                from: 0
                to: 100
                enabled: root.o.fit === 2
                value: root.o.pan ?? 50
                onMoved: root.studio.option("pan", Math.round(value))
            }
            Chip {
                text: "Clear"
                onClicked: root.studio.option("path", "")
            }
        }
        Row {
            visible: root.d.group === "Mindfulness"
            spacing: 10
            Chip {
                text: root.o.sound ? "Wind" : "Rain"
                onClicked: root.studio.option("sound", root.o.sound ? 0 : 1)
            }
            RangeControl {
                width: 165
                from: 0
                to: 100
                value: root.o.volume ?? 35
                onMoved: root.studio.option("volume", Math.round(value))
            }
        }
        Row {
            spacing: 8
            Chip {
                text: "Background"
                selected: !root.o.background
                onClicked: root.studio.option("background", root.o.background ? 0 : 1)
            }
            Repeater {
                model: ["#080809", "#eee7dd", "#184551", "#782d54", "#504280"]
                delegate: Rectangle {
                    required property string modelData
                    width: 25
                    height: 25
                    radius: 13
                    y: 5
                    color: modelData
                    border.color: root.o.tint === modelData ? "white" : "#606060"
                    TapHandler {
                        onTapped: root.studio.option("tint", root.o.tint === parent.modelData ? undefined : parent.modelData)
                    }
                }
            }
        }
        LabelText {
            visible: root.d.group === "Wallpaper"
            width: parent.width
            text: "Decorative animated tile. Launchpad always follows the current wallpaper."
            wrapMode: Text.Wrap
        }
        Flow {
            width: parent.width
            spacing: 6
            Chip {
                text: "Widgets"
                onClicked: root.studio.mode = "Gallery"
            }
            Chip {
                text: "Dock settings"
                onClicked: root.studio.mode = "Settings"
            }
            Chip {
                text: "Duplicate"
                visible: !!root.d.many
                enabled: root.studio.space.items.length < 96
                onClicked: {
                    const space = root.studio.space
                    root.studio.save(C.duplicate(space, root.item.id))
                    root.studio.uid = "w" + space.next
                }
            }
            Chip {
                text: "Remove"
                onClicked: {
                    const s = root.studio.space;
                    root.studio.mode = "Gallery";
                    root.studio.save(Object.assign({}, s, {
                        items: s.items.filter(i => i.id !== root.studio.uid)
                    }));
                }
            }
        }
    }
}
