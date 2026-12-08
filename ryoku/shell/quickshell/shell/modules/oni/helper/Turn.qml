pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "answer.js" as Answer

// One turn of the thread: the person's question on the design's tonal
// container, then Oni's answer, then who wrote it and what to do with it.
// The last turn carries the thread's own actions: another answer (from any
// model), the question edited, the answers it already has; while it writes,
// Stop.
Column {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property var turn: ({})
    property bool question: true             // the question shows above the answer
    property bool waiting: false             // an approval holds the run
    property bool ring: false
    property string cursor: ""
    property bool escHint: true
    readonly property bool last: root.turn.last === true
    readonly property bool writing: root.turn.state === "writing"
    readonly property bool failed: root.turn.state === "error"
    readonly property bool editable: root.last && !root.writing && String(root.turn.prompt || "") !== ""
    readonly property Item split: splitAction
    property bool copied: false
    signal copyAnswer(string text)
    signal copyCode(string text)
    signal regenerate()
    signal regenerateMenu()
    signal stop()
    signal edit(string prompt)
    signal go(int page)
    signal link(string url)
    signal fixIt()
    spacing: Math.round(10 * root.s)

    function lit(key) { return root.ring && root.last && root.cursor === key; }
    function copyNow() {
        if (root.writing || String(root.turn.text || "") === "") return;
        root.copyAnswer(String(root.turn.text));
        root.copied = true;
        settle.restart();
    }
    Timer {
        id: settle
        interval: 1600
        onTriggered: root.copied = false
    }

    // the question, at the right as the person's own words
    Item {
        visible: root.question
        width: root.width
        height: ask.height
        Shape {
            id: ask
            anchors.right: parent.right
            width: Math.min(root.width * 0.86, askText.implicitWidth + Math.round(28 * root.s))
            height: askText.implicitHeight + Math.round(18 * root.s)
            cutSize: Look.cutUser
            fill: Look.userFill
            strokeColor: Look.userStroke
            strokeWidth: Qt.colorEqual(Look.userStroke, "transparent") ? 0 : 1
            Text {
                id: askText
                x: Math.round(14 * root.s)
                y: Math.round(9 * root.s)
                width: Math.min(implicitWidth, root.width * 0.86 - Math.round(28 * root.s))
                text: String(root.turn.prompt || root.turn.title || "")
                wrapMode: Text.Wrap
                color: Look.userInk
                font.family: Look.sans
                font.pixelSize: Math.round(14 * root.s)
                lineHeightMode: Text.FixedHeight
                lineHeight: Math.round(21 * root.s)
                renderType: Text.NativeRendering
                Accessible.role: Accessible.StaticText
                Accessible.name: I18n.tr("You asked: %1").arg(text)
            }
        }
    }

    AnswerText {
        width: root.width
        visible: String(root.turn.text || "") !== "" || root.writing
        text: String(root.turn.text || "")
        caret: root.writing && !root.waiting
        onLink: url => root.link(url)
        onCopyCode: text => root.copyCode(text)
    }

    // what went wrong, and the one thing that fixes it
    Shape {
        visible: root.failed
        width: root.width
        height: errorCol.implicitHeight + Math.round(24 * root.s)
        cutSize: Look.cutRow
        fill: Lithic.alpha(Lithic.jasper, 0.08)
        strokeColor: Lithic.alpha(Lithic.jasper, 0.45)
        strokeWidth: 1
        Column {
            id: errorCol
            x: Math.round(14 * root.s)
            y: Math.round(12 * root.s)
            width: parent.width - Math.round(28 * root.s)
            spacing: Math.round(10 * root.s)
            Row {
                width: parent.width
                spacing: Math.round(9 * root.s)
                Symbol { id: errGlyph; name: "error"; size: 18; ink: Lithic.jasper; chosen: Look.fillChosen }
                Text2 {
                    width: parent.width - errGlyph.width - parent.spacing
                    text: String(root.turn.error || "") || I18n.tr("Oni could not answer.")
                    px: 13
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
            Chip {
                visible: root.last && String(root.turn.fix || "") !== ""
                text: String(root.turn.fix || "")
                trailing: "arrow_forward"
                tier: "line"
                px: 12
                onClicked: root.fixIt()
            }
        }
    }

    // who wrote it, in full (it wraps, never cut), and what to do with it;
    // a name too long to sit beside the buttons takes its own line over them
    Item {
        id: meta
        width: root.width
        readonly property real line: Math.round(30 * root.s)
        readonly property bool stacked: oneLine.implicitWidth + Math.round(27 * root.s) > meta.width - tools.width - Math.round(10 * root.s)
        height: meta.stacked ? Math.max(meta.line, byline.implicitHeight + Math.round(6 * root.s)) + meta.line
            : Math.max(meta.line, byline.implicitHeight + Math.round(6 * root.s))
        Text2 {
            id: oneLine
            visible: false
            text: byline.text
            textFormat: Text.StyledText
            px: 12
        }
        Row {
            id: who
            y: meta.stacked ? (Math.max(meta.line, byline.implicitHeight + Math.round(6 * root.s)) - height) / 2 : (meta.height - height) / 2
            width: meta.stacked ? parent.width : parent.width - tools.width - Math.round(10 * root.s)
            spacing: Math.round(7 * root.s)
            // the seal turns only before the first word
            Working {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.writing
                active: root.writing && String(root.turn.text || "") === "" && !root.waiting
                size: Math.round(15 * root.s)
            }
            Avatar {
                id: mark
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.writing
                readonly property string name: String(root.turn.model || "")
                oni: mark.name === "" || mark.name === "Auto" || mark.name === "Oni"
                letter: mark.name.charAt(0).toUpperCase()
                tint: [Lithic.lapis, Lithic.amber, Lithic.jasper, Lithic.jade][(mark.name.charCodeAt(0) || 0) % 4]
                box: 20
            }
            Text2 {
                id: byline
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(27 * root.s)
                px: 12
                color: Lithic.fg3
                wrapMode: Text.WordWrap
                elide: Text.ElideNone
                textFormat: Text.StyledText
                readonly property string modelName: String(root.turn.model || "")
                readonly property string providerName: String(root.turn.provider || "")
                readonly property string who: byline.modelName === "" ? ""
                    : "<b>" + Answer.escape(byline.modelName) + "</b>" + (byline.providerName !== "" && byline.providerName !== byline.modelName ? " · " + Answer.escape(byline.providerName) : "")
                text: {
                    if (root.writing && root.waiting) return byline.who ? I18n.tr("Waiting for you · %1").arg(byline.who) : I18n.tr("Waiting for you");
                    if (root.writing) return byline.who ? I18n.tr("Writing · %1").arg(byline.who) : I18n.tr("Writing…");
                    if (root.turn.state === "cancelled") return byline.who ? I18n.tr("Stopped · %1").arg(byline.who) : I18n.tr("Stopped");
                    return byline.who;
                }
            }
        }
        Row {
            id: tools
            anchors.right: parent.right
            y: meta.stacked ? meta.height - meta.line + (meta.line - height) / 2 : (meta.height - height) / 2
            spacing: Math.round(2 * root.s)
            IconButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.writing && String(root.turn.text || "") !== ""
                box: 30; glyphSize: 17
                glyph: root.copied ? "check" : "content_copy"
                inkOverride: root.copied ? Look.doneInk : "transparent"
                label: root.copied ? I18n.tr("Copied") : I18n.tr("Copy this answer")
                lit: root.lit("acopy")
                focusShown: root.lit("acopy")
                onClicked: root.copyNow()
            }
            Pager {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.last && Number(root.turn.alts || 1) > 1
                page: Number(root.turn.alt || 0)
                pages: Number(root.turn.alts || 1)
                live: !root.writing
                ring: root.ring && root.last
                cursor: root.cursor
                onGo: index => {
                    const list = root.turn.pages || [];
                    if (index >= 0 && index < list.length) root.go(list[index]);
                }
            }
            IconButton {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.editable
                box: 30; glyphSize: 17
                glyph: "edit"
                label: I18n.tr("Edit the question and send it again")
                lit: root.lit("edit")
                focusShown: root.lit("edit")
                onClicked: root.edit(String(root.turn.prompt))
            }
            Item { visible: root.last; width: Math.round(4 * root.s); height: 1 }
            SplitAction {
                id: splitAction
                anchors.verticalCenter: parent.verticalCenter
                visible: root.last
                streaming: root.writing
                failed: root.failed
                escHint: root.escHint
                ring: root.ring && root.last
                cursor: root.cursor === "regen" ? "main" : root.cursor === "regen:menu" ? "menu" : ""
                onMain: root.writing ? root.stop() : root.regenerate()
                onMenu: root.regenerateMenu()
            }
        }
    }
}
