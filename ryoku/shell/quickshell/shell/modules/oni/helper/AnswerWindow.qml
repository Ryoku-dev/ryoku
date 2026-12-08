pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "look"

// The floating answer. It grows out of the composer (or the menu row, or the
// pill) and holds one thread: Oni's mark and the subject over it, the quote
// it answers, then each turn (the question, the answer, who wrote it), and at
// its foot a deck a step off the page: what to do with the answer and the
// next question. The header drags; the corner resizes (the host remembers the
// size, never the place); pin keeps it open on clicks elsewhere.
Bubble {
    id: root
    property string title: ""
    property string quote: ""
    property string source: ""
    property bool quoteOpen: false
    // [Thread.turns rows]: the last one is the one the deck and the keys act on
    property var turns: []
    property string phase: "writing"      // the last turn: writing | done | error | cancelled
    property bool write: false            // Replace and Insert can write back
    property bool pinned: false
    property var approval: null
    property string approvalError: ""
    property bool listening: false
    property bool ring: false
    property string cursor: ""
    property bool editing: false
    property bool stopGuard: false        // set by the host for 1 s after Esc stopped a run
    property real maxBody: 100000         // the room the host leaves the answer
    property bool fit: true               // the reader has not resized it
    property real fixedHeight: 0
    property alias follow: followUp
    readonly property bool writing: root.phase === "writing"
    readonly property bool failed: root.phase === "error"
    readonly property var lastTurn: root.turns.length ? root.turns[root.turns.length - 1] : ({})
    readonly property bool hasAnswer: !root.writing && !root.failed && String(root.lastTurn.text || "") !== ""
    signal close()
    signal pinToggle()
    signal stop()
    signal regenerate()
    signal regenerateMenu()
    signal go(int page)
    signal primary()
    signal insert()
    signal copyText(string text)
    signal speak()
    signal continueRyoni()
    signal followup(string text, bool edit)
    signal mic()
    signal fixIt()
    signal answered(string id, string verdict)
    signal link(string url)
    signal dragBy(real dx, real dy)
    signal dragDone()
    signal resizeBy(real dx, real dy)
    signal resizeDone()

    readonly property real pad: Math.round(16 * root.s)
    readonly property real headH: Math.round(54 * root.s)
    readonly property real deckGap: Math.round(10 * root.s)
    readonly property real bodyTop: (quoteBlock.visible ? quoteBlock.y + quoteBlock.height : root.headH) + Math.round(12 * root.s)
    // the height that shows the whole thread, before any cap
    readonly property real naturalHeight: root.bodyTop + bodyCol.height + Math.round(14 * root.s) + deck.height + root.deckGap
    width: Math.round(460 * root.s)
    height: root.fit ? Math.max(Math.round(300 * root.s), Math.min(root.naturalHeight, root.maxBody)) : root.fixedHeight

    readonly property var order: {
        const out = ["pin", "close"];
        if (quoteBlock.visible) out.push("quote");
        if (root.writing) {
            out.push("regen");
        } else {
            if (String(root.lastTurn.text || "") !== "") out.push("acopy");
            if (Number(root.lastTurn.alts || 1) > 1) out.push("prev", "next");
            if (String(root.lastTurn.prompt || "") !== "") out.push("edit");
            out.push("regen", "regen:menu");
            out.push("primary");
            if (root.write) out.push("insert");
            out.push("speak");
        }
        out.push("continue", "@follow", "@mic");
        if (followUp.hasText || followUp.stops) out.push("@send");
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
    function lastItem() { return turnList.count ? turnList.itemAt(turnList.count - 1) : null; }
    // the last turn's pages, by the pager's place
    function goAlt(by) {
        const t = root.lastTurn;
        const list = t.pages || [];
        const i = Number(t.alt || 0) + by;
        if (!root.writing && i >= 0 && i < list.length) root.go(list[i]);
    }
    // Regenerate's ▾, in the window's coordinates, for the list it opens
    function regenRect() {
        const it = root.lastItem();
        if (!it || !it.split || !it.split.visible) return Qt.rect(0, root.height - Math.round(110 * root.s), root.width - root.pad, Math.round(30 * root.s));
        const p = it.split.mapToItem(root, 0, 0);
        return Qt.rect(p.x, p.y, it.split.width, it.split.height);
    }
    function startEdit(prompt) {
        root.editing = true;
        followUp.text = prompt;
        root.ring = false;
        root.cursor = "@follow";
        followUp.input.forceActiveFocus();
        followUp.input.cursorPosition = followUp.text.length;
    }
    function stopEdit() {
        root.editing = false;
        followUp.text = "";
    }
    function activate(key) {
        switch (key) {
        case "pin": root.pinToggle(); break;
        case "close": root.close(); break;
        case "quote": root.quoteOpen = !root.quoteOpen; break;
        case "acopy": { const it = root.lastItem(); if (it) it.copyNow(); break; }
        case "prev": root.goAlt(-1); break;
        case "next": root.goAlt(1); break;
        case "edit": root.startEdit(String(root.lastTurn.prompt || "")); break;
        case "regen": if (root.writing) root.stop(); else root.regenerate(); break;
        case "regen:menu": root.regenerateMenu(); break;
        case "primary": root.primary(); break;
        case "insert": root.insert(); break;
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
            if (root.editing) root.stopEdit();
            else if (root.writing) root.stop();
            else if (!root.stopGuard) root.close();
            return true;
        }
        if (k === Qt.Key_Tab) { root.step(1); return true; }
        if (k === Qt.Key_Backtab) { root.step(-1); return true; }
        if (ctrl && shift && (k === Qt.Key_Return || k === Qt.Key_Enter)) { root.continueRyoni(); return true; }
        if (ctrl && (k === Qt.Key_Return || k === Qt.Key_Enter)) { if (root.write && !root.writing) root.insert(); return true; }
        if (ctrl && shift && k === Qt.Key_P) { root.pinToggle(); return true; }
        if (ctrl && k === Qt.Key_R) { if (!root.writing) root.regenerate(); return true; }
        if (ctrl && k === Qt.Key_E) { if (!root.writing && String(root.lastTurn.prompt || "") !== "") root.startEdit(String(root.lastTurn.prompt)); return true; }
        if (ctrl && k === Qt.Key_L || (!ctrl && !alt && k === Qt.Key_Slash)) { root.ring = event.text.length > 0 || ctrl; root.setCursor("@follow"); return true; }
        if (ctrl && k === Qt.Key_C) { const it = root.lastItem(); if (it && !root.writing) it.copyNow(); return true; }
        if (alt && k === Qt.Key_Left) { root.goAlt(-1); return true; }
        if (alt && k === Qt.Key_Right) { root.goAlt(1); return true; }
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

    // header: Oni's mark and the subject; the drag handle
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
        OniBadge {
            id: badge
            x: root.pad
            anchors.verticalCenter: parent.verticalCenter
            box: 28
        }
        Text2 {
            x: badge.x + badge.width + Math.round(11 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: headButtons.x - x - Math.round(10 * root.s)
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
    // the thread
    Flickable {
        id: body
        x: root.pad
        y: root.bodyTop
        width: parent.width - 2 * root.pad + Math.round(8 * root.s)
        height: Math.max(0, deck.y - y - Math.round(10 * root.s))
        contentWidth: width
        contentHeight: bodyCol.height
        clip: true
        // Shape items ignore a scissor clip: a thread taller than the window
        // draws through a layer, so a code block or table scrolled away stays
        // inside; the layer lays the plane's own tone first (it is never left
        // uncleared, and the plane under it is that one flat tone)
        layer.enabled: body.contentHeight > body.height + 1
        boundsBehavior: Flickable.StopAtBounds
        Rectangle {
            parent: body
            anchors.fill: parent
            z: -1
            visible: body.layer.enabled
            // never fully opaque: an opaque rectangle alone in a layer is skipped
            color: Lithic.alpha(Look.bubble, 0.995)
        }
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
            spacing: Math.round(18 * root.s)
            // an integer model: a streamed delta updates the turns in place
            Repeater {
                id: turnList
                model: root.turns.length
                delegate: Turn {
                    required property int index
                    width: bodyCol.width
                    turn: index < root.turns.length ? root.turns[index] : ({})
                    question: root.turns.length > 1
                    waiting: root.approval !== null
                    escHint: !root.approval
                    ring: root.ringShown
                    cursor: root.cursor
                    onCopyAnswer: text => root.copyText(text)
                    onCopyCode: text => root.copyText(text)
                    onRegenerate: root.regenerate()
                    onRegenerateMenu: root.regenerateMenu()
                    onStop: root.stop()
                    onEdit: prompt => root.startEdit(prompt)
                    onGo: page => root.go(page)
                    onLink: url => root.link(url)
                    onFixIt: root.fixIt()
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
    // scroll cue: a thin thumb and a fade where the thread goes on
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
    // the deck: what to do with the answer, and the next question
    RectangularShadow {
        visible: Look.deckShadow !== null
        anchors.fill: deck
        offset.y: (Look.deckShadow ? Look.deckShadow.y : 0) * root.s
        blur: (Look.deckShadow ? Look.deckShadow.blur : 0) * root.s
        radius: Look.corner(Look.cutDeck * root.s, deck.width, deck.height)
        color: Qt.rgba(Lithic.scrim.r, Lithic.scrim.g, Lithic.scrim.b, Look.deckShadow ? Look.deckShadow.a : 0)
    }
    Shape {
        id: deck
        x: root.deckGap
        width: parent.width - 2 * root.deckGap
        height: deckCol.implicitHeight + Math.round(20 * root.s)
        y: parent.height - height - root.deckGap
        cutSize: Look.cutDeck
        fill: Look.deck
        strokeColor: Look.deckStroke
        strokeWidth: Qt.colorEqual(Look.deckStroke, "transparent") ? 0 : 1
        Column {
            id: deckCol
            x: Math.round(10 * root.s)
            y: Math.round(10 * root.s)
            width: parent.width - Math.round(20 * root.s)
            spacing: Math.round(10 * root.s)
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
                        tier: root.hasAnswer ? "accent" : "line"
                        enabled: root.hasAnswer
                        lit: root.lit("primary")
                        focusShown: root.lit("primary")
                        onClicked: root.primary()
                    }
                    Chip {
                        visible: root.write
                        text: I18n.tr("Insert below")
                        tier: "line"
                        enabled: root.hasAnswer
                        lit: root.lit("insert")
                        focusShown: root.lit("insert")
                        onClicked: root.insert()
                    }
                    IconButton {
                        glyph: "volume_up"
                        glyphSize: 18
                        label: I18n.tr("Read aloud")
                        enabled: root.hasAnswer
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
            FollowUp {
                id: followUp
                width: parent.width
                listening: root.listening
                writing: root.writing
                editing: root.editing
                ring: root.ringShown
                cursor: root.cursor
                onSend: text => {
                    const edit = root.editing;
                    root.editing = false;
                    root.followup(text, edit);
                }
                onStop: root.stop()
                onMic: root.mic()
                onCancelEdit: root.stopEdit()
            }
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
