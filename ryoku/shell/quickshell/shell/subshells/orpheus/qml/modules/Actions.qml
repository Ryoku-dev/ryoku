pragma ComponentBehavior: Bound

import QtQuick
import "../kit" as K
import "../settings" as S

Item {
    id: root

    required property var scene
    required property string lane

    readonly property var actionIds: {
        const configured = S.Prefs.actions || [];
        const known = ["launcher", "ask", "overview", "clipboard",
            "capture", "wallpaper", "hub", "quicksettings"];
        const result = [];
        for (let i = 0; i < configured.length; ++i) {
            const id = String(configured[i]);
            if (known.indexOf(id) >= 0 && result.indexOf(id) < 0)
                result.push(id);
        }
        return result;
    }

    property bool present: actionIds.length > 0

    implicitWidth: present ? actions.implicitWidth + 2 * K.Style.hitPad : 0
    implicitHeight: K.Style.barH
    height: K.Style.barH

    function iconFor(id) {
        switch (id) {
        case "launcher": return "search";
        case "ask": return "auto_awesome";
        case "overview": return "grid_view";
        case "clipboard": return "content_paste";
        case "capture": return "screenshot_region";
        case "wallpaper": return "wallpaper";
        case "hub": return "settings";
        case "quicksettings": return "tune";
        default: return "bolt";
        }
    }

    Row {
        id: actions
        anchors.centerIn: parent
        spacing: 0

        Repeater {
            model: root.actionIds

            delegate: Item {
                id: actionItem

                required property var modelData

                width: Math.round(28 * K.Style.scale)
                height: K.Style.barH

                K.Glyph {
                    anchors.centerIn: parent
                    scale: actionPress.pressScale
                    name: root.iconFor(String(actionItem.modelData))
                    size: K.Style.barIcon
                    tone: "dim"
                }

                K.Press {
                    id: actionPress
                    radius: K.Style.radius
                    onClicked: root.scene.runAction(String(actionItem.modelData))
                    onRightClicked: root.scene.runAction(String(actionItem.modelData))
                }

                K.Hint {
                    target: actionItem
                    text: root.scene.actionHint(String(actionItem.modelData))
                    shown: actionPress.hovered
                }
            }
        }
    }
}