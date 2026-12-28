pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import Ryoku.Ui.Singletons
import Lithic as L

// Shared confirmation for desktop and bar session actions.
PanelWindow {
    id: root

    required property var modelData
    property string action: ""
    property string message: ""
    property var items: []
    property string positiveLabel: ""
    property string negativeLabel: I18n.tr("Cancel")
    // The eyebrow, the card title and the icon default to the session action's
    // own copy. A caller that is not a session action (the updater's stash
    // question) names its own, and the positive button still carries the verb.
    property string eyebrow: I18n.tr("Desktop")
    property string eyebrowGloss: "卓上"
    property string title: ""
    property string icon: ""
    readonly property string shownTitle: root.title !== "" ? root.title : root.positiveLabel
    readonly property string shownIcon: root.icon !== "" ? root.icon
        : root.action === "shutdown" ? "power_settings_new"
        : root.action === "reboot" ? "restart_alt" : "logout"
    property string focusedChoice: "confirm"
    signal confirmed(string action)
    signal cancelled(string action)

    function activateFocused() {
        if (root.focusedChoice === "confirm")
            root.confirmed(root.action);
        else
            root.cancelled(root.action);
    }

    screen: modelData
    visible: root.action !== ""
    AgentHold { name: "question-" + (root.modelData ? root.modelData.name : ""); held: root.visible }
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.keyboardFocus: root.action !== "" ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
    WlrLayershell.namespace: "ryoku-dialog"
    anchors { top: true; bottom: true; left: true; right: true }

    mask: Region {
        x: card.x
        y: card.y
        width: card.width
        height: card.height
    }

    onActionChanged: if (root.action !== "") {
        root.focusedChoice = root.action === "update-prompt" ? "cancel" : "confirm";
        keyboard.forceActiveFocus();
    }

    Item {
        id: keyboard
        anchors.fill: parent
        focus: root.action !== ""
        Keys.onEscapePressed: root.cancelled(root.action)
        Keys.onReturnPressed: root.activateFocused()
        Keys.onEnterPressed: root.activateFocused()
        Keys.onPressed: event => {
            if (event.key === Qt.Key_Tab || event.key === Qt.Key_Backtab) {
                root.focusedChoice = root.focusedChoice === "confirm" ? "cancel" : "confirm";
                event.accepted = true;
                return;
            }
            if (!itemList.visible || !itemList.interactive)
                return;
            const step = Tokens.s4;
            let delta = 0;
            switch (event.key) {
            case Qt.Key_Home: itemList.positionViewAtBeginning(); break;
            case Qt.Key_End: itemList.positionViewAtEnd(); break;
            case Qt.Key_Up: delta = -step; break;
            case Qt.Key_Down: delta = step; break;
            case Qt.Key_PageUp: delta = -Math.max(1, itemList.height - step); break;
            case Qt.Key_PageDown: delta = Math.max(1, itemList.height - step); break;
            default: return;
            }
            if (delta !== 0) {
                const start = itemList.originY;
                const end = start + itemList.contentHeight - itemList.height;
                itemList.contentY = Math.max(start, Math.min(end, itemList.contentY + delta));
            }
            event.accepted = true;
        }

        L.CutRect {
            id: card
            // Lithic heads the card with its own running label; the other styles start at the title
            readonly property bool engraved: L.Lithic.style.look.engraved
            readonly property real pad: engraved ? Tokens.s5 : L.Lithic.style.size.dialogPadding
            anchors.centerIn: parent
            width: Math.min(Tokens.s7 * 8, root.width - Tokens.s4 * 2)
            height: content.implicitHeight + pad * 2
            part: "dialog"
            shadow: "dialog"
            fill: L.Lithic.paint("dialog")
            strokeColor: L.Lithic.paint("dialogStroke")
            strokeWidth: L.LithicTokens.size.hairline
            opacity: root.action !== "" ? 1 : 0
            scale: root.action !== "" ? 1 : 0.96
            L.ChiselNumberBehavior on opacity { duration: L.Lithic.style.motion.hoverIn }
            L.ChiselNumberBehavior on scale { duration: L.Lithic.style.motion.hoverIn }

            Column {
                id: content
                x: card.pad
                y: card.pad
                width: card.width - card.pad * 2
                spacing: Tokens.s5

                Row {
                    id: heading
                    visible: card.engraved
                    width: parent.width
                    spacing: Tokens.s2
                    L.Label {
                        id: gloss
                        visible: UiPreferences.showJapaneseGloss && root.eyebrowGloss !== ""
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.eyebrowGloss
                        ink: L.Lithic.fg3
                        font.family: Tokens.jp
                        elide: Text.ElideNone
                    }
                    L.Label {
                        id: label
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.eyebrow
                        typeRole: "caption"
                        stamp: true
                        elide: Text.ElideNone
                    }
                    Rectangle {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(0, heading.width - label.width - Tokens.s2 - (gloss.visible ? gloss.width + Tokens.s2 : 0))
                        height: L.LithicTokens.size.hairline
                        color: L.Lithic.vein
                    }
                }

                Row {
                    width: parent.width
                    spacing: Tokens.s4
                    L.Glyph {
                        id: mark
                        name: root.shownIcon
                        size: 24
                        ink: L.Lithic.paint("dialogText")
                    }
                    Column {
                        width: parent.width - mark.width - parent.spacing
                        spacing: Tokens.s2
                        L.Label {
                            width: parent.width
                            text: root.shownTitle
                            textFormat: Text.PlainText
                            typeRole: "section"
                            ink: L.Lithic.paint("dialogTitle")
                            wrapMode: Text.Wrap
                            maximumLineCount: 2
                        }
                        L.Label {
                            width: parent.width
                            text: root.message
                            textFormat: Text.PlainText
                            typeRole: "body"
                            ink: L.Lithic.paint("dialogText")
                            wrapMode: Text.Wrap
                            maximumLineCount: 8
                        }
                    }
                }

                ListView {
                    id: itemList
                    visible: root.items.length > 0
                    width: parent.width
                    height: Math.min(contentHeight, Tokens.s7 * 3)
                    clip: true
                    interactive: contentHeight > height
                    boundsBehavior: Flickable.StopAtBounds
                    model: root.items
                    spacing: Tokens.s1
                    delegate: L.Label {
                        required property string modelData
                        width: itemList.width
                        text: modelData
                        textFormat: Text.PlainText
                        typeRole: "caption"
                        ink: L.Lithic.paint("dialogText")
                        wrapMode: Text.Wrap
                    }
                }

                Row {
                    anchors.right: parent.right
                    spacing: L.Lithic.style.size.dialogActionGap

                    L.Plaque {
                        kind: "quiet"
                        focusPolicy: Qt.NoFocus
                        text: root.negativeLabel
                        previewState: keyboard.activeFocus && root.focusedChoice === "cancel" ? "focus" : ""
                        onClicked: root.cancelled(root.action)
                    }
                    L.Plaque {
                        kind: "gold"
                        focusPolicy: Qt.NoFocus
                        text: root.positiveLabel
                        previewState: keyboard.activeFocus && root.focusedChoice === "confirm" ? "focus" : ""
                        onClicked: root.confirmed(root.action)
                    }
                }
            }
        }
    }
}
