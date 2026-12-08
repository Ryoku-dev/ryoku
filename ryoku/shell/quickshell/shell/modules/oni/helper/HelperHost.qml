pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "../approval/state"
import "placement.js" as Placement
import "languages.js" as Languages
import "thread.js" as Thread

// The one window Oni Helper draws in: a transparent overlay over the output
// that holds the anchor, taking the pointer only on its surfaces (the mask)
// and the keyboard only on demand. In it: the pill, one menu and the list
// beside it, the stage (composer, answer window, dictionary card, or the
// shrunk "writing…" pill, one at a time, morphing from what opened it), the
// read-aloud pill and a placard. It is built when something shows and goes
// once every fold has finished.
PanelWindow {
    id: win

    property var helper: null
    signal finished()

    readonly property var home: {
        const want = win.helper && win.helper.anchor && win.helper.anchor.output ? String(win.helper.anchor.output) : Wm.focusedOutput;
        const screens = Quickshell.screens;
        for (let i = 0; i < screens.length; i++)
            if (screens[i].name === want) return screens[i];
        return screens.length ? screens[0] : null;
    }
    readonly property real s: Tokens.uiScaleFor(win.home ? win.home.name : "")
    readonly property real wide: win.width
    readonly property real tall: win.height
    // a new window is a placeholder size until the compositor configures it to
    // the output; what it places from the anchor (the pill, a surface growing
    // out of it) waits for that
    readonly property bool sized: !!win.home && Math.abs(win.wide - win.home.width) < 1 && Math.abs(win.tall - win.home.height) < 1
    onSizedChanged: if (win.sized) win.sync()

    screen: win.home
    color: "transparent"
    anchors.top: true
    anchors.bottom: true
    anchors.left: true
    anchors.right: true
    exclusionMode: ExclusionMode.Ignore
    exclusiveZone: 0
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-oni-helper"
    // The keyboard. A surface you type in, or a menu, holds it while it shows,
    // and the whole output catches the pointer so a press elsewhere closes it
    // (one window that is both, the shape that keeps keys and click-away
    // working alike on every compositor). The pill alone never takes it; a
    // pinned window, the shrunk pill and the read-aloud pill take it only when
    // pressed, so the page keeps working around them.
    readonly property bool modal: win.menu !== "" || win.view === "composer" || win.view === "dict"
        || (win.view === "window" && !win.pinned) || (win.view === "" && win.pillUp && win.ring)
    readonly property bool loose: (win.view === "window" && win.pinned) || win.view === "shrunk" || win.reading
    WlrLayershell.keyboardFocus: win.modal ? WlrKeyboardFocus.Exclusive : win.loose ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
    function takeKeys() { Qt.callLater(win.focusSurface); }

    // ── what shows
    property string view: ""                 // pill | composer | window | dict | shrunk
    property string origin: "pill"           // what the stage came from: pill | composer | gesture | menu
    property bool pillUp: false
    property string menu: ""                 // more | close | lang | model | regen | actions | voices | dictLang
    property string menuOwner: ""
    property string sub: ""                  // a menu row whose list is open
    property bool reading: false
    property bool ring: false
    property bool pinned: false
    property bool fromGesture: false
    property int expectPage: -1              // the page a run just asked for, until the frame shows it
    property string pendingTitle: ""
    property string draftKey: ""
    property var context: ({ screen: false, region: false, copied: false, picture: false })

    readonly property var sel: win.helper ? win.helper.selection : ({})
    readonly property string selText: String(win.sel.text || "")
    readonly property bool hasSel: win.selText.length > 0
    readonly property var anchor: {
        const a = win.helper ? win.helper.anchor : null;
        if (a && a.kind !== "probe") return a;
        return { x: win.wide / 2, y: win.tall / 3, rect: null, kind: "pointer" };
    }

    // ── pins and the menu, from the daemon's actions
    function actionOf(id) {
        const list = win.helper ? win.helper.actions : [];
        for (let i = 0; i < list.length; i++)
            if (list[i].id === id) return list[i];
        return null;
    }
    function optionOf(a, o) { return !!(a && a.options && a.options.indexOf(o) >= 0); }
    // onid names an action's icon by what it does; the glyph is the design's
    // (a name the symbol font does not know would draw as its letters)
    readonly property var glyphs: ({
        translate: "translate", explain: "lightbulb", summarize: "summarize", answer: "help",
        code: "code", improve: "auto_fix_high", grammar: "spellcheck", shorter: "short_text",
        longer: "notes", reply: "reply", ask: "chat"
    })
    function glyphOf(a) { return win.glyphs[a && a.icon] || "bolt"; }
    readonly property var pinIds: {
        const p = win.helper && win.helper.frame.pins ? win.helper.frame.pins[win.helper.mode] : null;
        return p && p.length ? p : (win.helper && win.helper.mode === "write" ? ["improve", "grammar", "translate"] : ["translate", "explain", "summarize"]);
    }
    readonly property var pins: {
        const out = [];
        for (let i = 0; i < win.pinIds.length && out.length < 3; i++) {
            const a = win.actionOf(win.pinIds[i]);
            if (!a) continue;
            out.push({ id: a.id, glyph: win.glyphOf(a), title: a.title || a.id, list: win.optionOf(a, "language") ? "language" : "" });
        }
        return out;
    }
    readonly property string language: win.helper ? String(win.helper.languages[0] || "English") : "English"
    function toneTitle(t) {
        const names = { professional: I18n.tr("Professional"), casual: I18n.tr("Casual"), friendly: I18n.tr("Friendly"), confident: I18n.tr("Confident"), direct: I18n.tr("Direct") };
        return names[t] || t;
    }
    readonly property var menuRows: {
        const list = win.helper ? win.helper.actions : [];
        const pinned = win.pinIds;
        const row = a => ({
            key: a.id, glyph: win.glyphOf(a), text: a.title || a.id,
            value: win.optionOf(a, "language") ? win.language : win.optionOf(a, "tone") ? win.toneTitle(win.helper.tone) : "",
            sub: win.optionOf(a, "language") || win.optionOf(a, "tone"),
            pinnable: true, pinned: pinned.indexOf(a.id) >= 0
        });
        const top = [{ key: "@read", glyph: "volume_up", text: I18n.tr("Read aloud"), value: String(win.helper && win.helper.speak.voice || ""), sub: true, pinnable: false }];
        const reading = [], writing = [], saved = [];
        for (let i = 0; i < list.length; i++) {
            const a = list[i];
            if (a.id === "ask") continue;
            if (a.kind === "saved") saved.push(row(a));
            else if (a.id === "translate") top.push(row(a));
            else if (a.mode === "write") writing.push(row(a));
            else reading.push(row(a));
        }
        writing.push({ key: "@copy", glyph: "content_copy", text: I18n.tr("Copy"), pinnable: false });
        writing.push({ key: "@keep", glyph: "bookmark_add", text: I18n.tr("Keep in Ryoni"), pinnable: false });
        let out = top;
        if (reading.length) out = out.concat([{ key: "-" }], reading);
        out = out.concat([{ key: "-" }], writing);
        if (saved.length) out = out.concat([{ key: "-" }], saved);
        return out;
    }

    // ── the answer as the window shows it
    readonly property bool pending: win.expectPage >= 0
    readonly property var shown: win.pending ? null : (win.helper ? win.helper.page : null)
    readonly property string phase: win.pending ? "writing" : win.turns.length ? String(win.turns[win.turns.length - 1].state || "writing") : "done"
    readonly property bool writing: win.phase === "writing"
    readonly property bool approvalUp: win.helper !== null && win.helper.approval !== null
    // what a call just asked for, shown at once until the frame has it:
    // { kind: run | follow | edit | regen, prompt, title }
    property var pendingTurn: null
    readonly property var turns: win.helper ? Thread.turns(win.helper.pages, win.helper.pageIndex, win.pending ? win.pendingTurn : null) : []
    function expect(kind, prompt) {
        win.pendingTurn = { kind: kind, prompt: prompt || "", title: prompt || "" };
        win.expectPage = 1e9;
    }
    function settleCall(ok, value, error) {
        if (ok) {
            win.expectPage = Number(value && value.page !== undefined ? value.page : -1);
            win.settlePending();
        } else {
            win.expectPage = -1;
            if (error) win.note(String(error), false);
        }
    }
    Connections {
        target: win.helper
        function onPageIndexChanged() { win.settlePending(); }
        function onPagesChanged() { win.settlePending(); }
    }
    function settlePending() {
        if (win.expectPage >= 0 && win.helper.pages.length > win.expectPage && win.helper.pageIndex === win.expectPage)
            win.expectPage = -1;
    }

    // ── geometry
    readonly property real m: Placement.margin * win.s
    readonly property var pillAt: Placement.pill(win.anchor, pill.width, pill.height, win.wide, win.tall, win.s)
    readonly property rect pillRect: Qt.rect(win.pillAt.x, win.pillAt.y, pill.width, pill.height)

    // the stage: from (what opened it) to (where it settles), and how far along
    property rect stageFrom
    property bool fromPill: false            // the stage grew out of the pill (the pill hides as it goes)
    property real stageM: 0
    property string stageNext: ""            // after a fold: "" closes, else a view to show
    property real winX: 0
    property real winY: 0
    property real winW: Math.round(460 * win.s)
    property real winH: 0
    property bool fit: true
    property bool handled: false             // being dragged or resized: no easing
    property real readX: 0
    property real readY: 0

    readonly property real winCap: Math.min(Math.round(640 * win.s), win.tall * 0.68)
    readonly property real composerW: composerSize.width
    readonly property rect stageTo: {
        if (win.view === "composer") {
            const at = win.origin === "gesture"
                ? Placement.atPointer(win.anchor, composerSize.width, composerSize.height, win.wide, win.tall, win.s)
                : Placement.settle(win.stageFrom.x, win.stageFrom.y, composerSize.width, composerSize.height, win.wide, win.tall, win.s);
            return Qt.rect(at.x, at.y, composerSize.width, composerSize.height);
        }
        if (win.view === "window") return Qt.rect(win.winX, win.winY, win.winW, win.winH);
        if (win.view === "dict") return Qt.rect(win.winX, win.winY, dictSize.width, dictSize.height);
        if (win.view === "shrunk") return Qt.rect(win.winX, win.winY, shrunkSize.width, shrunkSize.height);
        return win.stageFrom;
    }
    // stand-ins that measure what a surface wants before it is shown
    Item { id: composerSize; visible: false; width: stageLoader.item && win.view === "composer" ? stageLoader.item.width : Math.round(440 * win.s); height: stageLoader.item && win.view === "composer" ? stageLoader.item.height : Math.round(94 * win.s) }
    Item { id: dictSize; visible: false; width: stageLoader.item && win.view === "dict" ? stageLoader.item.width : Math.round(380 * win.s); height: stageLoader.item && win.view === "dict" ? stageLoader.item.height : Math.round(200 * win.s) }
    Item { id: shrunkSize; visible: false; width: stageLoader.item && win.view === "shrunk" ? stageLoader.item.width : Math.round(120 * win.s); height: Math.round(36 * win.s) }

    // the window's height follows its answer (when the reader has not sized
    // it), and its bottom edge moves, not its top
    readonly property real winWant: {
        if (win.view !== "window" || !stageLoader.item) return win.winH;
        if (!win.fit) return Math.min(win.helper.winHeight, win.tall - 2 * win.m);
        return Math.max(Math.round(300 * win.s), Math.min(stageLoader.item.naturalHeight, win.winCap));
    }
    onWinWantChanged: {
        if (win.view !== "window" || win.handled) return;
        win.ease("winH", win.winWant);
        win.ease("winY", Placement.keepInside(win.winY, win.winWant, win.tall, win.s));
    }
    // a size or a place that changes in place: the design's ease for a size,
    // a spring for a place; nothing while it is held, mid-morph or still
    function ease(prop, value) {
        const spring = prop === "winH" ? hSpring : prop === "winY" ? ySpring : xSpring;
        if (Look.still || win.handled || win.stageM < 1) {
            spring.stop();
            if (prop === "winH") hEase.stop();
            win[prop] = value;
            return;
        }
        if (win[prop] === value) return;
        if (prop === "winH" && !Look.sizeSprings) {
            hEase.stop();
            hEase.to = value;
            hEase.start();
            return;
        }
        spring.to = value;
        spring.restart();
    }
    SpringAnimation { id: hSpring; target: win; property: "winH"; spring: Look.springDefault.spring; damping: Look.springDefault.damping; epsilon: 0.25 }
    SpringAnimation { id: ySpring; target: win; property: "winY"; spring: Look.springDefault.spring; damping: Look.springDefault.damping; epsilon: 0.25 }
    SpringAnimation { id: xSpring; target: win; property: "winX"; spring: Look.springDefault.spring; damping: Look.springDefault.damping; epsilon: 0.25 }
    NumberAnimation { id: hEase; target: win; property: "winH"; duration: Look.dur(Look.sizeMs); easing.type: Easing.BezierSpline; easing.bezierCurve: Look.sizeCurve }

    // ── motion: one value per moving part, each eased by its design
    property real pillT: 0                   // the pill's arrival 0..1
    property bool pillLeaving: false
    property real menuR: 0
    property real menuBend: 1
    property real subR: 0
    property real subBend: 1

    NumberAnimation {
        id: pillIn
        target: win; property: "pillT"; to: 1
        duration: Look.dur(Look.pillInMs)
        easing.type: Easing.BezierSpline; easing.bezierCurve: Look.pillInCurve
    }
    SpringAnimation {
        id: pillSpring
        target: win; property: "pillT"; to: 1
        spring: Look.springFast.spring; damping: Look.springFast.damping; epsilon: Look.springFast.epsilon
    }
    NumberAnimation {
        id: pillOut
        target: win; property: "pillT"; to: 0
        duration: Look.dur(Look.pillOutMs)
        easing.type: Easing.BezierSpline; easing.bezierCurve: Look.pillOutCurve
        onFinished: {
            win.pillUp = false;
            win.pillLeaving = false;
            win.checkDone();
        }
    }
    function showPill() {
        pillOut.stop();
        win.pillLeaving = false;
        if (!win.pillUp) win.pillT = 0;
        win.pillUp = true;
        if (Look.still) { win.pillT = 1; return; }
        if (Look.pillSprings) pillSpring.restart(); else pillIn.restart();
    }
    function hidePill() {
        if (!win.pillUp || win.pillLeaving) return;
        pillIn.stop();
        pillSpring.stop();
        win.pillLeaving = true;
        if (Look.still) { win.pillT = 0; pillOut.finished(); return; }
        pillOut.restart();
    }

    NumberAnimation {
        id: menuAnim
        target: win; property: "menuR"
        property string after: ""
        onFinished: {
            if (win.menuR <= 0) {
                win.menu = "";
                win.menuOwner = "";
                win.sub = "";
                win.subR = 0;
                win.checkDone();
            }
        }
    }
    function openMenu(kind, owner) {
        if (win.menu === kind && win.menuOwner === owner && win.menuR > 0 && menuAnim.to === 1) {
            win.closeMenu();
            return;
        }
        win.closeSub(true);
        const fresh = win.menu !== kind || win.menuOwner !== owner;
        win.menu = kind;
        win.menuOwner = owner;
        if (fresh) win.menuR = 0;
        win.menuBend = Look.menuBends ? 1 : 0;
        menuAnim.stop();
        menuAnim.to = 1;
        menuAnim.duration = Look.dur(Look.menuOpenMs);
        menuAnim.easing.type = Easing.BezierSpline;
        menuAnim.easing.bezierCurve = Look.menuOpenCurve;
        if (Look.still) win.menuR = 1; else menuAnim.start();
        stage.forceActiveFocus();
    }
    function closeMenu() {
        if (win.menu === "") return;
        win.closeSub(true);
        win.menuBend = Look.menuBends ? -1 : 0;
        menuAnim.stop();
        menuAnim.to = 0;
        menuAnim.duration = Look.dur(Look.menuCloseMs * Math.max(0.3, win.menuR));
        menuAnim.easing.type = Easing.BezierSpline;
        menuAnim.easing.bezierCurve = Look.menuCloseCurve;
        if (Look.still || win.menuR <= 0) { win.menuR = 0; menuAnim.finished(); } else menuAnim.start();
        win.focusSurface();
    }
    NumberAnimation {
        id: subAnim
        target: win; property: "subR"
        onFinished: if (win.subR <= 0) win.sub = ""
    }
    function openSub(key) {
        if (win.sub === key) { win.closeSub(false); return; }
        win.sub = key;
        win.subR = 0;
        win.subBend = Look.menuBends ? 1 : 0;
        subAnim.stop();
        subAnim.to = 1;
        subAnim.duration = Look.dur(Look.subOpenMs);
        subAnim.easing.type = Easing.BezierSpline;
        subAnim.easing.bezierCurve = Look.menuOpenCurve;
        if (Look.still) win.subR = 1; else subAnim.start();
    }
    function closeSub(now) {
        if (win.sub === "") return;
        if (now || Look.still) { subAnim.stop(); win.subR = 0; win.sub = ""; return; }
        win.subBend = Look.menuBends ? -1 : 0;
        subAnim.stop();
        subAnim.to = 0;
        subAnim.duration = Look.dur(Look.subCloseMs);
        subAnim.easing.type = Easing.BezierSpline;
        subAnim.easing.bezierCurve = Look.menuCloseCurve;
        subAnim.start();
    }

    NumberAnimation {
        id: stageAnim
        target: win; property: "stageM"
        onFinished: {
            if (win.stageM > 0) {
                // what opened from the pill took its place
                if (win.fromPill) {
                    win.pillUp = false;
                    win.pillT = 0;
                }
                win.focusSurface();
                return;
            }
            const next = win.stageNext;
            win.stageNext = "";
            if (next === "pill") {
                win.view = "";
                if (!win.pillUp) win.showPill();
                win.focusSurface();
            } else {
                win.view = "";
                win.checkDone();
            }
        }
    }
    // the stage grows from `from` into `view`
    function unfold(view, from) {
        win.fromPill = win.pillUp && Math.abs(from.x - win.pillRect.x) < 0.5 && Math.abs(from.y - win.pillRect.y) < 0.5
            && Math.abs(from.width - win.pillRect.width) < 0.5;
        win.stageFrom = from;
        win.view = view;
        win.stageNext = "";
        win.stageM = 0;
        stageAnim.stop();
        stageAnim.to = 1;
        stageAnim.duration = Look.dur(Look.unfoldMs);
        stageAnim.easing.type = Easing.BezierSpline;
        stageAnim.easing.bezierCurve = Look.unfoldCurve;
        if (Look.still) { win.stageM = 1; stageAnim.finished(); } else stageAnim.start();
    }
    // the same timeline back to where it came from, even mid-unfold
    function fold(next) {
        if (win.view === "") return;
        win.closeMenu();
        // folding back into the pill: it shows again as the face reaches it
        if (next === "pill" && win.fromPill) {
            pillOut.stop();
            win.pillLeaving = false;
            win.pillUp = true;
            win.pillT = 1;
        }
        win.stageNext = next || "";
        stageAnim.stop();
        stageAnim.to = 0;
        stageAnim.duration = Look.dur(Look.foldMs * Math.max(0.35, win.stageM));
        stageAnim.easing.type = Easing.BezierSpline;
        stageAnim.easing.bezierCurve = Look.foldCurve;
        if (Look.still || win.stageM <= 0) { win.stageM = 0; stageAnim.finished(); } else stageAnim.start();
    }
    readonly property real eased: win.stageM
    // the pill hides as the surface it opened leaves it
    readonly property real pillShown: win.fromPill && (win.view === "composer" || win.view === "dict" || win.view === "window")
        ? Spatial.openerShown(win.stageM) : 1

    // ── everything gone: the window can go
    function checkDone() {
        Qt.callLater(() => {
            if (win.view === "" && !win.pillUp && win.menu === "" && !win.reading && !placard.opened && !stageAnim.running)
                win.finished();
        });
    }

    // ── the daemon asks for a surface
    property int seenSeq: -1
    function sync() {
        const h = win.helper;
        if (!h || !h.on || !win.sized) return;
        // the frame's own seq: frameChanged fires before the helper copies it
        const seq = Number(h.frame.seq || 0);
        const fresh = seq !== win.seenSeq;
        win.seenSeq = seq;
        const want = h.surface;
        if (fresh) {
            win.ring = h.frame.keyboard === true;
            win.expectPage = -1;
            win.fromGesture = false;
            if (want === "pill") {
                // a new selection: the pill; a pinned window stays
                if (win.view !== "" && !(win.view === "window" && win.pinned)) win.fold("");
                win.closeMenu();
                win.showPill();
                if (win.ring) { pill.cursor = "mark"; win.takeKeys(); stage.forceActiveFocus(); }
            } else if (want === "composer") {
                win.closeMenu();
                win.context = { screen: false, region: false, copied: false, picture: h.imagePath !== "" };
                win.fromGesture = !win.hasSel;
                win.origin = win.hasSel ? "pill" : "gesture";
                win.pillUp = false;
                const a = win.anchor;
                const from = win.hasSel ? win.pillRect : Qt.rect(a.x - 2, a.y, 4, 4);
                win.unfold("composer", from);
                win.takeKeys();
            } else if (want === "window") {
                win.closeMenu();
                win.openWindow(win.pillUp ? win.pillRect : Qt.rect(win.anchor.x, win.anchor.y, 4, 4), String(h.page ? h.page.title || "" : ""));
            } else if (want === "none") {
                win.daemonClosed();
            }
        } else if (want === "none" && win.view === "" && win.pillUp) {
            win.daemonClosed();
        }
    }
    // the selection went: the pill, its menus and an empty composer go; an
    // answer keeps its own rules
    function daemonClosed() {
        win.closeMenu();
        if (win.view === "composer" && stageLoader.item && !stageLoader.item.hasText) win.fold("");
        win.hidePill();
        if (win.reading && win.helper.speak.state !== "reading" && win.helper.speak.state !== "starting") win.reading = false;
        win.checkDone();
    }
    Connections {
        target: win.helper
        function onFrameChanged() { win.sync(); }
        function onSaidSeqChanged() { win.note(win.helper.said, win.helper.saidUndo); }
        function onHeard(target, text) {
            if (target === "composer" && win.view === "composer" && stageLoader.item) stageLoader.item.text = text;
            if (target === "follow" && win.view === "window" && stageLoader.item) stageLoader.item.follow.text = text;
        }
    }
    Component.onCompleted: {
        win.seenSeq = win.helper.doneSeq;
        win.sync();
        if (win.helper.said !== "") win.note(win.helper.said, win.helper.saidUndo);
    }

    // ── what the surfaces ask for
    function run(id, from, extra) {
        const a = win.actionOf(id);
        const args = Object.assign({ action: id }, extra || {});
        // the window's title is the action's name, not its id
        if (!args.title && a && a.title) args.title = String(a.title);
        if (win.optionOf(a, "language") && !args.language) args.language = win.language;
        if (win.optionOf(a, "tone") && !args.tone) args.tone = win.helper.tone;
        const picture = win.helper.imagePath !== "" && win.context.picture ? win.helper.imagePath : "";
        if (picture !== "") args.image = picture;
        const dict = id === "translate" && Languages.isWord(win.selText) && !args.prompt;
        win.pendingTurn = { kind: "run", prompt: args.prompt || "", title: args.prompt || args.title || id };
        win.expectPage = 1e9;
        win.helper.call("run", args, (ok, value, error) => {
            if (ok) {
                win.expectPage = Number(value && value.page !== undefined ? value.page : -1);
                win.settlePending();
            } else {
                win.expectPage = -1;
                if (picture !== "") win.helper.discard(picture);
                win.note(String(error || I18n.tr("Oni could not start the answer.")), false);
                win.fold(win.pillUp ? "pill" : "");
            }
        });
        // the daemon reads the picture once and deletes it: the next composer starts clean
        if (picture !== "") win.helper.imagePath = "";
        if (dict) win.openDict(from);
        else win.openWindow(from, args.prompt ? args.prompt : (a ? a.title : id));
    }
    function openWindow(from, title) {
        win.pendingTitle = title || "";
        win.closeMenu();
        win.fit = !(win.helper.winHeight > 0);
        win.winW = Math.max(Math.round(400 * win.s), win.helper.winWidth > 0 ? win.helper.winWidth : Math.round(460 * win.s));
        const h = win.fit ? Math.round(300 * win.s) : Math.min(win.helper.winHeight, win.tall - 2 * win.m);
        const at = Placement.grow(from.x, from.y, win.winW, h, win.wide, win.tall, win.anchor, win.s, 300);
        win.winX = at.x;
        win.winY = at.y;
        win.winH = at.h;
        win.unfold("window", from);
        win.takeKeys();
    }
    function openDict(from) {
        win.closeMenu();
        const at = Placement.grow(from.x, from.y, Math.round(380 * win.s), Math.round(300 * win.s), win.wide, win.tall, win.anchor, win.s, 200);
        win.winX = at.x;
        win.winY = at.y;
        win.unfold("dict", from);
        win.takeKeys();
    }
    function closeAll() {
        win.helper.call("dismiss");
        win.closeLocal();
    }
    // the surfaces go now, the daemon's state once the call answered
    function closeAfter(method, args) {
        win.helper.finish(method, args || {});
        win.closeLocal();
    }
    function closeLocal() {
        win.closeMenu();
        win.fold("");
        win.hidePill();
        win.reading = false;
        win.pinned = false;
        win.checkDone();
    }
    function closeWindow() {
        if (win.writing) win.helper.call("cancel");
        win.closeAll();
    }
    function shrink() {
        if (win.view !== "window") return;
        const r = Qt.rect(win.winX, win.winY, win.winW, win.winH);
        win.view = "shrunk";
        win.unfold("shrunk", r);
    }
    function regrow() {
        const r = win.stageTo;
        win.origin = "shrunk";
        win.unfold("window", r);
        win.takeKeys();
    }
    function speakText(text) {
        win.readX = win.pillAt.x;
        win.readY = win.pillAt.y;
        win.reading = true;
        win.helper.call("speak", { text: text });
    }
    function copy(text, close) {
        const args = text ? { text: text } : {};
        if (close) win.closeAfter("copy", args);
        else win.helper.call("copy", args);
    }
    function menuRow(key) {
        switch (key) {
        case "@read":
            win.closeMenu();
            win.hidePill();
            win.view = "";
            win.speakText(win.selText);
            return;
        case "@copy":
            win.copy(win.selText, true);
            return;
        case "@keep":
            win.closeAfter("keep");
            return;
        }
        win.run(key, win.menuOwner === "pill" ? win.pillRect : win.stageTo, {});
    }
    function pinToggle(key) {
        const on = win.pinIds.indexOf(key) < 0;
        win.helper.call("pin", { id: key, mode: win.helper.mode, on: on });
    }
    function pickLanguage(name) {
        win.helper.call("setLanguage", { language: name });
        const owner = win.menuOwner;
        win.closeMenu();
        if (owner === "dict") {
            win.run("translate", win.stageTo, { language: name });
        } else {
            win.run("translate", win.pillRect, { language: name });
        }
    }
    function pickTone(t) {
        win.helper.rememberTone(t);
        const key = win.sub;
        win.closeMenu();
        win.run(key, win.pillRect, { tone: t });
    }
    function pickModel(id) {
        const owner = win.menuOwner;
        const kind = win.menu;
        win.closeMenu();
        if (id === "@save") {
            const p = win.shown ? String(win.shown.prompt || win.shown.title || "") : "";
            if (p) win.helper.call("saveAction", { title: p.length > 40 ? p.slice(0, 39) + "…" : p, prompt: p, mode: "both" });
            return;
        }
        if (kind === "regen") {
            win.expect("regen", "");
            win.helper.call("regenerate", { model: id }, win.settleCall);
            return;
        }
        win.helper.call("setModel", { model: id });
        if (owner === "composer") win.focusSurface();
    }
    function sendQuestion(text) {
        win.helper.lastQuestion = text;
        const args = { action: "ask", prompt: text };
        if (win.context.copied) args.copied = true;
        if (win.context.screen) args.context = ["screen"];
        const drafts = Object.assign({}, win.helper.drafts);
        delete drafts[win.selText];
        win.helper.drafts = drafts;
        win.run("ask", win.stageTo, args);
    }
    function toggleContext(key) {
        if (key === "region") {
            // a region is cut with the screenshot tool, which hands the picture
            // back with its place; the helper's surfaces go first so none of
            // them is in the frozen frame
            win.closeAll();
            Quickshell.execDetached(["sh", "-c", "sleep 0.4; exec ryoku-cmd-ryoshot --oni"]);
            return;
        }
        const next = Object.assign({}, win.context);
        next[key] = !next[key];
        win.context = next;
    }
    readonly property var contextChips: {
        if (win.hasSel) return [];
        const out = [{ key: "screen", glyph: "desktop_windows", text: I18n.tr("Screen"), on: win.context.screen },
                     { key: "region", glyph: "screenshot_region", text: I18n.tr("A region"), on: false }];
        const copied = win.helper ? String(win.helper.frame.copied || "") : "";
        if (copied !== "") {
            const short = copied.replace(/\s+/g, " ").trim();
            out.push({ key: "copied", glyph: "content_paste", text: I18n.tr("Copied: “%1”").arg(short.length > 24 ? short.slice(0, 23) + "…" : short), on: win.context.copied });
        }
        if (win.helper && win.helper.imagePath !== "")
            out.push({ key: "picture", glyph: "image", text: I18n.tr("The picture"), on: win.context.picture });
        return out;
    }

    // ── keys
    // a menu folding away no longer holds the keys: they go back to the surface
    readonly property bool menuOpen: win.menu !== "" && menuAnim.to > 0
    function focusSurface() {
        if (win.menuOpen) { stage.forceActiveFocus(); return; }
        const it = stageLoader.item;
        if (win.view === "composer" && it) it.focusInput();
        else if ((win.view === "window" || win.view === "dict") && it) it.forceActiveFocus();
        else if (win.reading) readPill.forceActiveFocus();
        else stage.forceActiveFocus();
    }
    function routeKey(event) {
        if (win.sub !== "" && subLoader.item) {
            if (event.key === Qt.Key_Escape || event.key === Qt.Key_Left) { win.closeSub(false); return true; }
            if (subLoader.item.key(event)) return true;
        }
        if (win.menuOpen && menuLoader.item) {
            if (event.key === Qt.Key_Escape && !menuLoader.item.holdsEscape) { win.closeMenu(); return true; }
            if (menuLoader.item.key(event)) return true;
            return true;
        }
        if (win.view === "" && win.pillUp) return pill.key(event);
        if (win.reading) return readPill.key(event);
        return false;
    }

    // ── a press elsewhere
    function outsidePress() {
        if (win.menu !== "") {
            // a press outside a menu closes only the menu
            win.closeMenu();
            return;
        }
        if (win.view === "") {
            win.closeAll();
            return;
        }
        if (win.view === "composer") {
            const it = stageLoader.item;
            if (it && it.hasText && win.origin === "pill") {
                const d = Object.assign({}, win.helper.drafts);
                d[win.selText] = it.text;
                win.helper.drafts = d;
                win.fold("pill");
            } else if (!it || !it.hasText) {
                win.closeAll();
            }
        } else if (win.view === "window" || win.view === "dict") {
            if (win.approvalUp || win.pinned) return;
            if (win.writing && win.view === "window") win.shrink();
            else win.closeAll();
        }
    }

    // ── the mask: only the surfaces take the pointer
    readonly property rect stageBox: unfoldItem.bounds
    // Each region follows an item, so it moves with it
    mask: Region {
        Region { item: win.modal ? stage : null }
        Region { item: win.pillUp && win.pillShown > 0.5 ? pill : null }
        Region { item: win.menu !== "" ? menuDrop : null }
        Region { item: win.sub !== "" ? subDrop : null }
        Region { item: win.view !== "" ? (win.handled ? stage : stageHit) : null }
        Region { item: win.reading ? readHit : null }
        Region { item: placard.opened ? placardHit : null }
    }

    Item {
        id: stage
        anchors.fill: parent
        focus: true
        readonly property real lithicScale: win.s
        Keys.onPressed: event => event.accepted = win.routeKey(event)
        // while a surface holds the keyboard the whole output is ours: a
        // press that reaches no surface is a press elsewhere
        MouseArea {
            anchors.fill: parent
            enabled: win.modal
            acceptedButtons: Qt.AllButtons
            onPressed: Qt.callLater(win.outsidePress)
        }

        // the pill
        SelectionPill {
            id: pill
            z: 2                                 // over a pinned window it may share the place with
            x: win.pillRect.x
            y: win.pillRect.y
            visible: win.pillUp
            opacity: Math.min(1, Math.max(0, win.pillT) * (Look.fluent ? 1.6 : 1.3)) * win.pillShown
            readonly property real grown: win.pillLeaving ? 0.96 + 0.04 * win.pillT : 0.92 + 0.08 * win.pillT
            transform: Scale {
                origin.x: Math.max(0, Math.min(pill.width, win.anchor.x - pill.x))
                origin.y: win.pillAt.above ? pill.height : 0
                xScale: pill.grown
                yScale: pill.grown
            }
            pins: win.pins
            language: win.language
            ring: win.ring
            open: win.menuOwner === "pill" ? (win.menu === "lang" ? "translate:list" : win.menu) : ""
            onMark: {
                win.closeMenu();
                win.origin = "pill";
                win.fromGesture = false;
                win.context = { screen: false, region: false, copied: false, picture: false };
                win.unfold("composer", win.pillRect);
                win.takeKeys();
            }
            onPin: id => win.run(id, win.pillRect, {})
            onPinList: id => win.openMenu("lang", "pill")
            onMore: win.openMenu("more", "pill")
            onClose: win.openMenu("close", "pill")
            onHide: win.closeAll()
        }

        // the stage: one surface at a time, morphing from what opened it
        Unfold {
            id: unfoldItem
            anchors.fill: parent
            visible: win.view !== ""
            from: win.stageFrom
            to: win.stageTo
            fromCut: win.fromPill || win.view === "window" && win.origin === "shrunk" ? Look.cutPill : Look.cutBubble
            toCut: win.view === "shrunk" ? Look.cutPill : Look.cutBubble
            m: win.stageM
            Loader {
                id: stageLoader
                active: win.view !== ""
                sourceComponent: win.view === "composer" ? composerC : win.view === "window" ? windowC : win.view === "dict" ? dictC : win.view === "shrunk" ? shrunkC : null
            }
        }

        // the menu, and the list beside one of its rows
        UnfoldDown {
            id: menuDrop
            z: 3
            visible: win.menu !== ""
            readonly property Item body: menuLoader.item
            readonly property real wantH: !body ? 0
                : body.fullHeight === undefined ? body.height
                : win.menu === "more" || win.menu === "actions" ? body.fullHeight
                : Math.min(body.fullHeight, Math.round(420 * win.s))
            readonly property rect trigger: {
                if (win.menuOwner === "pill") {
                    return Qt.rect(win.pillRect.x, win.pillRect.y, win.pillRect.width, win.pillRect.height);
                }
                if (win.menuOwner === "composer" && stageLoader.item) {
                    if (win.menu === "model") {
                        const c = stageLoader.item.chipRect();
                        return Qt.rect(win.stageTo.x + c.x, win.stageTo.y + c.y, c.width, c.height);
                    }
                    return win.stageTo;
                }
                if (win.menuOwner === "window" && stageLoader.item && stageLoader.item.regenRect) {
                    const r = stageLoader.item.regenRect();
                    return Qt.rect(win.winX + r.x, win.winY + r.y, r.width, r.height);
                }
                if (win.menuOwner === "dict") return Qt.rect(win.winX, win.winY + dictSize.height - Math.round(46 * win.s), dictSize.width, Math.round(46 * win.s));
                if (win.menuOwner === "read") return Qt.rect(readPill.x, readPill.y, readPill.width, readPill.height);
                return Qt.rect(0, 0, 0, 0);
            }
            readonly property var at: body
                ? Placement.menu(trigger, win.menuOwner === "composer" && win.menu === "model" ? trigger.x - Math.round(6 * win.s) : trigger.x,
                    win.menu === "close" || win.menuOwner === "window" ? trigger.x + trigger.width : null,
                    body.width, wantH, win.wide, win.tall, win.s)
                : { x: 0, y: 0, h: 0, edge: "bottom" }
            x: menuDrop.at.x
            y: menuDrop.at.y
            width: body ? body.width : 0
            height: Math.min(menuDrop.wantH, menuDrop.at.h)
            edge: menuDrop.at.edge
            r: win.menuR
            bend: win.menuBend
            Loader {
                id: menuLoader
                active: win.menu !== ""
                sourceComponent: win.menu === "more" || win.menu === "actions" ? actionMenuC
                    : win.menu === "close" ? dismissC
                    : win.menu === "model" || win.menu === "regen" ? modelC
                    : win.menu === "lang" || win.menu === "dictLang" ? langC
                    : win.menu === "voices" ? voicesC : null
            }
        }
        UnfoldDown {
            id: subDrop
            z: 3
            visible: win.sub !== ""
            readonly property Item body: subLoader.item
            readonly property real wantH: body ? Math.min(body.fullHeight, Math.round(400 * win.s)) : 0
            readonly property var at: body && menuLoader.item && menuLoader.item.rowRect
                ? Placement.side(Qt.rect(0, menuDrop.y + menuLoader.item.rowRect(win.sub).y, 0, 0),
                    Qt.rect(menuDrop.x, menuDrop.y, menuDrop.width, menuDrop.height), body.width, wantH, win.wide, win.tall, win.s)
                : { x: 0, y: 0, h: 0, edge: "right" }
            x: subDrop.at.x
            y: subDrop.at.y
            width: body ? body.width : 0
            height: Math.min(subDrop.wantH, subDrop.at.h)
            edge: subDrop.at.edge
            r: win.subR
            bend: win.subBend
            Loader {
                id: subLoader
                active: win.sub !== ""
                sourceComponent: win.sub === "translate" ? subLangC : win.sub === "@read" ? subVoiceC : subToneC
            }
        }

        // reading aloud
        ReadAloudPill {
            id: readPill
            visible: win.reading
            x: Placement.settle(win.readX, win.readY, width, height, win.wide, win.tall, win.s).x
            y: Placement.settle(win.readX, win.readY, width, height, win.wide, win.tall, win.s).y
            voiceName: String(win.helper.speak.voice || I18n.tr("Voice"))
            phase: String(win.helper.speak.state || "idle")
            sentence: Number(win.helper.speak.index || 0) + (win.helper.speak.state === "reading" ? 1 : 0)
            speed: Number(win.helper.speak.speed || 1)
            error: String(win.helper.speak.error || "")
            onPlayPause: {
                if (readPill.playing) win.helper.call("speakStop");
                else win.helper.call("speak", { text: win.selText });
            }
            onSetSpeed: speed => win.helper.call("speak", { text: win.selText, speed: speed })
            onVoices: win.openMenu("voices", "read")
            onClose: {
                win.helper.call("speakStop");
                win.reading = false;
                win.closeMenu();
                win.checkDone();
            }
            onDragBy: (dx, dy) => { win.readX = readPill.x + dx; win.readY = readPill.y + dy; }
        }

        Item {
            id: stageHit
            x: win.stageBox.x
            y: win.stageBox.y
            width: win.stageBox.width
            height: win.stageBox.height
        }
        Item {
            id: readHit
            x: readPill.x - Math.round(28 * win.s)
            y: readPill.y
            width: readPill.width + Math.round(28 * win.s)
            height: readPill.height
        }
        Item {
            id: placardHit
            x: placard.x
            y: placard.y
            width: placard.width
            height: placard.height
        }
        Placard {
            id: placard
            parent: stage
            onActionTriggered: {
                win.helper.call("undo");
                placard.close();
            }
            onClosed: win.checkDone()
        }
    }
    function note(text, undo) {
        if (!text) return;
        placard.message = text;
        placard.actionText = undo ? I18n.tr("Undo") : "";
        placard.close();
        placard.open();
        win.helper.said = "";
    }

    // ── the surfaces
    Component {
        id: composerC
        Composer {
            bare: true
            lifted: false
            quote: win.selText
            sourceGlyph: win.sel.source === "browser" ? "public" : win.sel.source === "clipboard" ? "content_paste" : "text_select_start"
            context: win.contextChips
            hints: win.fromGesture
            modelName: win.helper.modelNow.name
            modelOni: !!win.helper.modelNow.oni
            modelLetter: win.helper.modelNow.letter || ""
            chipOpen: win.menu === "model" && win.menuOwner === "composer"
            listening: win.helper.listening === "composer"
            ring: win.ring
            cursor: win.fromGesture && win.contextChips.length ? win.contextChips[0].key : "@input"
            Component.onCompleted: {
                const d = win.helper.drafts[win.selText];
                if (d) text = d;
            }
            onSend: text => win.sendQuestion(text)
            onChip: win.openMenu("model", "composer")
            onMic: win.helper.listen("composer")
            onToggleContext: key => win.toggleContext(key)
            onOpenActions: win.openMenu("actions", "composer")
            onRecall: if (win.helper.lastQuestion) text = win.helper.lastQuestion
            onClose: {
                if (win.origin === "pill") win.fold("pill");
                else win.closeAll();
            }
        }
    }
    Component {
        id: windowC
        AnswerWindow {
            id: answer
            bare: true
            lifted: false
            width: win.winW
            fit: true
            fixedHeight: win.winH
            height: win.winH
            maxBody: win.winCap
            title: win.turns.length ? String(win.turns[0].title || "") : win.pendingTitle
            quote: win.selText
            source: String(win.sel.host || win.sel.app || "")
            turns: win.turns
            phase: win.phase
            write: win.sel.mode === "write" && win.sel.replace === true
            pinned: win.pinned
            approval: win.helper.approval
            approvalError: win.helper.approval ? Approvals.errorFor(String(win.helper.approval.id)) : ""
            listening: win.helper.listening === "follow"
            ring: win.ring
            cursor: win.writing ? "regen" : "primary"
            onClose: win.closeWindow()
            onPinToggle: win.pinned = !win.pinned
            onStop: {
                win.helper.call("cancel");
                answer.stopGuard = true;
                guard.restart();
            }
            onRegenerate: {
                win.expect("regen", "");
                win.helper.call("regenerate", {}, win.settleCall);
            }
            onRegenerateMenu: win.openMenu("regen", "window")
            onGo: index => win.helper.call("page", { index: index })
            onPrimary: win.closeAfter(answer.write ? "replace" : "copy")
            onInsert: win.closeAfter("insert")
            onCopyText: text => win.helper.call("copy", { text: text, quiet: true })
            onSpeak: {
                win.readX = win.winX;
                win.readY = win.winY + win.winH + Math.round(8 * win.s);
                win.reading = true;
                win.helper.call("speak", {});
            }
            onContinueRyoni: win.closeAfter("continue")
            onFollowup: (text, edit) => {
                answer.follow.text = "";
                win.expect(edit ? "edit" : "follow", text);
                win.helper.call("followup", edit ? { prompt: text, edit: true } : { prompt: text }, win.settleCall);
            }
            onMic: win.helper.listen("follow")
            onFixIt: {
                const last = win.turns.length ? win.turns[win.turns.length - 1] : null;
                win.helper.call("fix", { action: String(last && last.fixAction ? last.fixAction : win.helper.status.fixAction || "") });
            }
            onAnswered: (id, verdict) => Approvals.answer(id, verdict)
            onLink: url => Qt.openUrlExternally(url)
            onDragBy: (dx, dy) => {
                win.handled = true;
                win.winX += dx;
                win.winY += dy;
            }
            onDragDone: {
                win.handled = false;
                const at = Placement.settle(win.winX, win.winY, win.winW, win.winH, win.wide, win.tall, win.s);
                win.ease("winX", at.x);
                win.ease("winY", at.y);
            }
            onResizeBy: (dx, dy) => {
                win.handled = true;
                win.fit = false;
                win.winW = Math.max(Math.round(400 * win.s), Math.min(win.wide - win.winX - win.m, win.winW + dx));
                win.winH = Math.max(Math.round(300 * win.s), Math.min(win.tall - win.winY - win.m, win.winH + dy));
            }
            onResizeDone: {
                win.handled = false;
                win.helper.remember(win.winW, win.winH);
            }
            Timer {
                id: guard
                interval: 1000
                onTriggered: answer.stopGuard = false
            }
        }
    }
    Component {
        id: dictC
        DictionaryCard {
            id: card
            bare: true
            lifted: false
            word: win.selText.trim()
            target: win.language
            text: win.shown ? String(win.shown.text || "") : ""
            writing: win.writing
            ring: win.ring
            onClose: win.closeAll()
            onSpeakWord: win.speakText(win.selText)
            onCopyTranslation: text => {
                win.helper.call("copy", { text: text });
                card.copied = true;
                copiedFor.restart();
            }
            onChangeLanguage: win.openMenu("dictLang", "dict")
            onExplain: win.run("explain", win.stageTo, {})
            Timer {
                id: copiedFor
                interval: 1200
                onTriggered: card.copied = false
            }
        }
    }
    Component {
        id: shrunkC
        WritingPill {
            bare: true
            lifted: false
            done: !win.writing
            waiting: win.approvalUp
            onReopen: win.regrow()
        }
    }
    Component {
        id: actionMenuC
        ActionMenu {
            bare: true
            lifted: false
            rows: win.menuRows
            pinCount: win.pinIds.length
            ring: win.ring
            cursor: win.ring ? (win.menuRows.length ? win.menuRows[0].key : "") : ""
            expanded: win.sub
            modelName: win.helper.modelNow.name
            modelOni: !!win.helper.modelNow.oni
            modelLetter: win.helper.modelNow.letter || ""
            foot: win.menuOwner === "pill"
            maxHeight: menuDrop.at.h
            onRun: key => win.menuRow(key)
            onOpenList: key => win.openSub(key)
            onCloseList: win.closeSub(false)
            onPin: key => win.pinToggle(key)
            onChip: win.openMenu("model", "pill")
            onSettings: {
                win.helper.call("settings");
                win.closeAll();
            }
        }
    }
    Component {
        id: dismissC
        DismissMenu {
            bare: true
            lifted: false
            site: String(win.sel.host || "")
            app: String(win.sel.app || "")
            ring: win.ring
            onPick: scope => win.closeAfter("disable", { scope: scope })
        }
    }
    Component {
        id: modelC
        ModelList {
            bare: true
            lifted: false
            groups: {
                const g = win.helper.modelGroups.slice();
                if (win.menu === "regen" && win.shown && win.shown.action === "ask")
                    g.push({ title: "", rows: [{ id: "@save", name: I18n.tr("Save as action"), note: "", oni: true }] });
                return g;
            }
            cursor: win.helper.model
            ring: win.ring
            maxHeight: menuDrop.at.h
            onPick: id => win.pickModel(id)
        }
    }
    Component {
        id: langC
        SubList {
            bare: true
            lifted: false
            kind: "language"
            recent: win.helper.languages
            chosen: win.language
            ring: win.ring
            maxHeight: menuDrop.at.h
            onPick: id => win.pickLanguage(id)
        }
    }
    Component {
        id: voicesC
        SubList {
            bare: true
            lifted: false
            kind: "plain"
            items: win.voices
            chosen: String(win.helper.speak.voice || "")
            maxHeight: menuDrop.at.h
            onPick: id => {
                win.closeMenu();
                win.helper.call("speak", { text: win.selText, voice: id });
            }
        }
    }
    Component {
        id: subLangC
        SubList {
            bare: true
            lifted: false
            kind: "language"
            recent: win.helper.languages
            chosen: win.language
            maxHeight: subDrop.at.h
            onPick: id => win.pickLanguage(id)
        }
    }
    Component {
        id: subToneC
        SubList {
            bare: true
            lifted: false
            kind: "plain"
            items: ["professional", "casual", "friendly", "confident", "direct"].map(t => ({ id: t, name: win.toneTitle(t) }))
            chosen: win.helper.tone
            maxHeight: subDrop.at.h
            onPick: id => win.pickTone(id)
        }
    }
    Component {
        id: subVoiceC
        SubList {
            bare: true
            lifted: false
            kind: "plain"
            items: win.voices
            chosen: String(win.helper.speak.voice || "")
            maxHeight: subDrop.at.h
            onPick: id => {
                win.closeMenu();
                win.hidePill();
                win.view = "";
                win.readX = win.pillAt.x;
                win.readY = win.pillAt.y;
                win.reading = true;
                win.helper.call("speak", { text: win.selText, voice: id });
            }
        }
    }
    // the voices, asked for when a voice list first opens
    property var voices: []
    onSubChanged: if (win.sub === "@read") win.loadVoices()
    onMenuChanged: if (win.menu === "voices") win.loadVoices()
    function loadVoices() {
        win.helper.call("voices", {}, (ok, value) => {
            if (!ok || !value) return;
            const list = value.voices || [];
            win.voices = list.filter(v => v.installed !== false).map(v => ({ id: String(v.id), name: String(v.name || v.id), native: String(v.language || "") }));
        });
    }
}
