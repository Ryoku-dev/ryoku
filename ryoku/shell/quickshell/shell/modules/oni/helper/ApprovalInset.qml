pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "../approval" as Approval
import "../approval/logic.js" as Logic

// An approval in the helper's own window, at the tail of the answer: who asks,
// the exact thing, why, how long it waits, the answers. Enter does nothing
// until Tab reaches a choice; Esc denies.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    // the raw onid request {id, kind, title, subject, detail, requester, options, expires}
    property var approval: null
    property string cursor: ""            // a verdict Tab reached, "" for none
    property bool alwaysOpen: false
    property string error: ""
    signal answered(string id, string verdict)

    readonly property var choices: Logic.choices(root.approval ? root.approval.options : [])
    // "more" stands for the expander until Always is open, so Tab reaches it too
    readonly property var reachable: root.choices.indexOf("always") >= 0 && !root.alwaysOpen
        ? root.choices.filter(c => c !== "always").concat(["more"]) : root.choices
    readonly property string subject: Logic.oneLine(root.approval ? root.approval.subject : "")
    readonly property string why: {
        const d = root.approval && root.approval.detail ? root.approval.detail : [];
        return Logic.plain(d.slice(0, 3).join("\n"));
    }
    function answer(verdict) {
        if (verdict === "more") {
            root.alwaysOpen = true;
            root.cursor = "always";
            return;
        }
        if (root.approval && root.choices.indexOf(verdict) >= 0)
            root.answered(String(root.approval.id), verdict);
    }
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Escape) { root.answer("deny"); return true; }
        if (k === Qt.Key_Tab || k === Qt.Key_Backtab) {
            const list = root.reachable;
            if (!list.length) return true;
            let i = list.indexOf(root.cursor);
            i = i < 0 ? (k === Qt.Key_Tab ? 0 : list.length - 1) : (i + (k === Qt.Key_Tab ? 1 : -1) + list.length) % list.length;
            root.cursor = list[i];
            return true;
        }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) {
            if (root.cursor !== "") root.answer(root.cursor);
            return true;
        }
        return false;
    }
    onApprovalChanged: {
        root.cursor = "";
        root.alwaysOpen = false;
    }

    cutSize: Look.cutRow
    height: col.implicitHeight + Math.round(24 * root.s)
    fill: Lithic.alpha(Lithic.amber, Look.dark ? 0.07 : 0.06)
    strokeColor: Lithic.alpha(Lithic.amber, Look.dark ? 0.45 : 0.5)
    strokeWidth: 1

    Approval.Countdown {
        id: countdown
        expires: Number(root.approval && root.approval.expires ? root.approval.expires : 0)
        running: root.visible && root.approval !== null
    }

    Column {
        id: col
        x: Math.round(14 * root.s)
        y: Math.round(12 * root.s)
        width: parent.width - Math.round(28 * root.s)
        spacing: Math.round(10 * root.s)
        Item {
            width: parent.width
            height: Math.max(Math.round(22 * root.s), title.implicitHeight)
            Symbol { id: shield; anchors.top: parent.top; name: "shield_question"; size: 19; ink: Lithic.amber; chosen: Look.fillChosen }
            Text2 {
                id: title
                x: Math.round(28 * root.s)
                width: parent.width - x - waitText.width - Math.round(8 * root.s)
                text: root.approval ? Logic.plain(root.approval.title || "") : ""
                px: 14
                wrapMode: Text.Wrap
                maximumLineCount: 3
            }
            Micro { id: waitText; anchors.right: parent.right; y: Math.round(4 * root.s); text: countdown.text; color: countdown.closing ? Lithic.amber : Lithic.fg3 }
        }
        Shape {
            visible: root.subject.length > 0
            width: parent.width
            height: Math.round(34 * root.s)
            cutSize: Look.cutToken
            fill: Look.lithic ? Lithic.alpha(Lithic.ground, 0.6) : Lithic.alpha(Lithic.fg, Look.dark ? 0.07 : 0.06)
            strokeColor: Look.lithic ? Lithic.vein : "transparent"
            strokeWidth: Look.lithic ? 1 : 0
            // exact and unelided: a long subject scrolls sideways
            Flickable {
                x: Math.round(12 * root.s)
                width: parent.width - Math.round(24 * root.s)
                height: parent.height
                contentWidth: subj.implicitWidth
                contentHeight: height
                clip: true
                flickableDirection: Flickable.HorizontalFlick
                boundsBehavior: Flickable.StopAtBounds
                Text {
                    id: subj
                    anchors.verticalCenter: parent.verticalCenter
                    text: "$ " + root.subject
                    color: Lithic.fg
                    font.family: Look.mono
                    font.pixelSize: Math.round(11 * root.s)
                    renderType: Text.NativeRendering
                    textFormat: Text.PlainText
                }
            }
        }
        Text2 {
            visible: root.why.length > 0
            width: parent.width
            text: root.why
            textFormat: Text.PlainText
            px: 13
            color: Lithic.fg2
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Text2 {
            visible: root.error.length > 0
            width: parent.width
            text: root.error
            px: 12
            color: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Item {
            width: parent.width
            height: Math.round(32 * root.s)
            Chip {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.choices.indexOf("deny") >= 0
                text: I18n.tr("Deny")
                keyHint: "Esc"
                tier: "quiet"
                focusShown: root.cursor === "deny"
                onClicked: root.answer("deny")
            }
            Row {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(8 * root.s)
                Chip {
                    visible: root.choices.indexOf("once") >= 0
                    text: I18n.tr("Allow once")
                    tier: "tonal"
                    focusShown: root.cursor === "once"
                    onClicked: root.answer("once")
                }
                Chip {
                    visible: root.choices.indexOf("session") >= 0
                    text: I18n.tr("Allow in this chat")
                    tier: "line"
                    focusShown: root.cursor === "session"
                    onClicked: root.answer("session")
                }
                Chip {
                    visible: root.alwaysOpen && root.choices.indexOf("always") >= 0
                    text: I18n.tr("Always")
                    tier: "line"
                    focusShown: root.cursor === "always"
                    onClicked: root.answer("always")
                }
                IconButton {
                    visible: !root.alwaysOpen && root.choices.indexOf("always") >= 0
                    glyph: "expand_more"
                    glyphSize: 17
                    box: 32
                    label: I18n.tr("More answers")
                    focusShown: root.cursor === "more"
                    onClicked: root.answer("more")
                }
            }
        }
    }
}
