pragma ComponentBehavior: Bound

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

    function showOnBar(item, index) {
        if (collapse)
            return TrayPins.isPinned(item, pinnedKeys);
        return index < limit;
    }

    function openHost(anchor) {
        scene.toggleCard("tray", anchor, { overflow: true });
    }

    BusListModel {
        id: trayRows
        topic: Bus.connected ? "tray" : ""
        path: "items"
        key: "service"
        roles: ["service", "id", "title", "status", "category", "iconName", "iconPath",
            "overlayName", "overlayPath", "attentionMovie", "tooltip", "itemIsMenu", "menu"]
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
                scale: itemPress.pressed ? K.Look.pressShrink : 1

                TrayImage {
                    anchors.centerIn: parent
                    width: K.Style.barIcon
                    height: K.Style.barIcon
                    entry: trayItem.modelData
                    sourceSize: Qt.size(
                        Math.max(1, Math.round(width * Screen.devicePixelRatio * 2)),
                        Math.max(1, Math.round(height * Screen.devicePixelRatio * 2)))
                }

                K.PressLayer {
                    hovered: itemPress.containsMouse
                    pressed: itemPress.pressed
                }

                TrayPointer {
                    id: itemPress
                    entry: trayItem.modelData
                    onMenuRequested: context => root.scene.toggleCard("tray", trayItem,
                        { actions: context && root.collapse, item: trayItem.modelData.service })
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
