pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// The floating answer. It grows out of the composer (or the menu row, or the
// pill) and is a view of one thread: the prompt as its title, the quote it
// answers, the streamed answer, who wrote it, and what to do with it. The
// header drags; the corner resizes (the host remembers the size, never the
// place); pin keeps it open on clicks elsewhere.
Bubble {
    id: root
    property string title: ""
    property string quote: ""
    property string source: ""
    property bool quoteOpen: false
    property string text: ""
    property string phase: "writing"      // writing | done | error | cancelled
    property string error: ""
    property string fix: ""
    property bool write: false            // Replace and Insert can write back
    property bool pinned: false
    property int page: 0
    property int pages: 1
    property string model: ""
    property string provider: ""
    property var approval: null
    property string approvalError: ""
    property bool listening: false
    property bool ring: false
    property string cursor: ""
    property bool stopGuard: false        // set by the host for 1 s after Esc stopped a run
    property real maxBody: 100000         // the room the host leaves the answer
    property bool fit: true               // the reader has not resized it
    property real fixedHeight: 0
    property alias follow: followUp
    readonly property bool writing: root.phase === "writing"
    readonly property bool failed: root.phase === "error"
    signal close()
    signal pinToggle()
    signal stop()
    signal regenerate()
    signal regenerateMenu()
    signal go(int index)
    signal primary()
    signal insert()
    signal copy()
    signal speak()
    signal continueRyoni()
    signal followup(string text)
    signal mic()
    signal fixIt()
    signal answered(string id, string verdict)
    signal link(string url)
    signal dragBy(real dx, real dy)
    signal dragDone()
    signal resizeBy(real dx, real dy)
    signal resizeDone()

    readonly property real pad: Math.round(16 * root.s)
    readonly property real headH: Math.round(50 * root.s)
    readonly property real bodyTop: (quoteBlock.visible ? quoteBlock.y + quoteBlock.height : root.headH) + Math.round(12 * root.s)
    // the height that shows the whole answer, before any cap
    readonly property real naturalHeight: root.bodyTop + bodyCol.height + Math.round(12 * root.s) + foot.height + Math.round(14 * root.s)
    width: Math.round(460 * root.s)
    height: root.fit ? Math.max(Math.round(300 * root.s), Math.min(root.naturalHeight, root.maxBody)) : root.fixedHeight

    readonly property var order: {
        const out = ["pin", "close"];
        if (quoteBlock.visible) out.push("quote");
        if (root.pages > 1 && !root.writing) out.push("prev", "next");
        out.push("regen");
        if (!root.writing) out.push("regen:menu");
        if (!root.writing) {
            out.push("primary");
            if (root.write) out.push("insert", "copy");
            out.push("speak");
        }
        out.push("continue", "@follow", "@mic");
        if (followUp.hasText) out.push("@send");
        return out;
    }
    // an approval holds Tab and Enter while it shows, so only its ring draws
    readonly property bool ringShown: root.ring && !root.approval
    function lit(key) { return root.ringShown && root.cursor === key; }
    function setCursor(key) {
        root.cursor = key;
        if (key === "@follow") followUp.input.forceActiveFocus();
        else keys.forceActiveFocus();
    }
    function step(by) {
        const list = root.order;
        let i = list.indexOf(root.cursor);
        i = i < 0 ? (by > 0 ? 0 : list.length - 1) : (i + by + list.length) % list.length;
        root.ring = true;
        root.setCursor(list[i]);
    }
    function activate(key) {
        switch (key) {
        case "pin": root.pinToggle(); break;
        case "close": root.close(); break;
        case "quote": root.quoteOpen = !root.quoteOpen; break;
        case "prev": root.go(root.page - 1); break;
        case "next": root.go(root.page + 1); break;
        case "regen": if (root.writing) root.stop(); else root.regenerate(); break;
        case "regen:menu": root.regenerateMenu(); break;
        case "primary": root.primary(); break;
        case "insert": root.insert(); break;
        case "copy": root.copy(); break;
        case "speak": root.speak(); break;
        case "continue": root.continueRyoni(); break;
        case "@mic": root.mic(); break;
        case "@send": followUp.submit(); break;
        case "@follow": followUp.input.forceActiveFocus(); break;
        }
    }
    // the window's keys; true when one was taken
    function key(event) {
        const k = event.key;
        const ctrl = (event.modifiers & Qt.ControlModifier) !== 0;
        const shift = (event.modifiers & Qt.ShiftModifier) !== 0;
        const alt = (event.modifiers & Qt.AltModifier) !== 0;
        if (root.approval && approvalInset.key(event)) return true;
        if (k === Qt.Key_Escape) {
            if (root.writing) root.stop();
            else if (!root.stopGuard) root.close();
            return true;
        }
        if (k === Qt.Key_Tab) { root.step(1); return true; }
        if (k === Qt.Key_Backtab) { root.step(-1); return true; }
        if (ctrl && shift && (k === Qt.Key_Return || k === Qt.Key_Enter)) { root.continueRyoni(); return true; }
        if (ctrl && (k === Qt.Key_Return || k === Qt.Key_Enter)) { if (root.write && !root.writing) root.insert(); return true; }
        if (ctrl && shift && k === Qt.Key_P) { root.pinToggle(); return true; }
        if (ctrl && k === Qt.Key_R) { if (!root.writing) root.regenerate(); return true; }
        if (ctrl && k === Qt.Key_L || (!ctrl && !alt && k === Qt.Key_Slash)) { root.ring = event.text.length > 0 || ctrl; root.setCursor("@follow"); return true; }
        if (ctrl && k === Qt.Key_C) { if (!root.writing) root.copy(); return true; }
        if (alt && k === Qt.Key_Left) { if (!root.writing && root.page > 0) root.go(root.page - 1); return true; }
        if (alt && k === Qt.Key_Right) { if (!root.writing && root.page < root.pages - 1) root.go(root.page + 1); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) {
            if (root.cursor !== "" && root.ring) root.activate(root.cursor);
            else if (!root.writing && k !== Qt.Key_Space) root.primary();
            return true;
        }
        if (k === Qt.Key_Down || k === Qt.Key_PageDown) { body.flick(k === Qt.Key_Down ? 40 : body.height * 0.9); return true; }
        if (k === Qt.Key_Up || k === Qt.Key_PageUp) { body.flick(k === Qt.Key_Up ? -40 : -body.height * 0.9); return true; }
        return false;
    }
    // while it writes it holds Stop; on done the primary
    onWritingChanged: if (root.cursor === "" || root.cursor === "regen" || root.cursor === "primary") root.cursor = root.writing ? "regen" : "primary"

    // holds the keyboard when no field does; its keys rise to the window's
    Item { id: keys }
    Keys.onPressed: event => event.accepted = root.key(event)

    // header: the drag handle
    Item {
        id: head
        width: parent.width
        height: root.headH
        MouseArea {
            anchors.fill: parent
            property point from
            cursorShape: pressed ? Qt.SizeAllCursor : Qt.ArrowCursor
            onPressed: mouse => from = mapToGlobal(mouse.x, mouse.y)
            onPositionChanged: mouse => {
                if (!pressed) return;
                const g = mapToGlobal(mouse.x, mouse.y);
                root.dragBy(g.x - from.x, g.y - from.y);
                from = g;
            }
            onReleased: root.dragDone()
        }
        OniMark { x: root.pad; anchors.verticalCenter: parent.verticalCenter; size: Math.round(18 * root.s) }
        Text2 {
            x: root.pad + Math.round(28 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - x - headButtons.width - Math.round(18 * root.s)
            text: root.title.replace(/\s+/g, " ")
            px: 15
            w: Font.DemiBold
            Accessible.role: Accessible.Heading
        }
        Row {
            id: headButtons
            anchors.right: parent.right
            anchors.rightMargin: Math.round(10 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(2 * root.s)
            IconButton {
                box: 30
                glyph: "keep"
                glyphSize: 17
                label: root.pinned ? I18n.tr("Unpin") : I18n.tr("Pin: keep it open")
                chosen: root.pinned
                plate: false
                bounce: true
                inkOverride: root.pinned ? Look.pinInk : (hovered ? Lithic.fg : Lithic.fg3)
                lit: root.lit("pin")
                focusShown: root.lit("pin")
                onClicked: root.pinToggle()
            }
            IconButton {
                box: 30
                glyph: "close"
                glyphSize: 18
                label: I18n.tr("Close")
                lit: root.lit("close")
                focusShown: root.lit("close")
                onClicked: root.close()
            }
        }
    }
    QuoteBlock {
        id: quoteBlock
        visible: root.quote.length > 0
        x: root.pad
        y: root.headH
        width: parent.width - 2 * root.pad
        text: root.quote
        source: root.source
        expanded: root.quoteOpen
        focusShown: root.lit("quote")
        onToggled: root.quoteOpen = !root.quoteOpen
    }
    // the answer
    Flickable {
        id: body
        x: root.pad
        y: root.bodyTop
        width: parent.width - 2 * root.pad + Math.round(8 * root.s)
        height: Math.max(0, foot.y - y - Math.round(4 * root.s))
        contentWidth: width
        contentHeight: bodyCol.height
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        // while it writes the answer follows its tail, until the reader scrolls
        // up; coming back to the end follows again
        property bool following: true
        readonly property real end: Math.max(0, contentHeight - height)
        function flick(by) {
            contentY = Math.max(0, Math.min(end, contentY + by));
            following = contentY >= end - 1;
        }
        onMovementEnded: following = contentY >= end - 1
        onEndChanged: if (following) contentY = end
        WheelHandler {
            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
            onWheel: event => body.flick(-event.angleDelta.y / 2)
        }
        Column {
            id: bodyCol
            width: body.width - Math.round(8 * root.s)
            spacing: Math.round(10 * root.s)
            AnswerText {
                width: parent.width
                visible: root.text.length > 0 || root.writing
                text: root.text
                caret: root.writing && !root.approval
                onLink: url => root.link(url)
            }
            // what went wrong, and the one thing that fixes it
            Shape {
                visible: root.failed
                width: parent.width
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
                            text: root.error || I18n.tr("Oni could not answer.")
                            px: 13
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                    Chip {
                        visible: root.fix.length > 0
                        text: root.fix
                        trailing: "arrow_forward"
                        tier: "line"
                        px: 12
                        onClicked: root.fixIt()
                    }
                }
            }
            ApprovalInset {
                id: approvalInset
                visible: root.approval !== null
                width: parent.width
                approval: root.approval
                error: root.approvalError
                onAnswered: (id, verdict) => root.answered(id, verdict)
            }
        }
    }
    // scroll cue: a thin thumb and a fade where the answer goes on
    Rectangle {
        visible: body.contentHeight > body.height + 1
        x: root.width - root.pad + Math.round(4 * root.s)
        y: body.y + body.visibleArea.yPosition * body.height
        width: Math.round(3 * root.s)
        height: body.visibleArea.heightRatio * body.height
        color: Lithic.alpha(Lithic.fg, 0.25)
        radius: Look.lithic ? 0 : width / 2
    }
    Rectangle {
        visible: body.contentY > 1
        x: body.x
        y: body.y
        width: body.width - Math.round(8 * root.s)
        height: Math.round(22 * root.s)
        gradient: Gradient {
            GradientStop { position: 0; color: Look.bubble }
            GradientStop { position: 1; color: Lithic.alpha(Look.bubble, 0) }
        }
    }
    Rectangle {
        visible: body.contentY < body.end - 1
        x: body.x
        y: body.y + body.height - height
        width: body.width - Math.round(8 * root.s)
        height: Math.round(26 * root.s)
        gradient: Gradient {
            GradientStop { position: 0; color: Lithic.alpha(Look.bubble, 0) }
            GradientStop { position: 1; color: Look.bubble }
        }
    }
    // foot: byline, actions, follow-up
    Column {
        id: foot
        x: root.pad
        width: parent.width - 2 * root.pad
        y: parent.height - height - Math.round(14 * root.s)
        spacing: 0
        Item {
            width: parent.width
            height: Math.round(34 * root.s)
            Row {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - tools.width - Math.round(8 * root.s)
                spacing: Math.round(7 * root.s)
                // the seal turns only before the first word
                Working {
                    id: seal
                    anchors.verticalCenter: parent.verticalCenter
                    visible: root.writing
                    active: root.writing && root.text.length === 0 && !root.approval
                    size: Math.round(15 * root.s)
                }
                Avatar { anchors.verticalCenter: parent.verticalCenter; visible: !root.writing; oni: true; box: 18 }
                Text2 {
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - Math.round(25 * root.s)
                    px: 12
                    color: Lithic.fg3
                    text: {
                        const who = [root.provider, root.model].filter(t => t.length > 0).join(" · ");
                        if (root.writing && root.approval) return who ? I18n.tr("Waiting for you · %1").arg(who) : I18n.tr("Waiting for you");
                        if (root.writing) return who ? I18n.tr("Writing · %1").arg(who) : I18n.tr("Writing…");
                        if (root.phase === "cancelled") return I18n.tr("Stopped");
                        return who ? I18n.tr("By %1").arg(who) : "";
                    }
                }
            }
            Row {
                id: tools
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)
                Pager {
                    anchors.verticalCenter: parent.verticalCenter
                    page: root.page
                    pages: root.pages
                    live: !root.writing
                    ring: root.ringShown
                    cursor: root.cursor
                    onGo: index => root.go(index)
                }
                SplitAction {
                    id: split
                    anchors.verticalCenter: parent.verticalCenter
                    streaming: root.writing
                    failed: root.failed
                    escHint: !root.approval
                    ring: root.ringShown
                    cursor: root.cursor === "regen" ? "main" : root.cursor === "regen:menu" ? "menu" : ""
                    onMain: root.writing ? root.stop() : root.regenerate()
                    onMenu: root.regenerateMenu()
                }
            }
        }
        Item { width: parent.width; height: Math.round(8 * root.s) }
        Item {
            width: parent.width
            height: Math.round(34 * root.s)
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * root.s)
                // the primary keeps its place while it writes and turns accent
                // on done, a colour change only, so nothing jumps
                Chip {
                    text: root.write ? I18n.tr("Replace") : I18n.tr("Copy")
                    glyph: root.write ? "" : "content_copy"
                    keyHint: "Enter"
                    tier: root.writing || root.failed ? "line" : "accent"
                    enabled: !root.writing && !root.failed
                    lit: root.lit("primary")
                    focusShown: root.lit("primary")
                    onClicked: root.primary()
                }
                Chip {
                    visible: root.write
                    text: I18n.tr("Insert below")
                    tier: "line"
                    enabled: !root.writing && !root.failed
                    lit: root.lit("insert")
                    focusShown: root.lit("insert")
                    onClicked: root.insert()
                }
                IconButton {
                    visible: root.write
                    glyph: "content_copy"
                    glyphSize: 17
                    label: I18n.tr("Copy")
                    enabled: !root.writing && !root.failed
                    lit: root.lit("copy")
                    focusShown: root.lit("copy")
                    onClicked: root.copy()
                }
                IconButton {
                    glyph: "volume_up"
                    glyphSize: 18
                    label: I18n.tr("Read aloud")
                    enabled: !root.writing && !root.failed
                    lit: root.lit("speak")
                    focusShown: root.lit("speak")
                    onClicked: root.speak()
                }
            }
            Chip {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Continue in Ryoni")
                trailing: "open_in_new"
                tier: "quiet"
                px: 12
                lit: root.lit("continue")
                focusShown: root.lit("continue")
                onClicked: root.continueRyoni()
            }
        }
        Item { width: parent.width; height: Math.round(10 * root.s) }
        FollowUp {
            id: followUp
            width: parent.width
            listening: root.listening
            ring: root.ringShown
            cursor: root.cursor
            onSend: text => root.followup(text)
            onMic: root.mic()
        }
    }
    ResizeGrip {
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: Math.round((Look.lithic ? 2 : 3) * root.s)
        onMoved: (dx, dy) => root.resizeBy(dx, dy)
        onReleased: root.resizeDone()
    }
}
