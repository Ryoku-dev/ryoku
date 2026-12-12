pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import stage as Stage
import shell.services

Item {
    id: root
    required property var screen
    property var layout: Preferences.screen(output).layouts[Preferences.screen(output).index]
    signal openMusic
    property bool surfaceVisible: true
    property bool stageEditing: false
    property alias surface: win
    readonly property string output: screen?.name || ""
    readonly property var workspace: Wm.workspaces.find(w => w.output === output && w.active)
    readonly property var pins: {
        void DesktopEntries.applications.values;
        return Dock.pinnedOrStarter();
    }
    readonly property var apps: Dock.resolve(pins, Dock.clients)
    readonly property string edge: ["bottom", "left", "right", "top"][Preferences.get("edge")]
    readonly property bool horizontal: edge === "bottom" || edge === "top"
    readonly property bool far: edge === "bottom" || edge === "right"
    readonly property int mode: Preferences.get("hide")
    readonly property bool shown: stageEditing || hover.hovered || railHover.hovered || Dock.menuScreen === output && Dock.menuOpen || mode === 0 || mode === 1 && (workspace ? !workspace.occupied : !Dock.anyFocused)
    readonly property bool weatherWidget: horizontal && Preferences.get("shelfWeather") && (screen?.width || 0) > 900 && apps.length < Math.floor((screen?.width || 0) / 48) - 8
    readonly property bool musicWidget: horizontal && Preferences.get("shelfMusic") && (screen?.width || 0) > 900 && apps.length < Math.floor((screen?.width || 0) / 48) - 8
    readonly property int widgetUnits: (weatherWidget ? 2 : 0) + (musicWidget ? 4 : 0)
    readonly property int slots: apps.length + 1 + (Media.present && !musicWidget ? 1 : 0)
    readonly property int widgetSpan: widgetUnits * unit
    SystemClock { id: dockClock; precision: SystemClock.Minutes }
    readonly property int unit: Math.max(16, Math.min(Preferences.get("dock") + 14, Math.floor(((horizontal ? win.width : win.height) - 36) / (slots + widgetUnits))))
    readonly property int depth: unit + 10
    readonly property int span: Math.min(unit * slots + widgetSpan + 16, (horizontal ? win.width : win.height) - 12)
    readonly property int thickness: depth + Math.ceil(unit * 0.64) + 12
    readonly property real along: 6 + ((horizontal ? win.width : win.height) - span - 12) * Preferences.get("align") / 2
    property real across: shown ? far ? thickness - depth - 8 : 8 : far ? thickness - 3 : 3 - depth
    Behavior on across {
        NumberAnimation {
            duration: Preferences.ms(260)
            easing.type: Easing.OutCubic
        }
    }
    PanelWindow {
        id: win
        screen: root.screen
        visible: root.surfaceVisible
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Top
        WlrLayershell.namespace: "ryoku-dock"
        anchors {
            left: root.horizontal || root.edge === "left"
            right: root.horizontal || root.edge === "right"
            top: !root.horizontal || root.edge === "top"
            bottom: !root.horizontal || root.edge === "bottom"
        }
        implicitWidth: root.horizontal ? 1 : root.thickness
        implicitHeight: root.horizontal ? root.thickness : 1
        exclusionMode: ExclusionMode.Normal
        exclusiveZone: root.mode === 0 ? root.depth + 12 : 0
        function publish() {
            if (root.output)
                Stage.GlobalStates.setDockInset(root.output, exclusiveZone > 0 ? root.edge : "", exclusiveZone);
        }
        onExclusiveZoneChanged: publish()
        Component.onCompleted: publish()
        Component.onDestruction: Stage.GlobalStates.setDockInset(root.output, "", 0)
        Connections {
            target: root
            function onEdgeChanged() {
                win.publish();
            }
        }
        mask: Region {
            item: rail
        }
        Item {
            id: rail
            readonly property real reach: root.far ? root.thickness - root.across : root.across + root.depth
            x: root.horizontal ? root.along : root.far ? root.across : 0
            y: root.horizontal ? root.far ? root.across : 0 : root.along
            width: root.horizontal ? root.span : reach
            height: root.horizontal ? reach : root.span
            HoverHandler {
                id: railHover
            }
        }
        Plate {
            id: band
            x: root.horizontal ? root.along : root.across
            y: root.horizontal ? root.across : root.along
            width: root.horizontal ? root.span : root.depth
            height: root.horizontal ? root.depth : root.span
            color: "#dd10151b"
            cut: 22
            HoverHandler {
                id: hover
            }
            Row {
                x: 6
                y: 5
                spacing: 5
                Loader {
                    active: root.weatherWidget && root.shown
                    width: root.weatherWidget ? root.unit * 2 - 5 : 0
                    height: root.unit
                    visible: root.weatherWidget
                    sourceComponent: WidgetCard {
                        kind: "Weather"
                        presentation: "dock"
                        owner: "dock-weather-" + root.output
                        layout: root.layout
                        clock: dockClock
                        cut: 14
                    }
                }
                Loader {
                    active: root.musicWidget && root.shown
                    width: root.musicWidget ? root.unit * 4 - 5 : 0
                    height: root.unit
                    visible: root.musicWidget
                    sourceComponent: WidgetCard {
                        kind: "Music"
                        presentation: "dock"
                        owner: "dock-music-" + root.output
                        layout: root.layout
                        clock: dockClock
                        cut: 14
                        onOpenPage: name => root.openMusic()
                    }
                }
            }
            Repeater {
                model: root.slots
                delegate: Item {
                    id: slot
                    required property int index
                    readonly property bool launcher: index === 0
                    readonly property bool music: index > root.apps.length
                    readonly property string app: root.apps[index - 1] || ""
                    readonly property bool pinned: root.pins.includes(app)
                    readonly property int count: app ? Dock.countFor(app) : 0
                    readonly property real dist: Math.abs((root.horizontal ? hover.point.position.x - root.widgetSpan : hover.point.position.y) - 8 - (index + 0.5) * root.unit) / root.unit
                    readonly property real lift: hover.hovered && !drag.active ? Math.max(0, 1 - dist / 1.7) * Preferences.get("zoom") / 100 : 0
                    width: root.unit
                    height: root.unit
                    x: root.horizontal ? 8 + root.widgetSpan + index * root.unit : 5
                    y: root.horizontal ? 5 : 8 + index * root.unit
                    z: drag.active ? 3 : lift
                    Item {
                        id: face
                        width: Math.max(12, root.unit - 14)
                        height: width
                        property real shift: (root.far ? -1 : 1) * slot.lift * width * 0.6
                        x: (parent.width - width) / 2 + (root.horizontal ? 0 : shift) + (drag.active ? drag.activeTranslation.x : 0)
                        y: (parent.height - height) / 2 + (root.horizontal ? shift : 0) + (drag.active ? drag.activeTranslation.y : 0)
                        scale: tap.pressed ? 0.9 : 1 + slot.lift
                        Behavior on scale {
                            NumberAnimation {
                                duration: Preferences.ms(190)
                                easing.type: Easing.OutCubic
                            }
                        }
                        Behavior on shift {
                            NumberAnimation {
                                duration: Preferences.ms(190)
                                easing.type: Easing.OutCubic
                            }
                        }
                        Image {
                            id: glyph
                            anchors.fill: parent
                            source: slot.music ? Music.coverFor(Media.player) : slot.app ? Dock.iconFor(slot.app) || Quickshell.iconPath(Dock.entryFor(slot.app)?.icon || slot.app, true) : ""
                            sourceSize: Qt.size(width * 2, height * 2)
                            asynchronous: true
                            mipmap: true
                            fillMode: Image.PreserveAspectFit
                        }
                        Grid {
                            visible: slot.launcher
                            anchors.centerIn: parent
                            columns: 3
                            spacing: face.width * 0.07
                            Repeater {
                                model: 9
                                Rectangle {
                                    width: face.width * 0.2
                                    height: width
                                    radius: width * 0.32
                                    color: Theme.primary
                                }
                            }
                        }
                        LabelText {
                            anchors.centerIn: parent
                            visible: !slot.launcher && glyph.status !== Image.Ready
                            text: slot.music ? "♫" : slot.app.charAt(0).toUpperCase()
                            font.pixelSize: parent.width * 0.55
                        }
                    }
                    Rectangle {
                        visible: slot.count > 0
                        width: root.horizontal && slot.count > 1 ? 12 : 5
                        height: !root.horizontal && slot.count > 1 ? 12 : 5
                        radius: 2.5
                        color: Dock.activeClass === slot.app ? Theme.primary : Theme.onSurfaceVariant
                        x: root.horizontal ? (parent.width - width) / 2 : root.far ? parent.width - 5 : 0
                        y: root.horizontal ? root.far ? parent.height - 5 : 0 : (parent.height - height) / 2
                    }
                    TapHandler {
                        id: tap
                        acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                        onTapped: (event, button) => {
                            if (slot.launcher) {
                                const st = ShellState.forScreen(root.screen);
                                if (st)
                                    st.launcherOpen = !st.launcherOpen;
                            } else if (slot.music)
                                Media.toggle();
                            else if (button === Qt.RightButton) {
                                const p = slot.mapToGlobal(event.position.x, event.position.y);
                                Dock.openMenu(slot.app, slot.pinned, slot.count, p.x, p.y, root.output, root.edge, root.depth + 8);
                            } else if (button === Qt.MiddleButton)
                                Dock.launch(slot.app);
                            else
                                Dock.activate(slot.app);
                        }
                    }
                    DragHandler {
                        id: drag
                        target: null
                        enabled: slot.pinned
                        onActiveChanged: if (!active) {
                            const p = slot.mapToItem(band, centroid.position.x, centroid.position.y);
                            const targetIndex = Math.floor(((root.horizontal ? p.x - root.widgetSpan : p.y) - 8) / root.unit) - 1;
                            Dock.movePinned(slot.index - 1, targetIndex);
                        }
                    }
                }
            }
        }
    }
}
