pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui.Singletons
import shell.services
import "../kit" as K

// The dock's pins on the bar, so the dock can stay off. One pin list for both:
// pinning here, in the Stage Editor or with `ryoku-shell dock pin` is the same act.
// Each bar copy marks and focuses only the windows on its own screen's workspace.
Item {
    id: root

    required property var scene
    required property string lane

    readonly property var pins: Dock.pinnedOrStarter()
    readonly property var hereWindows: {
        const workspace = root.scene.workspaceForOutput();
        if (!workspace)
            return [];
        return Wm.windowsOnWorkspace(workspace.id !== undefined ? workspace.id : workspace.name);
    }
    readonly property bool screenFocused: Wm.focusedOutput === root.scene.screenName
    property bool present: pins.length > 0

    readonly property real pitch: K.Style.barIcon + 8 * K.Style.scale
    // A drag edits workOrder and moves the icons there; the pins are saved once, on release.
    property var workOrder: []
    property string dragId: ""
    property real dragX: 0
    readonly property bool dragging: dragId !== ""

    implicitWidth: present ? appRow.width + K.Style.hitPad * 2 : 0
    implicitHeight: K.Style.barH

    function nameFor(id) {
        const entry = Dock.entryFor(id);
        return entry && entry.name ? entry.name : id;
    }

    function windowsHere(id) {
        return root.hereWindows.filter(w => Dock.sameApp(Dock.classOf(w), id))
            .sort((a, b) => a.id < b.id ? -1 : (a.id > b.id ? 1 : 0));
    }

    // A window here is focused, or the next one cycled to; none here falls back
    // to the dock's own activate, which finds the app elsewhere or launches it.
    function activate(id) {
        const here = root.windowsHere(id);
        if (here.length === 0) {
            Dock.activate(id);
            return;
        }
        const focused = Wm.focusedWindow;
        const at = focused ? here.findIndex(w => w.id === focused.id) : -1;
        Wm.focusWindow(here[(at + 1) % here.length].id);
    }

    function slotCentre(slot) {
        return slot * root.pitch + K.Style.barIcon / 2;
    }

    function beginDrag(id) {
        root.workOrder = root.pins.slice();
        root.dragX = root.slotCentre(root.workOrder.indexOf(id));
        root.dragId = id;
    }

    // Trade places only once the pointer passes the neighbour's centre, so an icon
    // does not flicker across the gap between two.
    function dragMove(scenePoint) {
        if (!root.dragging)
            return;
        const along = appRow.mapFromItem(null, scenePoint.x, scenePoint.y).x;
        root.dragX = Math.max(K.Style.barIcon / 2, Math.min(appRow.width - K.Style.barIcon / 2, along));
        const order = root.workOrder.slice();
        let slot = order.indexOf(root.dragId);
        while (slot + 1 < order.length && along >= root.slotCentre(slot + 1)) {
            order.splice(slot, 2, order[slot + 1], order[slot]);
            ++slot;
        }
        while (slot > 0 && along <= root.slotCentre(slot - 1)) {
            order.splice(slot - 1, 2, order[slot], order[slot - 1]);
            --slot;
        }
        if (order.join("\n") !== root.workOrder.join("\n"))
            root.workOrder = order;
    }

    function endDrag() {
        if (!root.dragging)
            return;
        const order = root.workOrder.slice();
        root.dragId = "";
        if (order.join("\n") !== root.pins.join("\n"))
            Dock.setPinned(order);
    }

    // The dock's own app menu, hung below the bar. With the dock design set to
    // none nothing draws that menu, so the settings open instead.
    function openMenu(item, id) {
        if (Dock.design === "none") {
            root.scene.openSettings("modules");
            return;
        }
        const point = item.mapToGlobal(item.width / 2, item.height / 2);
        Dock.openMenu(id, true, Dock.countFor(id), point.x, point.y,
            root.scene.screenName, "top", K.Style.barH);
    }

    function hintFor(id, count) {
        const name = nameFor(id);
        return count > 1 ? I18n.tr("%1, %2 windows").arg(name).arg(count) : name;
    }

    Item {
        id: appRow

        anchors.centerIn: parent
        width: Math.max(0, root.pins.length * root.pitch - 8 * K.Style.scale)
        height: K.Style.barH

        Repeater {
            model: root.pins

            delegate: Item {
                id: appItem

                required property string modelData
                required property int index

                readonly property bool beingDragged: root.dragId === modelData
                readonly property int slot: root.dragging ? root.workOrder.indexOf(modelData) : index
                readonly property string iconSource: Dock.iconFor(modelData)
                readonly property int count: root.windowsHere(modelData).length
                readonly property bool focused: root.screenFocused && appItem.count > 0
                    && Dock.sameApp(Dock.activeClass, modelData)

                x: beingDragged ? root.dragX - width / 2 : slot * root.pitch
                z: beingDragged ? 1 : 0
                width: K.Style.barIcon
                height: K.Style.barH
                scale: tap.pressed ? K.Look.pressShrink : 1

                Behavior on scale {
                    enabled: !K.Style.still
                    NumberAnimation { duration: K.Style.snap; easing.type: Easing.OutCubic }
                }

                Behavior on x {
                    enabled: !appItem.beingDragged && !K.Style.still
                    NumberAnimation { duration: K.Style.snap; easing.type: Easing.OutCubic }
                }

                Image {
                    id: appIcon
                    anchors.centerIn: parent
                    width: K.Style.barIcon
                    height: K.Style.barIcon
                    visible: appItem.iconSource.length > 0 && status !== Image.Error
                    source: appItem.iconSource
                    sourceSize: Qt.size(
                        Math.max(1, Math.round(width * Screen.devicePixelRatio * 2)),
                        Math.max(1, Math.round(height * Screen.devicePixelRatio * 2)))
                    fillMode: Image.PreserveAspectFit
                    asynchronous: true
                    smooth: true
                    mipmap: true
                }

                K.Glyph {
                    anchors.centerIn: parent
                    visible: !appIcon.visible
                    name: "apps"
                    size: K.Style.barIcon
                    tone: "dim"
                }

                Rectangle {
                    visible: appItem.count > 0
                    anchors.horizontalCenter: parent.horizontalCenter
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 3 * K.Style.scale
                    width: (appItem.focused ? 10 : 4) * K.Style.scale
                    height: 2 * K.Style.scale
                    radius: K.Style.radius
                    color: appItem.focused ? K.Style.accent : K.Style.inkDim
                }

                // Hover tint and hint only. Taps and drags both live in the layer above,
                // as in the dock: a press here would never reach a drag handler.
                K.Press {
                    id: appPress
                    radius: K.Style.radius
                }

                Item {
                    anchors.fill: parent

                    TapHandler {
                        id: tap
                        acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                        onTapped: (eventPoint, button) => {
                            if (button === Qt.RightButton)
                                root.openMenu(appItem, appItem.modelData);
                            else if (button === Qt.MiddleButton)
                                Dock.launch(appItem.modelData);
                            else
                                root.activate(appItem.modelData);
                        }
                    }

                    DragHandler {
                        enabled: root.pins.length > 1
                        acceptedButtons: Qt.LeftButton
                        target: null
                        grabPermissions: PointerHandler.CanTakeOverFromAnything
                        onActiveChanged: active ? root.beginDrag(appItem.modelData) : root.endDrag()
                        onCentroidChanged: if (active) root.dragMove(centroid.scenePosition)
                    }
                }

                K.Hint {
                    target: appItem
                    text: root.hintFor(appItem.modelData, appItem.count)
                    shown: appPress.hovered && !root.dragging
                }
            }
        }
    }
}
