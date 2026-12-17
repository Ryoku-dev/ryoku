pragma ComponentBehavior: Bound

import shell.services as ShellIcons
import QtQuick
import Quickshell
import Ryoku.Bus
import Ryoku.Ui.Singletons
import shell.services
import "tray.js" as TrayPins
import "../kit" as K
import "../settings" as S

Item {
    id: root

    required property var scene
    required property string lane
    property bool present: trayRows.count > 0

    readonly property bool collapse: S.Prefs.trayCollapse
    readonly property var pinnedKeys: S.Prefs.trayPinned || []
    readonly property int limit: S.Prefs.trayLimit
    readonly property bool hasOverflow: !collapse && trayRows.count > limit

    implicitWidth: present ? iconRow.implicitWidth + K.Style.hitPad * 2 : 0
    implicitHeight: K.Style.barH

    function displayName(item) {
        return TrayPins.displayName(item, I18n.tr("Tray app"));
    }

    function showOnBar(item, index) {
        if (collapse)
            return TrayPins.isPinned(item, pinnedKeys);
        return index < limit;
    }

    function pointFor(item) {
        return item.mapToGlobal(item.width / 2, item.height);
    }

    function activate(item, anchor) {
        if (!item || !item.service)
            return;
        if (item.itemIsMenu) {
            scene.toggleCard("tray", anchor, { item: item.service });
            return;
        }
        const point = pointFor(anchor);
        Tray.activate(item.service, Math.round(point.x), Math.round(point.y));
    }

    function secondaryActivate(item, anchor) {
        if (!item || !item.service)
            return;
        const point = pointFor(anchor);
        Tray.send("tray.secondaryActivate", {
            service: item.service,
            x: Math.round(point.x),
            y: Math.round(point.y)
        });
    }

    function openHost(anchor) {
        scene.toggleCard("tray", anchor, { overflow: true });
    }

    // Pin controls belong to the collapsed tray. Without it a right-click opens
    // the app's own menu, as it always did.
    function openIconActions(item, anchor) {
        if (!item || !item.service)
            return;
        scene.toggleCard("tray", anchor, collapse
            ? { actions: true, item: item.service }
            : { item: item.service });
    }

    BusListModel {
        id: trayRows
        topic: Bus.connected ? "tray" : ""
        path: "items"
        key: "service"
        roles: ["service", "id", "title", "status", "category", "iconName", "iconPath",
            "tooltip", "itemIsMenu", "menu"]
    }

    Row {
        id: iconRow

        anchors.centerIn: parent
        spacing: 8 * K.Style.scale

        Item {
            id: hostButton

            visible: root.present && root.collapse
            width: K.Style.barIcon
            height: K.Style.barH
            scale: hostPress.pressScale

            K.Glyph {
                anchors.centerIn: parent
                name: "apps"
                size: K.Style.barIcon
                tone: "dim"
            }

            K.Press {
                id: hostPress
                radius: K.Style.radius
                onClicked: mouse => root.openHost(hostButton)
            }

            K.Hint {
                target: hostButton
                text: I18n.tr("Tray")
                shown: hostPress.hovered
            }
        }

        Repeater {
            model: trayRows

            delegate: Item {
                id: trayItem

                required property var modelData
                required property int index

                visible: root.showOnBar(trayItem.modelData, trayItem.index)
                width: K.Style.barIcon
                height: K.Style.barH
                scale: itemPress.pressScale

                Image {
                    anchors.centerIn: parent
                    width: K.Style.barIcon
                    height: K.Style.barIcon
                    source: trayItem.modelData.iconPath
                        ? "file://" + trayItem.modelData.iconPath
                        : ShellIcons.Icons.path(trayItem.modelData.iconName || "", true)
                    sourceSize: Qt.size(
                        Math.max(1, Math.round(width * Screen.devicePixelRatio * 2)),
                        Math.max(1, Math.round(height * Screen.devicePixelRatio * 2)))
                    fillMode: Image.PreserveAspectFit
                    asynchronous: true
                    smooth: true
                    mipmap: true
                }

                K.Press {
                    id: itemPress
                    radius: K.Style.radius
                    onClicked: mouse => root.activate(trayItem.modelData, trayItem)
                    onRightClicked: root.openIconActions(trayItem.modelData, trayItem)
                    onMiddleClicked: root.secondaryActivate(trayItem.modelData, trayItem)
                }

                K.Hint {
                    target: trayItem
                    text: root.displayName(trayItem.modelData)
                    shown: itemPress.hovered
                }
            }
        }

        Item {
            id: overflowButton

            visible: root.hasOverflow
            width: root.hasOverflow ? K.Style.barIcon : 0
            height: K.Style.barH
            scale: overflowPress.pressScale

            K.Glyph {
                anchors.centerIn: parent
                name: "expand_more"
                size: K.Style.barIcon
                tone: "dim"
            }

            K.Press {
                id: overflowPress
                radius: K.Style.radius
                onClicked: mouse => root.scene.toggleCard("tray", overflowButton,
                    { overflow: true })
            }

            K.Hint {
                target: overflowButton
                text: I18n.tr("More tray items")
                shown: overflowPress.hovered
            }
        }
    }
}
