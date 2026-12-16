pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Templates as Tpl
import Lithic
import Ryoku.Blobs
import Quickshell.Io
import "core"
import "parts"

// the installer as one handscroll (an emaki), the chronicle of the new era, and the host
// its pages bind to. Every chapter sits side by side on one horizontal world, panel i at
// x = i * width, and a camera travels along it (900 ms pans, straight there on a jump).
// Layers, bottom to top: the dot field ground, a far layer of one huge faint kanji per
// chapter moving at 0.4x the camera, the panels, the fixed chrome (rulers, corner marks,
// HUD, the rod, the back mark, the Continue seal, the art's credit), the Reticle, and the
// Intro while it plays.
//
// Page contract (pages/<Name>.qml, loaded into its panel with { host, panelIndex }):
//   Item { required property var host; required property int panelIndex; property string kanji;
//          property string title; property string lead; property string nextLabel;
//          property bool ownsNext: false; property string art; function enter(); function leave();
//          optional function beforeNext() -> bool }
// `host` is the page's own view of this frame: the same API, but blockNext and nextHint are
// the page's own, so a neighbour loaded beside the current page never decides Continue.
// enter() fires at 55 % of the pan into the page, leave() at the start of the pan out. A
// page fills its panel and takes keys only while host.index === panelIndex.
FocusScope {
    id: root

    focus: true

    // ───────────── scale ─────────────

    // 1 at 1920 × 1200
    readonly property real unit: root.width > 0 && root.height > 0
        ? Math.max(0.72, Math.min(1.08, Math.min(root.width / 1920, root.height / 1200))) : 1
    // Lithic's labels and controls read this from their ancestors: compact controls
    readonly property real lithicScale: 0.92 * root.unit
    // software rendering draws no ShaderEffect: the parts fall back, the intro stands still
    readonly property bool software: GraphicsInfo.api === GraphicsInfo.Software
    // ambient life (timecode, jitter, sweeps, shimmer) only while focused, allowed, and not lite
    readonly property bool ambient: (Window.window ? Window.window.active : true) && !Lithic.reduceMotion
        && !Look.lite
    readonly property bool lite: Look.lite

    Binding {
        target: Look
        property: "softwareRenderer"
        value: root.software
    }

    // ───────────── pages ─────────────

    // the chronicle's chapters in order: the file, the kanji the far layer draws, and whether
    // the chapter is optional (its seal reads "Skip" until the page says it was used). A page
    // file that does not exist yet is left out, so the scroll never breaks on it
    readonly property var chapterCatalog: [
        { id: "welcome", file: "Welcome", kanji: "新", title: T.tr("Welcome") },
        { id: "keyboard", file: "Keyboard", kanji: "鍵", title: T.tr("Keyboard") },
        { id: "check", file: "Check", kanji: "証", title: T.tr("Check"), optional: true },
        { id: "network", file: "Network", kanji: "繋", title: T.tr("Network") },
        { id: "target", file: "Target", kanji: "系", title: T.tr("System") },
        { id: "hardware", file: "Hardware", kanji: "機", title: T.tr("Hardware") },
        { id: "disk", file: "Disk", kanji: "盤", title: T.tr("Disk") },
        { id: "desktop", file: "Desktop", kanji: "形", title: T.tr("Desktop") },
        { id: "apps", file: "Apps", kanji: "具", title: T.tr("Apps") },
        { id: "account", file: "Account", kanji: "名", title: T.tr("Account") },
        { id: "people", file: "People", kanji: "人", title: T.tr("People"), optional: true },
        { id: "review", file: "Review", kanji: "審", title: T.tr("Review") },
        { id: "installing", file: "Installing", kanji: "築", title: T.tr("Installing") },
        { id: "done", file: "Done", kanji: "始", title: T.tr("Done") }
    ]
    // which page files exist, read once when the frame is made
    readonly property var _presentFiles: root._probeFiles()
    readonly property var chapters: root.chapterCatalog.filter(c =>
        root._presentFiles.indexOf(c.file) >= 0 && (c.id !== "target" || Installer.universal)
        && (c.id !== "people" || !Installer.nixos))
    readonly property var pageIds: root.chapters.map(c => c.id)
    readonly property var pageFiles: root.chapters.map(c => c.file)
    readonly property var pageTitles: root.chapters.map(c => c.title)
    // each chapter's kanji, for the far layer, which draws chapters whose page is not loaded
    readonly property var pageKanji: root.chapters.map(c => c.kanji)
    readonly property int count: root.pageIds.length
    readonly property int reviewIndex: root.pageIds.indexOf("review")
    readonly property int installingIndex: root.pageIds.indexOf("installing")
    readonly property int doneIndex: root.pageIds.indexOf("done")
    // the chapters are the pages before the install
    readonly property int chapterCount: root.installingIndex

    property int index: 0
    // the furthest chapter reached; the rod lets the reader back to any of them
    property int visited: 0
    readonly property bool installing: root.index >= root.installingIndex
    readonly property Item page: root._pageItems[root.index] || null
    // the current page's own answer to "may we go on", through its host view
    readonly property bool blockNext: {
        const p = root._proxies[root.index];
        return p ? p.blockNext : false;
    }
    readonly property string nextHint: {
        const p = root._proxies[root.index];
        return p ? p.nextHint : "";
    }
    readonly property bool canNext: root.index === root.installingIndex
        ? Installer.phase === "done"
        : Installer.ready && !Installer.selecting && !root.blockNext
    readonly property bool _ownsNext: root.page !== null && root.page.ownsNext === true
    readonly property string art: root.page && typeof root.page.art === "string" ? root.page.art : ""
    // an optional chapter offers "Skip" until its page says it was used
    readonly property bool _optional: root.chapters[root.index] ? root.chapters[root.index].optional === true : false
    readonly property bool _skippable: root._optional && !(root.page && root.page.used === true)

    // ───────────── the grid ─────────────

    readonly property real margin: Math.round(56 * root.unit)
    readonly property real gutter: Math.round(24 * root.unit)
    // the baseline grid's step (Item's own `baseline` is a FINAL anchor line)
    readonly property real baseStep: Math.round(8 * root.unit)
    readonly property real safeTop: Math.round(104 * root.unit)
    readonly property real safeBottom: root.height - Math.round(104 * root.unit)
    readonly property real colWidth: Math.max(0, (root.width - root.margin * 2 - root.gutter * 11) / 12)
    // the rod's line, in screen coordinates
    readonly property real rodY: root.height - Math.round(40 * root.unit)

    // x of column n (1..12) inside a panel
    function col(n) {
        const k = Math.max(1, Math.min(12, Math.round(n)));
        return Math.round(root.margin + (k - 1) * (root.colWidth + root.gutter));
    }

    // width from column a to b inclusive
    function span(a, b) {
        const lo = Math.max(1, Math.min(12, Math.round(Math.min(a, b))));
        const hi = Math.max(1, Math.min(12, Math.round(Math.max(a, b))));
        return Math.round((hi - lo + 1) * root.colWidth + (hi - lo) * root.gutter);
    }

    // a panel's x on screen: its place on the world minus the camera
    function offset(panelIndex) {
        return panelIndex * root.width - root.cameraX;
    }

    // ───────────── the camera ─────────────

    property real cameraX: 0
    readonly property real camPos: root.width > 0 ? root.cameraX / root.width : 0
    property bool _panning: false
    property int _panFrom: 0
    property int _entered: -1

    // ───────────── navigation ─────────────

    function go(i) {
        const target = Math.max(0, Math.min(root.reviewIndex, Math.round(i)));
        if (!Installer.ready || Installer.selecting || target > root.visited)
            return;
        if (target > root.index) {
            if (!root.canNext) {
                root.notify(root.nextHint);
                return;
            }
            if (root.page && typeof root.page.beforeNext === "function" && root.page.beforeNext() === false)
                return;
        }
        if (root.installing && Installer.phase !== "failed")
            return;
        root._goTo(target);
    }

    function next(held) {
        if (root.index === root.installingIndex) {
            if (Installer.phase === "done")
                root._goTo(root.doneIndex);
            return;
        }
        if (!root.canNext) {
            if (root.nextHint.length > 0)
                root.notify(root.nextHint);
            return;
        }
        if (root.page && typeof root.page.beforeNext === "function" && root.page.beforeNext() === false)
            return;
        if (root.index === root.reviewIndex) {
            if (held === true && Installer.install())
                root._goTo(root.installingIndex);
            return;
        }
        if (root.index === root.doneIndex) {
            Installer.power(Installer.restartToFirmware ? "firmware" : "reboot");
            return;
        }
        root._goTo(root.index + 1);
    }

    function back() {
        if (Installer.selecting || root.installing || root.index <= 0)
            return;
        root._goTo(root.index - 1);
    }

    // one notice at a time: a new one swells in where the last one curls away
    function notify(text) {
        if (!text)
            return;
        const previous = root._notice;
        const card = noticeComponent.createObject(noticeHost, {
            parent: noticeHost,
            message: String(text)
        });
        root._notice = card;
        if (previous)
            previous.close();
        card.open();
    }

    // ───────────── internals ─────────────

    property real chrome: 0
    property real _dropsIn: 0
    property real _stemIn: 0
    property bool _started: false
    property var _notice: null
    // per panel: its loaded page, its host view, its loader
    property var _pageItems: []
    property var _proxies: []
    property var _loaders: []
    property real _filmStart: Date.now()
    property string timecode: "00:00:00:00"

    // the rulebook's curves: enter, exit, move
    readonly property var curveEnter: [0.16, 1, 0.3, 1, 1, 1]
    readonly property var curveExit: [0.7, 0, 0.84, 0, 1, 1]
    readonly property var curveMove: [0.65, 0, 0.35, 1, 1, 1]

    function _goTo(target) {
        if (target === root.index)
            return;
        root.index = target;
        root.visited = Math.max(root.visited, Math.min(target, root.reviewIndex));
        Installer.rememberPage(Math.min(target, root.reviewIndex));
    }

    // the catalogue's page files that exist under pages/ (a FileView made per file, read at
    // once and dropped)
    function _probeFiles() {
        const present = [];
        for (const c of root.chapterCatalog) {
            const view = fileProbe.createObject(root, { path: Look.guiDir + "/pages/" + c.file + ".qml" });
            const there = view ? String(view.text() || "").length > 0 : false;
            if (view)
                view.destroy();
            if (there)
                present.push(c.file);
        }
        return present;
    }

    Component {
        id: fileProbe

        FileView {
            blockLoading: true
            printErrors: false
        }
    }

    function _set(list, i, value) {
        const copy = list.slice();
        copy[i] = value;
        return copy;
    }

    function _two(n) {
        return ("0" + Math.floor(n)).slice(-2);
    }

    function _ease(t) {
        const c = Math.max(0, Math.min(1, t));
        return 1 - Math.pow(1 - c, 3);
    }

    function _tick() {
        const ms = Date.now() - root._filmStart;
        const s = Math.floor(ms / 1000);
        root.timecode = root._two(s / 3600) + ":" + root._two((s / 60) % 60) + ":" + root._two(s % 60)
            + ":" + root._two((ms % 1000) / 1000 * 24);
    }

    // a move starts: the page on screen hears leave(), the camera pans to the new index
    function _pan() {
        const outgoing = root._pageItems[root._entered];
        if (outgoing && typeof outgoing.leave === "function")
            outgoing.leave();
        root._entered = -1;
        const goal = root.index * root.width;
        pan.stop();
        if (Lithic.reduceMotion || root.width <= 0) {
            root._panning = false;
            root.cameraX = goal;
            root._checkEnter();
            Pointer.resettle();
            return;
        }
        root._panFrom = Math.round(root.camPos);
        root._panning = true;
        pan.from = root.cameraX;
        pan.to = goal;
        pan.restart();
    }

    // at 55 % of the pan into a page it hears enter() and takes the keys
    function _checkEnter() {
        if (!root._started || root._entered === root.index)
            return;
        if (Math.abs(root.camPos - root.index) > 0.45)
            return;
        const p = root._pageItems[root.index];
        if (!p)
            return;
        root._entered = root.index;
        const loader = root._loaders[root.index];
        if (loader)
            loader.forceActiveFocus();
        if (typeof p.enter === "function")
            p.enter();
    }

    // the dive cuts straight to the first page: it was loaded under the intro, it enters at
    // the cut (its head decodes, its art resolves) while the chrome comes up around it. Runs
    // once: a second finished() or a late skip changes nothing
    function _afterIntro() {
        if (root._introDone)
            return;
        root._introDone = true;
        // the ground stands revealed, however the film ended (or if it never began)
        dotField.reveal = 1;
        // the intro held the keys; give them back so Enter and Escape reach the frame
        root.forceActiveFocus();
        root._started = true;
        root._checkEnter();
        chromeIn.start();
        // the intro goes once its own signal has returned, and never comes back
        Qt.callLater(() => {
            introLoader.active = false;
        });
    }

    // Escape or a click while the film is due skips it, also before it has loaded or
    // started: a skip recorded early means the film never begins
    function _skipIntro() {
        if (root._introDone || root._waiting)
            return;
        root._skipRequested = true;
        const film = introLoader.item;
        if (film && root._introStarted && typeof film.skip === "function")
            film.skip();
        // the film's finished() normally lands here first; this covers a film that had
        // already ended or never answers
        root._afterIntro();
    }

    // once, when the first facts arrive: if another process is installing and this GUI has
    // not started an install, it only watches: straight to Installing, which shows the running
    // install from its log. No start screen, no film, no way back. Later installRunning
    // changes (this GUI's own install holds the lock too) never move the reader
    function _attachRunning() {
        if (root._attachChecked)
            return;
        root._attachChecked = true;
        if (!Installer.installRunning || Installer.phase !== "idle" || root.installingIndex < 0)
            return;
        root.visited = Math.max(root.visited, root.reviewIndex);
        if (root._started) {
            // a resumed GUI already stands on a chapter: go straight there, no pan
            root.index = root.installingIndex;
            pan.stop();
            root._panning = false;
            root.cameraX = root.index * root.width;
            root._checkEnter();
            return;
        }
        root._waiting = false;
        root._skipRequested = true;
        root._introDone = true;
        introLoader.active = false;
        dotField.reveal = 1;
        root.index = root.installingIndex;
        root.cameraX = root.index * root.width;
        root._started = true;
        root.forceActiveFocus();
        chromeIn.start();
        root._checkEnter();
    }

    property bool _attachChecked: false

    // the start screen gives way to the film (Enter or a click), once
    function _beginIntro() {
        if (!root._waiting || root._introDone)
            return;
        root._waiting = false;
        introLoader.active = true;
    }

    // a fresh launch waits on the start screen until Enter
    property bool _waiting: false
    property bool _introDone: false
    property bool _introStarted: false
    property bool _skipRequested: false

    onIndexChanged: {
        if (root._started)
            root._pan();
    }
    onCamPosChanged: root._checkEnter()
    onWidthChanged: {
        if (!pan.running)
            root.cameraX = root.index * root.width;
    }

    Component.onCompleted: {
        const restored = Installer.restoredPage;
        const resumed = restored > 0;
        if (resumed) {
            root.index = Math.min(restored, root.reviewIndex);
            root.visited = root.index;
        }
        root.cameraX = root.index * root.width;
        if (Lithic.reduceMotion || resumed) {
            root.chrome = 1;
            root._dropsIn = root.count;
            root._stemIn = 1;
            root._started = true;
            root._introDone = true;
            Qt.callLater(root._checkEnter);
            return;
        }
        // the start screen: black ground until the film reveals the dots
        dotField.reveal = 0;
        root._waiting = true;
        // the keys stay with the frame (a preloaded page must not take Enter)
        filmKeys.forceActiveFocus();
    }

    Keys.onPressed: event => {
        // before the scroll starts no key navigates. On the start screen only Enter starts
        // the film; while it plays only Escape skips it (Enter lets the reader read on)
        if (!root._started) {
            if (root._waiting) {
                if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                    root._beginIntro();
            } else if (event.key === Qt.Key_Escape) {
                root._skipIntro();
            }
            event.accepted = true;
            return;
        }
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            root.next();
            event.accepted = true;
        } else if (event.key === Qt.Key_Escape) {
            root.back();
            event.accepted = true;
        }
    }

    // a click starts the film from the start screen, and skips it while it plays, loaded or not
    TapHandler {
        enabled: !root._started
        acceptedButtons: Qt.AllButtons
        onTapped: {
            if (root._waiting)
                root._beginIntro();
            else
                root._skipIntro();
        }
    }

    // the one HoverHandler that is not a control's: it tells Pointer where the pointer is.
    // On the root, every hover anywhere reaches it (hover goes to the item under the
    // pointer and its ancestors)
    HoverHandler {
        id: pointerHover
        onPointChanged: Pointer.move(pointerHover.point.position.x, pointerHover.point.position.y)
        onHoveredChanged: {
            if (pointerHover.hovered) {
                Pointer.move(pointerHover.point.position.x, pointerHover.point.position.y);
                Pointer.inside = true;
            } else {
                Pointer.leave();
            }
        }
    }

    Timer {
        interval: 83
        repeat: true
        running: root.ambient && root._started
        onTriggered: root._tick()
    }

    // the heartbeat: the session's watchdog reads it, so a hung render loop stops the beat.
    // An older bridge answers with an error, which nothing waits for
    Timer {
        interval: 2000
        repeat: true
        triggeredOnStart: true
        running: Installer.bridgeUp
        onTriggered: Installer.call("heartbeat", {}, null)
    }

    // the bridge stopped for good: say so briefly, then hand over to the text installer
    Connections {
        target: Installer
        function onBridgeDeadChanged() {
            if (!Installer.bridgeDead)
                return;
            root.notify(T.tr("The installer stopped working. Opening the text installer."));
            handOver.restart();
        }
        function onTargetChangedByUser() {
            root.visited = root.index;
        }
        function onReadyChanged() {
            if (Installer.ready)
                root._attachRunning();
        }
    }

    Timer {
        id: handOver
        interval: 3500
        onTriggered: Qt.exit(76)
    }

    NumberAnimation {
        id: pan
        target: root
        property: "cameraX"
        duration: Lithic.duration(900)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: root.curveMove
        onFinished: {
            root._panning = false;
            root._checkEnter();
            // the world stopped under a still pointer: art and controls under it re-read it
            Pointer.resettle();
        }
    }

    Binding {
        target: Pointer
        property: "moving"
        value: root._panning
    }

    // after the intro: the chrome comes up, the rod's drops fall in one after another
    SequentialAnimation {
        id: chromeIn
        NumberAnimation {
            target: root
            property: "chrome"
            from: 0
            to: 1
            duration: Lithic.duration(360)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: root.curveEnter
        }
        NumberAnimation {
            target: root
            property: "_dropsIn"
            from: 0
            to: root.count
            duration: Lithic.duration(root.count * 60 + 300)
            easing.type: Easing.Linear
        }
        NumberAnimation {
            target: root
            property: "_stemIn"
            from: 0
            to: 1
            duration: Lithic.duration(320)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: root.curveEnter
        }
    }

    // ───────────── components ─────────────
    // inline components see nothing of this file's ids: everything comes in by property

    // a page's view of the frame: everything reads through to it, except blockNext and
    // nextHint, which are the page's own
    component HostView: QtObject {
        id: view

        property Item frame: null
        property int panelIndex: 0
        property bool blockNext: false
        property string nextHint: ""

        readonly property real unit: view.frame ? view.frame.unit : 1
        readonly property real lithicScale: view.frame ? view.frame.lithicScale : 1
        readonly property bool ambient: view.frame ? view.frame.ambient : false
        readonly property bool lite: view.frame ? view.frame.lite : false
        readonly property bool software: view.frame ? view.frame.software : false
        readonly property int index: view.frame ? view.frame.index : 0
        readonly property bool current: view.index === view.panelIndex
        readonly property int count: view.frame ? view.frame.count : 0
        readonly property int visited: view.frame ? view.frame.visited : 0
        readonly property bool installing: view.frame ? view.frame.installing : false
        readonly property var pageIds: view.frame ? view.frame.pageIds : []
        readonly property var pageTitles: view.frame ? view.frame.pageTitles : []
        readonly property int reviewIndex: view.frame ? view.frame.reviewIndex : 0
        readonly property int installingIndex: view.frame ? view.frame.installingIndex : 0
        readonly property int doneIndex: view.frame ? view.frame.doneIndex : 0
        readonly property real width: view.frame ? view.frame.width : 0
        readonly property real height: view.frame ? view.frame.height : 0
        readonly property real margin: view.frame ? view.frame.margin : 0
        readonly property real gutter: view.frame ? view.frame.gutter : 0
        readonly property real baseStep: view.frame ? view.frame.baseStep : 8
        readonly property real safeTop: view.frame ? view.frame.safeTop : 0
        readonly property real safeBottom: view.frame ? view.frame.safeBottom : 0
        readonly property real rodY: view.frame ? view.frame.rodY : 0
        readonly property real cameraX: view.frame ? view.frame.cameraX : 0
        readonly property real camPos: view.frame ? view.frame.camPos : 0

        function col(n) { return view.frame ? view.frame.col(n) : 0; }
        function span(a, b) { return view.frame ? view.frame.span(a, b) : 0; }
        function offset(i) { return view.frame ? view.frame.offset(i === undefined ? view.panelIndex : i) : 0; }
        function next(held) { if (view.frame && view.current) view.frame.next(held); }
        function back() { if (view.frame && view.current) view.frame.back(); }
        function go(i) { if (view.frame) view.frame.go(i); }
        function notify(text) { if (view.frame) view.frame.notify(text); }
    }

    // registration marks at the screen's corners
    component Tick: Item {
        id: tick
        property bool atRight: false
        property bool atBottom: false
        property real unit: 1
        width: Math.round(10 * tick.unit)
        height: Math.round(10 * tick.unit)

        Rectangle {
            y: tick.atBottom ? tick.height - 1 : 0
            width: tick.width
            height: 1
            color: Lithic.edge
        }
        Rectangle {
            x: tick.atRight ? tick.width - 1 : 0
            width: 1
            height: tick.height
            color: Lithic.edge
        }
    }

    // ───────────── the ground ─────────────

    DotField {
        id: dotField
        anchors.fill: parent
        unit: root.unit
        ambient: root.ambient
    }

    // ───────────── the far layer ─────────────

    // one huge faint kanji per chapter, at 0.4x the camera: it drifts behind the panels
    Item {
        id: farLayer
        anchors.fill: parent
        opacity: root.chrome

        Repeater {
            model: root.count

            Text {
                id: far
                required property int index
                readonly property real centre: far.index * root.width * 0.4 + root.width * 0.62
                    - root.cameraX * 0.4
                x: Math.round(far.centre - width / 2)
                y: Math.round((root.height - height) / 2)
                // only the chapter under the camera; the next fades in as the pan reaches it
                opacity: Math.max(0, 1 - Math.abs(far.index - root.camPos))
                visible: far.opacity > 0.01 && far.x < root.width && far.x + width > 0
                text: root.pageKanji[far.index] || ""
                color: Lithic.alpha(Lithic.fg, 0.035)
                font.family: Lithic.type.title.family
                font.pixelSize: Math.round(root.height * 0.62)
                renderType: Text.QtRendering
            }
        }
    }

    // ───────────── the world ─────────────

    Repeater {
        id: panels
        model: root.count

        Item {
            id: panel
            required property int index
            readonly property real distance: Math.abs(panel.index - root.camPos)
            // the page on screen and its neighbours at rest; on a move only the two ends, so a
            // jump passes the chapters between as the far layer only. A visited page stays
            // until the camera is more than two panels away. While the intro plays, only the
            // first page loads, so the dive cuts straight onto it
            readonly property bool wanted: root._started
                ? (root._panning
                    ? panel.index === root.index || panel.index === root._panFrom
                    : Math.abs(panel.index - root.index) <= 1)
                  || (panel.kept && panel.distance <= 2)
                : (root._waiting || introLoader.active) && panel.index === root.index
            property bool kept: false

            // under the intro the first page waits off to the side: built and drawn, never
            // seen through the intro's open ground
            x: Math.round(panel.index * root.width - root.cameraX + (root._started ? 0 : root.width * 2))
            y: 0
            width: root.width
            height: root.height
            visible: panel.distance < 1

            HostView {
                id: view
                frame: root
                panelIndex: panel.index
            }

            Component.onCompleted: root._proxies = root._set(root._proxies, panel.index, view)

            Loader {
                id: pageLoader
                anchors.fill: parent
                // no page holds the keys before the scroll starts
                focus: panel.index === root.index && root._started
                // the page under the intro builds across frames, so the film never stalls
                asynchronous: !root._started

                Component.onCompleted: root._loaders = root._set(root._loaders, panel.index, pageLoader)

                readonly property string chapter: root.pageFiles[panel.index] || ""
                onChapterChanged: {
                    if (pageLoader.item && pageLoader.chapter)
                        pageLoader._load();
                }
                function _load() {
                    pageLoader.setSource(Qt.resolvedUrl("pages/" + root.pageFiles[panel.index] + ".qml"),
                        { host: view, panelIndex: panel.index });
                }

                onStatusChanged: {
                    // a page not written yet, or broken, must not take the scroll down with it
                    if (pageLoader.status === Loader.Error)
                        pageLoader.sourceComponent = placeholderComponent;
                }
                onItemChanged: {
                    root._pageItems = root._set(root._pageItems, panel.index, pageLoader.item);
                    if (pageLoader.item) {
                        panel.kept = true;
                        Qt.callLater(root._checkEnter);
                    } else {
                        view.blockNext = false;
                        view.nextHint = "";
                        if (root._entered === panel.index)
                            root._entered = -1;
                    }
                }
            }

            // outside wanted's own change signal: the load and unload move `kept`, which
            // wanted reads
            function _sync() {
                if (panel.wanted) {
                    if (!pageLoader.item && pageLoader.status !== Loader.Loading)
                        pageLoader._load();
                } else if (pageLoader.status !== Loader.Null) {
                    panel.kept = false;
                    pageLoader.source = "";
                    pageLoader.sourceComponent = undefined;
                }
            }
            onWantedChanged: syncLater.restart()
            Timer {
                id: syncLater
                interval: 0
                onTriggered: panel._sync()
            }
        }
    }

    Component {
        id: placeholderComponent

        Item {
            id: placeholder
            property string kanji: "未"
            property string art: ""

            function enter() {
                placeholderHead.enter();
            }

            ChapterHead {
                id: placeholderHead
                x: root.margin
                y: root.safeTop
                width: root.span(1, 8)
                number: root.index + 1
                kanji: placeholder.kanji
                title: root.pageTitles[root.index] || ""
                lead: T.tr("This page is not built yet.")
            }
        }
    }

    // ───────────── the chrome ─────────────

    // rulers: a 10u tick strip along the top and left edges (minor every 24u, major every
    // 120u), a 1 px sel marker at the pointer
    Item {
        id: rulers
        anchors.fill: parent
        opacity: root.chrome
        readonly property real band: Math.round(10 * root.unit)
        readonly property real minor: 24 * root.unit
        readonly property int per: 5

        Repeater {
            model: Math.ceil(root.width / rulers.minor) + 1
            Rectangle {
                required property int index
                readonly property bool major: index % rulers.per === 0
                x: Math.round(index * rulers.minor)
                y: 0
                width: 1
                height: major ? rulers.band : Math.round(rulers.band * 0.4)
                color: major ? Lithic.edge : Lithic.vein
            }
        }
        Repeater {
            model: Math.ceil(root.height / rulers.minor) + 1
            Rectangle {
                required property int index
                readonly property bool major: index % rulers.per === 0
                x: 0
                y: Math.round(index * rulers.minor)
                width: major ? rulers.band : Math.round(rulers.band * 0.4)
                height: 1
                color: major ? Lithic.edge : Lithic.vein
            }
        }
        Rectangle {
            visible: Pointer.inside
            x: Math.round(Pointer.x)
            y: 0
            width: 1
            height: rulers.band
            color: Lithic.sel
        }
        Rectangle {
            visible: Pointer.inside
            x: 0
            y: Math.round(Pointer.y)
            width: rulers.band
            height: 1
            color: Lithic.sel
        }
    }

    Tick { unit: root.unit; x: Math.round(20 * root.unit); y: Math.round(20 * root.unit); opacity: root.chrome }
    Tick { unit: root.unit; x: root.width - width - Math.round(20 * root.unit); y: Math.round(20 * root.unit); atRight: true; opacity: root.chrome }
    Tick { unit: root.unit; x: Math.round(20 * root.unit); y: root.height - height - Math.round(20 * root.unit); atBottom: true; opacity: root.chrome }
    Tick {
        unit: root.unit
        x: root.width - width - Math.round(20 * root.unit)
        y: root.height - height - Math.round(20 * root.unit)
        atRight: true
        atBottom: true
        opacity: root.chrome
    }

    // the HUD: one line, every word on one baseline, centred on y = 36u
    Item {
        id: hud
        anchors.fill: parent
        opacity: root.chrome
        readonly property real midY: Math.round(36 * root.unit)
        // the shared baseline: where the 13u product name sits when centred on midY
        readonly property real base: Math.round(hud.midY - product.height / 2 + product.baselineOffset)

        RyokuMark {
            id: hudMark
            x: root.margin
            width: Math.round(20 * root.unit * 556 / 482)
            height: Math.round(20 * root.unit)
            y: Math.round(hud.midY - height / 2)
            ink: Lithic.fg
            accent: Lithic.sel
        }
        Label {
            id: product
            x: Math.round(hudMark.x + hudMark.width + 10 * root.unit)
            y: Math.round(hud.base - baselineOffset)
            text: "Ryoku " + Look.major
            typeRole: "body"
            ink: Lithic.fg
            font.pixelSize: Math.round(13 * root.unit)
            lineHeight: Math.round(18 * root.unit)
            elide: Text.ElideNone
        }
        Label {
            x: Math.round(product.x + product.width + 6 * root.unit)
            y: Math.round(hud.base - baselineOffset)
            visible: Look.codename.length > 0
            text: Look.codename
            typeRole: "body"
            ink: Lithic.fg2
            font.pixelSize: Math.round(13 * root.unit)
            lineHeight: Math.round(18 * root.unit)
            elide: Text.ElideNone
        }

        // right: 新紀元 Shinkigen, Exit, the dry run badge, the timecode, right to left
        Label {
            id: timecode
            visible: root.ambient && root._started
            x: root.width - root.margin - width
            y: Math.round(hud.base - baselineOffset)
            text: root.timecode
            typeRole: "monoSm"
            numeric: true
            ink: Lithic.fg3
            font.pixelSize: Math.max(8, Math.round(10 * root.unit))
            lineHeight: Math.round(14 * root.unit)
            elide: Text.ElideNone
        }
        Item {
            id: dryBadge
            visible: Installer.dryRun
            readonly property real padX: Math.round(7 * root.unit)
            width: dryLabel.width + dryBadge.padX * 2
            height: Math.round(18 * root.unit)
            x: (timecode.visible ? timecode.x - Math.round(16 * root.unit) : root.width - root.margin) - width
            y: Math.round(hud.midY - height / 2)

            CutRect {
                anchors.fill: parent
                cut: LithicTokens.cut.token
                fill: "transparent"
                strokeWidth: 1
                strokeColor: Lithic.amber
            }
            Label {
                id: dryLabel
                x: dryBadge.padX
                // on the HUD's baseline, in the badge's own coordinates
                y: Math.round(hud.base - dryBadge.y - baselineOffset)
                text: T.tr("Dry run")
                typeRole: "monoSm"
                ink: Lithic.amber
                font.pixelSize: Math.max(8, Math.round(10 * root.unit))
                lineHeight: Math.round(14 * root.unit)
                elide: Text.ElideNone
            }
        }
        // Exit: a quiet word that opens the exit panel
        Tpl.AbstractButton {
            id: exitMark
            readonly property real rightEdge: dryBadge.visible ? dryBadge.x
                : timecode.visible ? timecode.x : root.width - root.margin
            enabled: root._started && root.chrome > 0.5
            x: Math.round(exitMark.rightEdge - (dryBadge.visible || timecode.visible ? 16 * root.unit : 0) - width)
            y: Math.round(hud.midY - height / 2)
            width: exitLabel.implicitWidth
            height: Math.round(22 * root.unit)
            hoverEnabled: true
            focusPolicy: Qt.StrongFocus
            Accessible.role: Accessible.Button
            Accessible.name: T.tr("Exit")
            onClicked: exitPanel.open()

            Magnet {
                label: T.tr("Exit")
                labelSide: "none"
            }

            contentItem: Item {}
            background: Item {}

            Label {
                id: exitLabel
                // on the HUD's baseline, in the button's own coordinates
                y: Math.round(hud.base - exitMark.y - baselineOffset)
                text: T.tr("Exit")
                typeRole: "body"
                ink: exitMark.hovered || exitMark.visualFocus || exitPanel.shown ? Lithic.fg : Lithic.fg2
                font.pixelSize: Math.round(12 * root.unit)
                lineHeight: Math.round(18 * root.unit)
                elide: Text.ElideNone
            }
        }
        Label {
            id: isoName
            x: Math.round(exitMark.x - 16 * root.unit - width)
            y: Math.round(hud.base - baselineOffset)
            text: Look.isoKanji + " " + Look.isoName
            typeRole: "body"
            ink: Lithic.fg2
            font.pixelSize: Math.round(12 * root.unit)
            lineHeight: Math.round(18 * root.unit)
            elide: Text.ElideNone
        }
    }

    // notices swell in at the top centre, under the HUD
    Item {
        id: noticeHost
        x: Math.round((root.width - width) / 2)
        y: Math.round(56 * root.unit)
        width: Math.min(LithicTokens.size.placardWidthMax * root.lithicScale, root.width * 0.4)
        height: Math.round(52 * root.unit)
    }

    // back: a quiet arrow at the top-left of the safe band
    Tpl.AbstractButton {
        id: backMark
        visible: root._started && root.index > 0 && !root.installing
        x: root.margin
        y: Math.round(root.safeTop - 40 * root.unit)
        width: Math.round(28 * root.unit)
        height: Math.round(28 * root.unit)
        opacity: root.chrome
        hoverEnabled: true
        focusPolicy: Qt.StrongFocus
        activeFocusOnTab: true
        Accessible.role: Accessible.Button
        Accessible.name: T.tr("Back")
        onClicked: root.back()

        readonly property real _sink: backMark.pressed ? 1 : 0

        Magnet {
            label: T.tr("Back")
        }

        background: Item {
            CutRect {
                id: backFace
                anchors.fill: parent
                cut: LithicTokens.cut.small + (backMark.pressed ? Lithic.pressCutGrow : 0)
                fill: Lithic.alpha(Lithic.fg, backMark.hovered ? LithicTokens.alpha.hoverPlane : 0)
                strokeWidth: 0
                ChiselColorBehavior on fill {
                    duration: backMark.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut
                }
            }
            FocusRing {
                x: -outset
                y: -outset
                width: parent.width + outset * 2
                height: parent.height + outset * 2
                cut: backFace.cut
                keyboardFocusVisible: backMark.visualFocus
            }
        }

        // an arrow drawn in hairlines, no icon font needed
        contentItem: Item {
            transform: Translate { y: backMark._sink * Lithic.pressSink }

            Item {
                id: arrow
                readonly property real len: Math.round(13 * root.unit)
                readonly property real head: Math.round(5 * root.unit)
                readonly property real stroke: Math.max(1, Math.round(1.25 * root.unit))
                readonly property color ink: backMark.hovered ? Lithic.fg : Lithic.fg2
                anchors.centerIn: parent
                width: arrow.len
                height: arrow.head * 2

                Rectangle {
                    x: 0
                    y: Math.round((arrow.height - height) / 2)
                    width: arrow.len
                    height: arrow.stroke
                    color: arrow.ink
                }
                Rectangle {
                    x: 0
                    y: arrow.height / 2 - height / 2
                    width: arrow.head * 1.414
                    height: arrow.stroke
                    color: arrow.ink
                    transformOrigin: Item.Left
                    rotation: -45
                }
                Rectangle {
                    x: 0
                    y: arrow.height / 2 - height / 2
                    width: arrow.head * 1.414
                    height: arrow.stroke
                    color: arrow.ink
                    transformOrigin: Item.Left
                    rotation: 45
                }
            }
        }
    }

    // Continue: the gold seal at the bottom right of the safe band
    Plaque {
        id: seal
        readonly property string label: {
            if (root.page && typeof root.page.nextLabel === "string" && root.page.nextLabel.length > 0)
                return root.page.nextLabel;
            if (root.index === 0)
                return T.tr("Begin");
            if (root._skippable)
                return T.tr("Skip");
            if (root.index === root.doneIndex)
                return T.tr("Restart");
            return T.tr("Continue");
        }
        x: Math.round(root.width - root.margin - width)
        y: Math.round(root.safeBottom + 8 * root.unit)
        kind: "gold"
        text: seal.label
        visible: root._started && !root._ownsNext && root.index !== root.installingIndex
        opacity: root.chrome
        enabled: root.canNext
        activeFocusOnTab: true
        onClicked: root.next()

        Magnet {
            label: seal.label
            // the seal's own words name it
            labelSide: "none"
        }
    }

    // the one line beside the seal: why Continue waits, or what the machine is doing
    Item {
        id: hintRow
        readonly property string text: {
            if (Installer.bridgeError.length > 0)
                return Installer.bridgeError;
            if (!Installer.ready)
                return Installer.factsError.length > 0 ? Installer.factsError : T.tr("Reading this machine…");
            return root.blockNext ? root.nextHint : "";
        }
        readonly property real rightEdge: seal.visible ? seal.x - Math.round(20 * root.unit) : root.width - root.margin
        readonly property real gap: Math.round(8 * root.unit)
        readonly property real markWidth: waiting.visible ? waiting.width + hintRow.gap : 0
        // the words' own width plus the waiting mark, capped by the room left of the seal
        // (the right half of the screen)
        readonly property real room: Math.max(0, hintRow.rightEdge - root.width * 0.5)
        visible: root._started && hintRow.text.length > 0 && root.index !== root.installingIndex
        width: Math.min(hintLabel.implicitWidth + hintRow.markWidth, hintRow.room)
        height: Math.max(hintLabel.height, waiting.height)
        x: Math.round(hintRow.rightEdge - width)
        y: Math.round(seal.y + seal.height / 2 - height / 2)
        opacity: root.chrome

        Label {
            id: hintLabel
            x: hintRow.width - width
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, Math.min(implicitWidth, hintRow.width - hintRow.markWidth))
            text: hintRow.text
            typeRole: "monoSm"
            ink: root.blockNext || Installer.bridgeError.length > 0 ? Lithic.fg2 : Lithic.fg3
            font.pixelSize: Math.max(8, Math.round(10 * root.unit))
            horizontalAlignment: Text.AlignRight
            elide: Text.ElideLeft
        }
        Working {
            id: waiting
            x: 0
            anchors.verticalCenter: parent.verticalCenter
            visible: !Installer.ready && Installer.bridgeError.length === 0
            active: visible
        }
    }

    // the credit line of the art on this panel: bottom right above the rod, left of the
    // seal, on a tight ground backing
    CutRect {
        readonly property real pad: Math.round(5 * root.unit)
        visible: credit.text.length > 0 && credit.contentWidth > 0 && !hintRow.visible
        x: Math.round(credit.x + credit.width - credit.contentWidth - pad)
        y: Math.round(credit.y - pad)
        width: Math.round(credit.contentWidth + pad * 2)
        height: Math.round(credit.contentHeight + pad * 2)
        cut: LithicTokens.cut.token
        fill: Qt.rgba(Lithic.ground.r, Lithic.ground.g, Lithic.ground.b, 1)
        strokeWidth: 0
        opacity: credit.opacity
    }
    Label {
        id: credit
        readonly property real rightEdge: seal.visible ? seal.x - Math.round(24 * root.unit) : root.width - root.margin
        visible: !hintRow.visible
        x: Math.round(credit.rightEdge - width)
        y: Math.round(seal.y + seal.height / 2 - height / 2)
        width: Math.max(0, Math.min(Math.round(root.width * 0.34), credit.rightEdge - root.width * 0.4))
        horizontalAlignment: Text.AlignRight
        text: Look.credit(root.art)
        typeRole: "monoSm"
        ink: Lithic.fg3
        font.pixelSize: Math.max(8, Math.round(9 * root.unit))
        opacity: root.chrome * (root._panning ? 0 : 1)
        elide: Text.ElideRight
        Behavior on opacity { NumberAnimation { duration: Lithic.duration(230) } }
    }

    // ───────────── the rod ─────────────

    // one hairline across the bottom with a liquid drop per chapter; the visited chapters
    // join into a thread, a liquid head follows the camera through every pan, and during
    // the install the rod fills with liquid
    Item {
        id: rod
        anchors.fill: parent
        opacity: root.chrome

        // Item's own left/right are anchor lines, so the rod's ends take other names
        readonly property real startX: root.margin
        readonly property real endX: root.width - root.margin
        readonly property real pitch: (rod.endX - rod.startX) / Math.max(1, root.count - 1)
        readonly property real small: 6 * root.unit
        readonly property real big: 9 * root.unit
        readonly property real headL: 30 * root.unit
        readonly property real headT: 9 * root.unit
        // the install's measure is Installing's own (steps weighted by their real length,
        // sampled once a second under lite), so the rod and the page never disagree
        readonly property real pourTarget: {
            if (root.index === root.doneIndex || Installer.phase === "done")
                return 1;
            if (!root.installing)
                return 0;
            const p = root.page;
            if (p && typeof p.shownProgress === "number")
                return p.shownProgress;
            return Installer.progress;
        }

        function dropX(i) {
            return rod.startX + i * rod.pitch;
        }

        // the head's tail lags the camera, so a pan stretches it front first
        Chase {
            id: trail
            target: root.camPos
            // under lite the head does not stretch: one less animated blob through every pan
            rate: Look.lite ? 1000 : 7
        }
        Chase {
            id: pour
            target: rod.pourTarget
            // under lite the pour steps with the page's once-a-second measure, no easing
            rate: Look.lite ? 1000 : 3
        }

        Rectangle {
            x: Math.round(rod.startX)
            y: Math.round(root.rodY)
            width: Math.round(rod.endX - rod.startX)
            height: 1
            color: Lithic.vein
        }

        BlobGroup {
            id: rodLiquid
            color: Qt.rgba(Lithic.sel.r, Lithic.sel.g, Lithic.sel.b, 1)
            smoothing: Math.round(7 * root.unit)
            cutCorners: Lithic.shape.corner === "cut"
            borderWidth: 0
            shadowStrength: 0
            shadowSize: 0
        }

        // the visited chapters, joined into one liquid thread
        BlobRect {
            readonly property real _t: Math.max(1, 2 * root.unit)
            readonly property real _length: Math.max(0, root.visited * rod.pitch) * root._stemIn
            group: rodLiquid
            x: rod.startX
            y: root.rodY - _t / 2
            width: _length > 1 ? _length : 0
            height: _length > 1 ? _t : 0
            topLeftRadius: _t / 2
            topRightRadius: _t / 2
            bottomLeftRadius: _t / 2
            bottomRightRadius: _t / 2
            deformScale: 0
            sinks: false
        }

        // the install's pour: a thicker liquid running along the rod
        BlobRect {
            readonly property real _t: Math.round(6 * root.unit)
            readonly property real _length: pour.value * (rod.endX - rod.startX)
            group: rodLiquid
            x: rod.startX
            y: root.rodY - _t / 2
            width: _length > 1 ? _length : 0
            height: _length > 1 ? _t : 0
            topLeftRadius: _t / 2
            topRightRadius: _t / 2
            bottomLeftRadius: _t / 2
            bottomRightRadius: _t / 2
            deformScale: 0
            sinks: false
        }

        Repeater {
            model: root.count

            BlobRect {
                id: drop
                required property int index
                readonly property real _in: root._ease(root._dropsIn - drop.index)
                property real _size: (drop.index <= root.visited ? rod.big : rod.small) * drop._in
                group: rodLiquid
                x: rod.dropX(drop.index) - drop._size / 2
                y: root.rodY - drop._size / 2 - (1 - drop._in) * 26 * root.unit
                width: drop._size
                height: drop._size
                topLeftRadius: drop._size / 2
                topRightRadius: drop._size / 2
                bottomLeftRadius: drop._size / 2
                bottomRightRadius: drop._size / 2
                deformScale: 0
                sinks: false
                Behavior on _size {
                    enabled: root._dropsIn >= root.count
                    NumberAnimation {
                        duration: Lithic.duration(LithicTokens.motion.select)
                        easing.type: Easing.OutCubic
                    }
                }
            }
        }

        // the head: wherever the camera is, continuously, stretched by the pan's speed
        BlobRect {
            readonly property real _in: root._ease(root._dropsIn - root.index)
            readonly property real _from: Math.min(root.camPos, trail.value)
            readonly property real _span: Math.abs(root.camPos - trail.value) * rod.pitch
            group: rodLiquid
            x: rod.dropX(_from) - rod.headL / 2
            y: root.rodY - height / 2 - (1 - _in) * 26 * root.unit
            width: (rod.headL + _span) * (_in > 0 ? 1 : 0)
            height: rod.headT * _in
            topLeftRadius: rod.headT / 2
            topRightRadius: rod.headT / 2
            bottomLeftRadius: rod.headT / 2
            bottomRightRadius: rod.headT / 2
            deformScale: 0.0004
            sinks: false
        }

        // the chapter numbers under the chapter drops
        Repeater {
            model: root.chapterCount

            Label {
                required property int index
                x: Math.round(rod.dropX(index) - width / 2)
                y: Math.round(root.rodY + 10 * root.unit)
                text: root._two(index + 1)
                typeRole: "monoSm"
                numeric: true
                ink: index === root.index ? Lithic.fg : index <= root.visited ? Lithic.fg2 : Lithic.fg3
                font.pixelSize: Math.max(8, Math.round(9 * root.unit))
                elide: Text.ElideNone
            }
        }

        // each drop is a control: hover names it through the Reticle, a click on a visited
        // one pans there
        Repeater {
            model: root.count

            Item {
                id: hit
                required property int index
                readonly property bool tappable: hit.index <= root.visited && hit.index !== root.index
                    && !root.installing && hit.index <= root.reviewIndex

                x: Math.round(rod.dropX(hit.index) - width / 2)
                y: Math.round(root.rodY - height / 2)
                width: Math.round(Math.min(rod.pitch * 0.8, 36 * root.unit))
                height: Math.round(26 * root.unit)

                Magnet {
                    label: root._two(hit.index + 1) + "  " + String(root.pageTitles[hit.index] || "")
                    // over the rod, where nothing else stands
                    labelSide: "above"
                    cursorShape: hit.tappable ? Qt.PointingHandCursor : Qt.ArrowCursor
                }
                TapHandler {
                    enabled: hit.tappable
                    onTapped: root.go(hit.index)
                }
            }
        }
    }

    Component {
        id: noticeComponent

        Placard {
            id: card
            autoDismiss: true
            width: Math.max(0, noticeHost.width)
            height: Math.max(0, Math.min(LithicTokens.size.placardHeight * root.lithicScale, noticeHost.height))
            x: 0
            y: 0
            onClosed: {
                if (root._notice === card)
                    root._notice = null;
                card.destroy();
            }
        }
    }

    // ───────────── the exit panel ─────────────

    // one row of the exit panel: a word, and on the right why it cannot be used now
    component ExitRow: Tpl.AbstractButton {
        id: row
        property real unit: 1
        property string detail: ""

        height: Math.round(34 * row.unit)
        hoverEnabled: true
        focusPolicy: Qt.StrongFocus
        Accessible.role: Accessible.Button
        Accessible.name: row.text
        Keys.onReturnPressed: row.clicked()
        Keys.onEnterPressed: row.clicked()

        Magnet {
            label: row.text
            labelSide: "none"
            cursorShape: row.enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
        }

        contentItem: Item {}
        background: CutRect {
            cut: LithicTokens.cut.small
            fill: Lithic.alpha(Lithic.fg, row.enabled && (row.hovered || row.visualFocus)
                ? LithicTokens.alpha.hoverPlane : 0)
            strokeWidth: 0
        }

        Label {
            x: Math.round(10 * row.unit)
            anchors.verticalCenter: parent.verticalCenter
            text: row.text
            typeRole: "body"
            ink: row.enabled ? Lithic.fg : Lithic.fg3
            font.pixelSize: Math.round(13 * row.unit)
            elide: Text.ElideNone
        }
        Label {
            visible: row.detail.length > 0
            x: Math.round(row.width - width - 10 * row.unit)
            anchors.verticalCenter: parent.verticalCenter
            text: row.detail
            typeRole: "monoSm"
            ink: Lithic.fg3
            font.pixelSize: Math.max(8, Math.round(10 * row.unit))
            elide: Text.ElideNone
        }
    }

    // Exit from the HUD: the text installer, a shell, restart, power off. While an install
    // runs only cancelling it (a jasper hold) and closing; in a dry run every way out only
    // quits the preview, and nothing ever powers the machine
    FocusScope {
        id: exitPanel
        anchors.fill: parent
        property bool shown: false
        readonly property bool busy: Installer.phase === "running"
        readonly property bool watching: Installer.installRunning && !exitPanel.busy
        readonly property bool calm: !exitPanel.busy && !exitPanel.watching
        readonly property bool dry: Installer.dryRun
        readonly property real rowWidth: Math.round(300 * root.unit)

        visible: opacity > 0.01
        opacity: exitPanel.shown ? 1 : 0
        Behavior on opacity {
            NumberAnimation {
                duration: Lithic.duration(exitPanel.shown ? 160 : 120)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: exitPanel.shown ? root.curveEnter : root.curveExit
            }
        }

        function open() {
            exitPanel.shown = true;
            exitPanel.forceActiveFocus();
        }

        function close() {
            if (!exitPanel.shown)
                return;
            exitPanel.shown = false;
            const loader = root._loaders[root.index];
            if (loader && loader.item)
                loader.forceActiveFocus();
            else
                root.forceActiveFocus();
        }

        // the session acts on the code: 76 the text installer, 77 a shell
        function leave(code) {
            Qt.exit(code);
        }

        function power(action) {
            if (exitPanel.dry) {
                Qt.quit();
                return;
            }
            exitPanel.close();
            Installer.power(action);
        }

        Keys.onEscapePressed: exitPanel.close()

        // a click outside closes it
        MouseArea {
            anchors.fill: parent
            enabled: exitPanel.shown
            acceptedButtons: Qt.AllButtons
            onClicked: exitPanel.close()
        }

        CutRect {
            id: exitCard
            x: Math.round(root.width - root.margin - width)
            y: Math.round(56 * root.unit)
            width: exitColumn.width + Math.round(24 * root.unit)
            height: exitColumn.height + Math.round(24 * root.unit)
            cut: LithicTokens.cut.mid
            fill: {
                const c = Lithic.planes().card;
                return Qt.rgba(c.r, c.g, c.b, 1);
            }
            strokeWidth: 1
            strokeColor: Lithic.vein

            // clicks on the card stay on the card
            MouseArea {
                anchors.fill: parent
                acceptedButtons: Qt.AllButtons
            }

            Column {
                id: exitColumn
                x: Math.round(12 * root.unit)
                y: Math.round(12 * root.unit)
                width: exitPanel.rowWidth
                spacing: Math.round(2 * root.unit)

                Label {
                    x: Math.round(10 * root.unit)
                    height: Math.round(26 * root.unit)
                    verticalAlignment: Text.AlignVCenter
                    text: exitPanel.busy || exitPanel.watching
                        ? T.tr("Ryoku is installing")
                        : T.tr("Leave the installer")
                    typeRole: "body"
                    ink: Lithic.fg3
                    font.pixelSize: Math.round(12 * root.unit)
                    elide: Text.ElideNone
                }
                Label {
                    visible: exitPanel.dry && exitPanel.calm
                    x: Math.round(10 * root.unit)
                    width: exitPanel.rowWidth - Math.round(20 * root.unit)
                    text: T.tr("Dry run: each of these only closes the preview.")
                    typeRole: "monoSm"
                    ink: Lithic.amber
                    font.pixelSize: Math.max(8, Math.round(10 * root.unit))
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    bottomPadding: Math.round(6 * root.unit)
                }

                HoldButton {
                    visible: exitPanel.busy
                    width: exitPanel.rowWidth
                    unit: root.unit
                    tone: "jasper"
                    text: T.tr("Hold to cancel the install")
                    holdingText: T.tr("Keep holding to cancel")
                    doneText: T.tr("Cancelling")
                    onCompleted: {
                        Installer.cancel();
                        exitPanel.close();
                    }
                }

                ExitRow {
                    visible: exitPanel.calm
                    width: exitPanel.rowWidth
                    unit: root.unit
                    text: T.tr("Use the text installer")
                    onClicked: exitPanel.leave(76)
                }
                ExitRow {
                    visible: exitPanel.calm
                    width: exitPanel.rowWidth
                    unit: root.unit
                    text: T.tr("Open a shell")
                    onClicked: exitPanel.leave(77)
                }
                ExitRow {
                    width: exitPanel.rowWidth
                    unit: root.unit
                    text: T.tr("Restart")
                    enabled: exitPanel.calm
                    detail: exitPanel.calm ? "" : T.tr("Not while Ryoku installs")
                    onClicked: exitPanel.power("reboot")
                }
                ExitRow {
                    width: exitPanel.rowWidth
                    unit: root.unit
                    text: T.tr("Power off")
                    enabled: exitPanel.calm
                    detail: exitPanel.calm ? "" : T.tr("Not while Ryoku installs")
                    onClicked: exitPanel.power("poweroff")
                }
                Rectangle {
                    width: exitPanel.rowWidth
                    height: 1
                    color: Lithic.vein
                }
                ExitRow {
                    width: exitPanel.rowWidth
                    unit: root.unit
                    text: T.tr("Close")
                    onClicked: exitPanel.close()
                }
            }
        }
    }

    // ───────────── the reticle ─────────────

    Reticle {
        anchors.fill: parent
        unit: root.unit
        opacity: root.chrome
    }

    // ───────────── the start screen ─────────────

    // before the film: black ground, the small 力 and one line, breathing slowly
    Item {
        id: startScreen
        anchors.fill: parent
        visible: opacity > 0.01
        opacity: root._waiting ? 1 : 0
        Behavior on opacity {
            NumberAnimation {
                duration: Lithic.duration(230)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: root.curveExit
            }
        }

        property real breath: 1

        SequentialAnimation on breath {
            running: root._waiting && root.ambient
            loops: Animation.Infinite
            alwaysRunToEnd: false
            NumberAnimation { to: 0.4; duration: 1600; easing.type: Easing.InOutSine }
            NumberAnimation { to: 1; duration: 1600; easing.type: Easing.InOutSine }
        }

        RyokuMark {
            id: startMark
            width: Math.round(height * 556 / 482)
            height: Math.round(40 * root.unit)
            x: Math.round((root.width - width) / 2)
            y: Math.round(root.height / 2 - height - 14 * root.unit)
            ink: Lithic.fg
            accent: Lithic.sel
        }
        Label {
            x: Math.round((root.width - width) / 2)
            y: Math.round(root.height / 2 + 14 * root.unit)
            text: T.tr("Press Enter to start")
            typeRole: "body"
            inkRole: "fg2"
            font.pixelSize: Math.round(13 * root.unit)
            elide: Text.ElideNone
            opacity: Lithic.reduceMotion ? 1 : startScreen.breath
        }
    }

    // ───────────── the intro ─────────────

    // holds the keys while the film plays, so only Escape skips it (the film would skip on
    // any key); it passes every key on to the frame's own handler
    Item {
        id: filmKeys
        Keys.onPressed: event => {
            event.accepted = false;
        }
    }

    // the opening film, once per session, destroyed when it ends
    Loader {
        id: introLoader
        anchors.fill: parent
        active: false
        source: Qt.resolvedUrl("parts/Intro.qml")

        onLoaded: {
            const film = introLoader.item;
            film.finished.connect(root._afterIntro);
            // skipped before it could start: it never begins
            if (root._skipRequested || root._introDone) {
                root._afterIntro();
                return;
            }
            if ("unit" in film)
                film.unit = root.unit;
            if ("field" in film)
                film.field = dotField;
            if ("software" in film)
                film.software = root.software;
            root._introStarted = true;
            film.start();
            // the film takes the keys in start(); the frame keeps them, so Enter does not
            // skip what the reader is reading
            filmKeys.forceActiveFocus();
        }
        onStatusChanged: {
            // no intro to play: straight to the scroll
            if (introLoader.status === Loader.Error)
                root._afterIntro();
        }
    }
}
