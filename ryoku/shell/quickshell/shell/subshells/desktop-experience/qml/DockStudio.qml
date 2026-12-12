pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import "Catalogue.js" as C
import "Layouts.js" as L

Item {
    id: root
    required property var desk
    signal close
    readonly property string output: desk.output
    readonly property var docks: Preferences.docks(output)
    readonly property var space: docks.spaces[docks.index]
    property string uid: desk.selectionId || ""
    readonly property var current: space.items.find(i => i.id === uid) || null
    property string mode: desk.page === "Dock inspector" ? "Inspect" : desk.page === "Dock settings" ? "Settings" : "Gallery"
    property string category: "All"
    property string section: "General"
    property string query: ""
    readonly property bool inspector: mode === "Inspect" && !!current
    readonly property bool settings: mode === "Settings"
    readonly property var pages: ["General", "Dock Items", "Appearance", "Dock Spaces", "Clock", "Music", "Calendar", "Shortcuts", "Permissions", "Help"]
    readonly property var galleryGroups: ["Clock","Music","Weather","Calendar","System","GIF","Animations","Mindfulness","Tool Bar","Wallpaper"]
    readonly property var sections: ["Presets", "All"].concat(galleryGroups, ["Integrations"])
    readonly property int perRow: width < 760 ? 1 : 2
    readonly property var rows: {
        const result = [];
        const needle = query.trim().toLowerCase();
        if (category === "Presets")
            return C.presets.filter(p => p.name.toLowerCase().includes(needle)).map(p => ({
                        preset: p
                    }));
        for (const g of galleryGroups) {
            if (g === "Business" || category === "Integrations") continue;
            if (category !== "All" && g !== category)
                continue;
            const a = C.designs.filter(d => d.enabled && d.group === g && (d.group + " " + d.name).toLowerCase().includes(needle));
            if (a.length && category === "All")
                result.push({
                    heading: g
                });
            for (let i = 0; i < a.length; i += perRow)
                result.push({
                    pair: a.slice(i, i + perRow)
                });
        }
        return result;
    }
    function save(s) {
        Preferences.editDock(output, s);
    }
    function add(key) {
        const next = C.add(space, key);
        if (next === space)
            return;
        const target = next.items.find((it, i) => it !== space.items[i]);
        uid = target?.id || next.items.find(i => i.key === key)?.id || "";
        save(next);
        if (current)
            mode = "Inspect";
    }
    function change(fields) {
        if (current)
            save(C.patch(space, uid, fields));
    }
    function option(k, v) {
        const o = Object.assign({}, current.options);
        if (v === undefined)
            delete o[k];
        else
            o[k] = v;
        change({
            options: o
        });
    }
    function style(k, v) {
        save(Object.assign({}, space, {
            style: Object.assign({}, space.style, {
                [k]: v
            })
        }));
    }
    function openSpace(i) {
        Preferences.setDocks(output, {
            index: i,
            spaces: docks.spaces
        });
    }
    function append(s) {
        if (docks.spaces.length >= 64)
            return;
        Preferences.setDocks(output, {
            index: docks.spaces.length,
            spaces: docks.spaces.concat(s)
        }, true);
        section = "Dock Spaces";
        mode = "Settings";
    }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    GlassPanel {
        id: panel
        sample: root.desk.overlayBackground || root.desk.background || null
        output: root.desk.output
        tint: .48
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.horizontalCenterOffset: root.inspector ? (root.width - width) / 2 - 22 : 0
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.max(18, Math.min(parent.height * .22, (root.space.style.dock ?? Preferences.get("dock")) + (root.space.style.distance ?? 8) + 42))
        width: Math.min(parent.width - 44, root.inspector ? 340 : root.settings ? 800 : 900)
        height: Math.max(120, Math.min(parent.height - anchors.bottomMargin - 18, root.inspector ? 710 : root.settings ? 630 : root.perRow === 1 ? 720 : 440))
        radius: 20
        clip: true
        scale: entered ? 1 : .965
        property bool entered: false
        Component.onCompleted: entered = true
        Behavior on scale {
            NumberAnimation {
                duration: Preferences.ms(230)
                easing.type: Easing.OutCubic
            }
        }
        MouseArea {
            anchors.fill: parent
        }
        Rectangle {
            id: side
            visible: !root.inspector
            width: visible ? Math.min(208, Math.max(176, panel.width * .25)) : 0
            height: parent.height - 2
            x: 1
            y: 1
            radius: 19
            color: "#14ffffff"
            Field {
                id: search
                x: 14
                y: 16
                width: parent.width - 28
                height: 34
                visible: !root.settings
                placeholderText: "Search widgets"
                onTextChanged: root.query = text
            }
            LabelText {
                x: 22
                y: 17
                text: "Dock settings"
                font.bold: true
                visible: root.settings
            }
            ListView {
                id: nav
                x: 13
                y: root.settings ? 50 : 62
                width: parent.width - 26
                height: parent.height - y - 46
                clip: true
                spacing: 4
                model: root.settings ? root.pages : root.sections
                ScrollBar.vertical: ScrollBar {}
                delegate: Rectangle {
                    id: entry
                    required property int index
                    required property string modelData
                    width: nav.width
                    height: 39
                    radius: 9
                    color: (root.settings ? root.section : root.category) === modelData ? "#087ff5" : hover.hovered ? "#27272a" : "transparent"
                    HoverHandler {
                        id: hover
                    }
                    LabelText {
                        x: 12
                        height: parent.height
                        width: 24
                        text: root.settings ? ["⚙", "▦", "◐", "▤", "◷", "♫", "▣", "⌘", "◉", "?"][entry.index] : ({"Presets":"▱","All":"⊞","Clock":"◷","Music":"♫","Weather":"☀","Calendar":"▦","System":"◉","GIF":"▷","Animations":"✦","Mindfulness":"≋","Tool Bar":"⌃","Wallpaper":"▧","Integrations":"↗"})[entry.modelData]
                        font.pixelSize: 16
                    }
                    LabelText {
                        x: 40
                        height: parent.height
                        width: parent.width - 44
                        text: entry.modelData
                        font.pixelSize: 13
                        font.weight: Font.DemiBold
                    }
                    TapHandler {
                        onTapped: {
                            if (root.settings)
                                root.section = entry.modelData;
                            else
                                root.category = entry.modelData;
                            search.clear();
                            list.positionViewAtBeginning();
                        }
                    }
                }
            }
            Chip {
                x: 13
                y: parent.height - 42
                width: parent.width - 26
                height: 32
                text: root.settings ? "Widgets" : "Dock settings"
                onClicked: root.mode = root.settings ? "Gallery" : "Settings"
            }
        }
        LabelText {
            x: side.width + 20
            y: 15
            height: 34
            width: parent.width - x - 55
            text: root.inspector ? "Edit widget" : root.settings ? root.section : root.category === "Integrations" ? "Integrations" : root.category + "   " + (root.category === "Presets" ? root.rows.length : root.rows.reduce((a, r) => a + (r.pair?.length || 0), 0))
            font.pixelSize: root.inspector ? 16 : 20
            font.bold: true
        }
        Chip {
            anchors.right: parent.right
            anchors.rightMargin: 16
            y: 16
            width: 30
            height: 30
            text: "×"
            onClicked: root.close()
        }
        LabelText {
            x: side.width + 22
            y: 49
            visible: !root.inspector && !root.settings && root.category !== "Integrations" && root.category !== "Presets"
            width: parent.width - x - 28
            text: "Widget previews · Example data where appropriate"
            font.pixelSize: 11
            color: "#b5b7c0"
        }
        Column {
            visible: !root.inspector && !root.settings && root.category === "Integrations"
            x: side.width + 28
            y: 76
            width: parent.width - x - 24
            spacing: 14
            LabelText {
                width: parent.width
                text: "Business integrations are not available in this build."
                wrapMode: Text.WordWrap
                font.pixelSize: 16
                font.weight: Font.DemiBold
            }
            LabelText {
                width: parent.width
                text: "Paddle, Polar, Stripe, Dodo Payments and RevenueCat require separate account connections. No accounts have been connected and no payment data is collected."
                wrapMode: Text.WordWrap
                color: "#b9bbc4"
                font.pixelSize: 13
            }
        }
        ListView {
            id: list
            visible: !root.inspector && !root.settings && root.category !== "Integrations"
            x: side.width + 18
            y: 78
            width: parent.width - x - 12
            height: parent.height - y - 12
            model: visible ? root.rows : []
            clip: true
            cacheBuffer: 80
            spacing: 6
            ScrollBar.vertical: ScrollBar {}
            delegate: Item {
                id: row
                required property var modelData
                width: list.width - 12
                height: modelData.heading ? 32 : 128
                LabelText {
                    height: 32
                    width: parent.width
                    text: row.modelData.heading || ""
                    font.bold: true
                    font.pixelSize: 16
                }
                Row {
                    anchors.fill: parent
                    Repeater {
                        model: row.modelData.pair || []
                        delegate: Rectangle {
                            id: cell
                            required property var modelData
                            width: row.width / root.perRow
                            height: 122
                            radius: 13
                            color: over.hovered ? "#12ffffff" : "transparent"
                            HoverHandler {
                                id: over
                                cursorShape: cell.modelData.enabled ? Qt.PointingHandCursor : Qt.ForbiddenCursor
                            }
                            DockTile {
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: 10
                                width: Math.min(parent.width - 24, cell.modelData.span * 76)
                                height: 72
                                instance: ({
                                        key: cell.modelData.key,
                                        options: {},
                                        id: "demo"
                                    })
                                clock: tick
                                preview: true
                                sampleData: true
                                enabled: false
                            }
                            LabelText {
                                width: parent.width - 10
                                x: 5
                                y: 91
                                horizontalAlignment: Text.AlignHCenter
                                text: cell.modelData.name
                                font.pixelSize: 13
                                font.weight: Font.DemiBold
                            }
                            Rectangle {
                                anchors.right: parent.right
                                anchors.top: parent.top
                                anchors.margins: 7
                                visible: over.hovered && cell.modelData.enabled
                                width: 24
                                height: 24
                                radius: 12
                                color: "#1c924d"
                                LabelText {
                                    anchors.centerIn: parent
                                    text: "+"
                                    font.bold: true
                                }
                            }
                            TapHandler {
                                enabled: cell.modelData.enabled
                                onTapped: root.add(cell.modelData.key)
                            }
                        }
                    }
                }
                Loader {
                    anchors.fill: parent
                    active: !!row.modelData.preset
                    sourceComponent: Rectangle {
                        id: sample
                        property var preset: row.modelData.preset
                        color: "#151518"
                        radius: 14
                        LabelText {
                            x: 14
                            y: 10
                            font.bold: true
                            text: sample.preset.name
                        }
                        Chip {
                            anchors.right: parent.right
                            anchors.rightMargin: 10
                            y: 5
                            height: 28
                            text: "Apply"
                            enabled: root.docks.spaces.length < 64
                            onClicked: root.append(C.fromPreset(sample.preset))
                        }
                        Rectangle {
                            x: 10
                            y: 40
                            width: parent.width - 20
                            height: 82
                            radius: 17
                            color: sample.preset.fill
                            Row {
                                anchors.centerIn: parent
                                spacing: 5
                                readonly property real unit: Math.min(64, (parent.width - 12 - sample.preset.keys.length * 5) / sample.preset.keys.reduce((n, k) => n + C.descriptor(k).span, 0))
                                Repeater {
                                    model: sample.preset.keys
                                    delegate: DockTile {
                                        required property string modelData
                                        instance: ({
                                                key: modelData,
                                                options: {},
                                                id: "sample"
                                            })
                                        style: ({
                                                tile: sample.preset.tile
                                            })
                                        width: parent.unit * design.span
                                        height: parent.unit
                                        clock: tick
                                        preview: true
                                        enabled: false
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        Loader {
            x: side.width + 16
            y: 56
            width: parent.width - x - 16
            height: parent.height - y - 16
            active: root.inspector || root.settings
            sourceComponent: root.inspector ? inspect : settingsPage
            Component {
                id: inspect
                DockInspector {
                    studio: root
                    clock: tick
                }
            }
            Component {
                id: settingsPage
                DockSettings {
                    studio: root
                }
            }
        }
    }
}
