pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import stage as Stage
import shell.services
import "../../../modules/wallpaper" as Wall
import "Layouts.js" as L

Item {
    id: root
    required property var screen
    property var layout: Preferences.screen(output).layouts[Preferences.screen(output).index]
    signal openMusic
    signal editModules
    signal openModule(string page)
    signal reorderModules(var modules)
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
    readonly property var configuredModules: L.dockModules(layout, !!Preferences.get("shelfWeather"), !!Preferences.get("shelfMusic"))
    readonly property var modules: configuredModules.filter(k => horizontal || k === "Apps" || k === "Launcher")
    readonly property var widgetModules: modules.filter(k => k !== "Apps" && k !== "Launcher")
    function unitsFor(kind) {
        return kind === "Apps" ? apps.length : kind === "Launcher" ? 1 : L.moduleSpan(kind, L.moduleSize(layout, "dock", kind), "dock");
    }
    function offset(kind) {
        let n = 0;
        for (const k of modules) {
            if (k === kind) return n * unit;
            n += unitsFor(k);
        }
        return n * unit;
    }
    function moveModule(kind, delta) {
        const pos = offset(kind) + unitsFor(kind) * unit / 2 + (horizontal ? delta.x : delta.y);
        let nearest = kind, best = Infinity;
        for (const k of modules) {
            const d = Math.abs(pos - offset(k) - unitsFor(k) * unit / 2);
            if (d < best) { nearest = k; best = d; }
        }
        reorderModules(L.move(configuredModules, configuredModules.indexOf(kind), configuredModules.indexOf(nearest)));
    }
    readonly property int totalUnits: Math.max(1, modules.reduce((n,k) => n + unitsFor(k), 0))
    readonly property int slots: modules.includes("Apps") ? apps.length : 0
    readonly property int unit: Math.max(8, Math.min(Preferences.get("dock") + 14, Math.floor(((horizontal ? win.width : win.height) - 36) / totalUnits)))
    SystemClock { id: dockClock; precision: SystemClock.Minutes }
    Wall.Wallpaper { id: wall; screen: root.screen }
    readonly property int depth: unit + 10
    readonly property int span: Math.min(unit * totalUnits + 16, (horizontal ? win.width : win.height) - 12)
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
            color: "transparent"
            sheen: false
            border.width: 0
            cut: 24
            HoverHandler {
                id: hover
            }
            GlassSurface {
                anchors.fill: parent
                screenSize: Qt.size(root.screen?.width || 1, root.screen?.height || 1)
                origin: Qt.point(band.x + (root.edge === "right" ? screenSize.width - win.width : 0),
                    band.y + (root.edge === "bottom" ? screenSize.height - win.height : 0))
                wallpaper: wall.wallpaperUrl
                fit: wall.fit
                radius: band.radius
            }
            MouseArea {
                anchors.fill: parent
                acceptedButtons: Qt.RightButton
                onClicked: root.editModules()
            }
            Repeater {
                model: root.modules
                delegate: ModuleGrip {
                    required property string modelData
                    x: root.horizontal ? 8 + root.offset(modelData) + root.unitsFor(modelData) * root.unit / 2 - width / 2 : 0
                    y: root.horizontal ? 0 : 8 + root.offset(modelData) + root.unitsFor(modelData) * root.unit / 2 - height / 2
                    show: hover.hovered
                    onDropped: delta => root.moveModule(modelData, delta)
                }
            }
            Repeater {
                model: root.widgetModules
                delegate: WidgetCard {
                    required property string modelData
                    x: 8 + root.offset(modelData)
                    y: 5
                    width: Math.max(1, root.unitsFor(modelData) * root.unit - 5)
                    height: root.unit
                    visible: root.shown
                    kind: modelData
                    presentation: "dock"
                    owner: "dock-" + root.output + "-" + modelData
                    layout: root.layout
                    clock: dockClock
                    cut: 14
                    onOpenPage: name => root.openModule(name)
                    onRunGroup: Preferences.launchGroup(layout, root.output)
                }
            }
            Loader {
                active: root.modules.includes("Launcher")
                x: root.horizontal ? 8 + root.offset("Launcher") : 5
                y: root.horizontal ? 5 : 8 + root.offset("Launcher")
                width: root.unit
                height: root.unit
                sourceComponent: Item {
                    Grid {
                        anchors.centerIn: parent
                        columns: 3
                        spacing: root.unit * 0.055
                        Repeater {
                            model: 9
                            Rectangle {
                                width: root.unit * 0.15
                                height: width
                                radius: width * 0.32
                                color: "#e5ffffff"
                            }
                        }
                    }
                    TapHandler {
                        onTapped: {
                            const st = ShellState.forScreen(root.screen);
                            if (st) st.launcherOpen = !st.launcherOpen;
                        }
                    }
                }
            }
            Repeater {
                model: root.slots
                delegate: Item {
                    id: slot
                    required property int index
                    readonly property string app: root.apps[index] || ""
                    readonly property bool pinned: root.pins.includes(app)
                    readonly property int count: app ? Dock.countFor(app) : 0
                    readonly property real dist: Math.abs((root.horizontal ? hover.point.position.x - root.offset("Apps") : hover.point.position.y - root.offset("Apps")) - 8 - (index + 0.5) * root.unit) / root.unit
                    readonly property real lift: hover.hovered && !drag.active ? Math.max(0, 1 - dist / 1.7) * Preferences.get("zoom") / 100 : 0
                    width: root.unit
                    height: root.unit
                    x: root.horizontal ? 8 + root.offset("Apps") + index * root.unit : 5
                    y: root.horizontal ? 5 : 8 + root.offset("Apps") + index * root.unit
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
                            source: slot.app ? Dock.iconFor(slot.app) || Quickshell.iconPath(Dock.entryFor(slot.app)?.icon || slot.app, true) : ""
                            sourceSize: Qt.size(width * 2, height * 2)
                            asynchronous: true
                            mipmap: true
                            fillMode: Image.PreserveAspectFit
                        }
                        LabelText {
                            anchors.centerIn: parent
                            visible: glyph.status !== Image.Ready
                            text: slot.app.charAt(0).toUpperCase()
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
                            if (button === Qt.RightButton) {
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
                            const targetIndex = Math.floor(((root.horizontal ? p.x : p.y) - root.offset("Apps") - 8) / root.unit);
                            Dock.movePinned(slot.index, targetIndex);
                        }
                    }
                }
            }
        }
    }
}
