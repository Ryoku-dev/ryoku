pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import stage as Stage
import shell.services
import "Layouts.js" as L
import "Catalogue.js" as C

Item {
    id: root
    required property var screen
    property var layout: Preferences.screen(output).layouts[Preferences.screen(output).index]
    signal launchpadRequested
    signal openMusic
    signal editModules
    signal openModule(string page)
    signal inspect(string uid)
    readonly property var collection: Preferences.docks(output)
    readonly property var space: collection.spaces[collection.index]
    function pref(k) { return space.style[k] ?? Preferences.get(k); }
    function keyOf(i) { return ["Apps","Launcher"].includes(i.key)?i.key:i.id; }
    function instance(id) { return space.items.find(i=>keyOf(i)===id); }
    readonly property real inset: space.style.distance ?? 8
    property bool surfaceVisible: true
    property bool stageEditing: false
    property string openFolder: ""
    signal openSettings
    property alias surface: win
    readonly property string output: screen?.name || ""
    readonly property var workspace: Wm.workspaces.find(w => w.output === output && w.active)
    readonly property var pins: {
        void DesktopEntries.applications.values;
        return Dock.pinnedOrStarter();
    }
    readonly property var apps: {
        void Dock.iconRev
        const candidates = space.style.running===0 ? pins : Dock.resolve(pins, Dock.clients)
        return C.visibleDockApps(candidates, space.items, layout, id=>Dock.canonicalId(id))
    }
    readonly property string edge: ["bottom", "left", "right", "top"][root.pref("edge")]
    readonly property bool horizontal: edge === "bottom" || edge === "top"
    readonly property bool far: edge === "bottom" || edge === "right"
    readonly property int mode: root.pref("hide")
    readonly property bool shown: (!!openFolder && widgetModules.includes(openFolder)) || stageEditing || hover.hovered || railHover.hovered || Dock.menuScreen === output && Dock.menuOpen || mode === 0 || mode === 1 && (workspace ? !workspace.occupied : !Dock.anyFocused)
    readonly property var configuredModules: space.items.map(keyOf)
    readonly property var modules: (configuredModules.includes("Launcher") ? configuredModules : ["Launchpad"].concat(configuredModules)).filter(k => k === "Launchpad" || !space.style.collapse || Media.playing || C.descriptor(instance(k).key).group!=="Music")
    readonly property var widgetModules: modules.filter(k => k !== "Apps" && k !== "Launcher" && k !== "Launchpad")
    function unitsFor(kind) {
        if(kind==="Apps")return stageEditing ? Math.max(1,apps.length) : apps.length;
        const item = instance(kind)
        if (!item) return 1
        const design = C.descriptor(item.key)
        if (!horizontal && (design.group === "Music" || design.group === "Weather" && design.style < 6))
            return 1
        return design.span + (item.size - 1) * 0.5
    }
    function offset(kind) {
        let n = 0;
        for (const k of modules) {
            if (k === kind) return n * unit;
            n += unitsFor(k);
        }
        return n * unit;
    }
    function showContext(pos, uid) {
        dockContext.uid = uid || "";
        const x = Math.max(0, Math.min(band.width-dockContext.width, pos.x));
        const y = root.edge === "bottom" ? -dockContext.implicitHeight-6 : root.edge === "top" ? band.height+6 : pos.y;
        dockContext.popup(band, x, y);
    }
    function moveModule(kind, delta) {
        const pos = offset(kind) + unitsFor(kind) * unit / 2 + (horizontal ? delta.x : delta.y);
        let nearest = kind, best = Infinity;
        for (const k of modules) {
            if (k === "Launchpad") continue;
            const d = Math.abs(pos - offset(k) - unitsFor(k) * unit / 2);
            if (d < best) { nearest = k; best = d; }
        }
        Preferences.editDock(output,Object.assign({},space,{items:L.move(space.items, configuredModules.indexOf(kind), configuredModules.indexOf(nearest))}));
    }
    readonly property real totalUnits: Math.max(1, modules.reduce((n,k) => n + unitsFor(k), 0))
    readonly property int slots: modules.includes("Apps") ? apps.length : 0
    readonly property int unit: Math.max(8, Math.min(root.pref("dock") + 14, Math.floor(((horizontal ? win.width : win.height) - 36) * ((space.style.length??100)/100) / totalUnits)))
    component DockAction: MenuItem {
        id: action
        height: 32
        contentItem: LabelText { text: action.text; font.pixelSize: 13; leftPadding: 9 }
        background: Rectangle { radius: 7; color: action.highlighted ? "#27ffffff" : "transparent" }
    }
    SystemClock { id: dockClock; precision: SystemClock.Minutes }
    readonly property int depth: unit + 10
    readonly property int span: Math.min(unit * totalUnits + 16, (horizontal ? win.width : win.height) - 12)
    readonly property int editMargin: stageEditing ? 30 : 0
    readonly property int thickness: depth + Math.max(editMargin, Math.ceil(unit * 0.64) + 12) + inset
    readonly property real along: 6 + ((horizontal ? win.width : win.height) - span - 12) * root.pref("align") / 2
    property real across: shown ? far ? thickness - depth - inset : inset : far ? thickness - 3 : 3 - depth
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
        exclusiveZone: root.mode === 0 ? root.depth + root.inset + 4 : 0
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
            readonly property real reach: root.editMargin + (root.far ? root.thickness - root.across : root.across + root.depth)
            x: root.horizontal ? root.along : root.far ? root.across - root.editMargin : 0
            y: root.horizontal ? root.far ? root.across - root.editMargin : 0 : root.along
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
            color: root.space.style.material===1 ? root.space.style.fill||"#242428" : "transparent"
            sheen: false
            border.width: 0
            cut: 24
            HoverHandler {
                id: hover
            }
            GlassPanel {
                id: baseGlass
                visible: !root.space.style.material
                anchors.fill: parent
                screenSize: Qt.size(root.screen?.width || 1, root.screen?.height || 1)
                origin: Qt.point(band.x + (root.edge === "right" ? screenSize.width - win.width : 0),
                    band.y + (root.edge === "bottom" ? screenSize.height - win.height : 0))
                radius: band.radius
            }
            MouseArea {
                anchors.fill: parent
                acceptedButtons: Qt.RightButton
                onClicked: mouse => root.showContext(Qt.point(mouse.x,mouse.y), "")
            }
            Menu {
                id: dockContext
                property string uid: ""
                popupType: Popup.Window
                width: 194
                padding: 5
                background: Item {
                    GlassPanel {
                        anchors.fill: parent
                        screenSize: Qt.size(root.screen?.width||1,root.screen?.height||1)
                        origin: Qt.point(band.x + dockContext.x + (root.edge==="right"?screenSize.width-win.width:0), band.y + dockContext.y + (root.edge==="bottom"?screenSize.height-win.height:0))
                        radius: 13
                    }
                }
                DockAction {
                    text: "Edit widget"
                    visible: !!dockContext.uid
                    height: visible ? 32 : 0
                    onTriggered: root.inspect(dockContext.uid)
                }
                DockAction {
                    text: root.stageEditing ? "Done editing" : "Edit dock"
                    onTriggered: root.stageEditing = !root.stageEditing
                }
                DockAction {
                    text: "Create folder with apps"
                    onTriggered: {
                        const next=C.add(root.space,"App Folder")
                        if(next===root.space)return
                        const id=next.items[next.items.length-1].id
                        Preferences.editDock(root.output,next)
                        root.inspect(id)
                    }
                }
                DockAction { text: "Add widgets"; onTriggered: root.editModules() }
                DockAction { text: "Dock settings"; onTriggered: root.openSettings() }
            }
            Repeater {
                model: root.modules.filter(k => k !== "Launchpad")
                delegate: ModuleGrip {
                    id: grip
                    required property string modelData
                    readonly property real centre: 8 + root.offset(modelData) + root.unitsFor(modelData) * root.unit / 2
                    readonly property real lift: root.far ? -root.editMargin / 2 : root.depth + root.editMargin / 2
                    readonly property real dx: dragging && root.horizontal ? translation.x : 0
                    readonly property real dy: dragging && !root.horizontal ? translation.y : 0
                    x: (root.horizontal ? centre : lift) - width / 2
                    y: (root.horizontal ? lift : centre) - height / 2
                    transform: Translate { x: grip.dx; y: grip.dy }
                    origin: Qt.point(baseGlass.origin.x + x + dx, baseGlass.origin.y + y + dy)
                    screenSize: baseGlass.screenSize
                    output: root.output
                    show: root.stageEditing
                    onDropped: delta => root.moveModule(modelData, delta)
                }
            }
            Repeater {
                model: root.widgetModules
                delegate: DockTile {
                    id: widget
                    required property string modelData
                    instance: root.instance(modelData) || {key:"Separator",id:"-",options:{}}
                    output:root.output
                    folderEdge:root.edge
                    folderOrigin:Qt.point(baseGlass.origin.x+widget.x,baseGlass.origin.y+widget.y)
                    style:root.space.style
                    GlassPanel {
                        z: -1
                        anchors.fill: parent
                        visible: widget.glassTile
                        radius: widget.radius
                        output: root.output
                        screenSize: baseGlass.screenSize
                        origin: Qt.point(baseGlass.origin.x + widget.x, baseGlass.origin.y + widget.y)
                    }
                    x: root.horizontal?8+root.offset(modelData):5
                    y: root.horizontal?5:8+root.offset(modelData)
                    width: root.horizontal?Math.max(1,root.unitsFor(modelData)*root.unit-5):root.unit
                    height:root.horizontal?root.unit:Math.max(1,root.unitsFor(modelData)*root.unit-5)
                    visible:root.shown
                    layout:root.layout
                    clock:dockClock
                    onEdit:root.inspect(modelData)
                    onContextRequested: pos => root.showContext(widget.mapToItem(band,pos.x,pos.y),modelData)
                    onOpenMusic:root.openMusic()
                    onOpenGallery:root.editModules()
                    onFolderVisibility: opened=>root.openFolder=opened?modelData:root.openFolder===modelData?"":root.openFolder
                }
            }
            Loader {
                readonly property string buttonKey: root.modules.includes("Launcher") ? "Launcher" : "Launchpad"
                x: root.horizontal ? 8 + root.offset(buttonKey) : 5
                y: root.horizontal ? 5 : 8 + root.offset(buttonKey)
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
                    Accessible.name: "Launchpad"
                    Accessible.role: Accessible.Button
                    Accessible.onPressAction: root.launchpadRequested()
                    HoverHandler { id: overButton }
                    ToolTip.visible: overButton.hovered
                    ToolTip.delay: 500
                    ToolTip.text: "Launchpad"
                    TapHandler { onTapped: root.launchpadRequested() }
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
                    readonly property real lift: hover.hovered && !root.stageEditing && !drag.active ? Math.max(0, 1 - dist / 1.7) * root.pref("zoom") / 100 : 0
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
                        enabled: root.stageEditing && slot.pinned
                        onActiveChanged: if (!active) {
                            const p = slot.mapToItem(band, centroid.position.x, centroid.position.y);
                            const targetIndex = Math.floor(((root.horizontal ? p.x : p.y) - root.offset("Apps") - 8) / root.unit);
                            const visiblePins = root.apps.filter(id=>root.pins.includes(id));
                            const destination = visiblePins[Math.max(0,Math.min(visiblePins.length-1,targetIndex))];
                            const from = root.pins.indexOf(slot.app);
                            const to = root.pins.indexOf(destination);
                            if(from>=0 && to>=0 && from!==to) Dock.movePinned(from,to);
                        }
                    }
                }
            }
        }
    }
}
