pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Game Bar state: whether the command deck is up, which monitor it belongs to,
// the cards on screen, arrangement mode, and each card's saved spot and size.
Singleton {
    id: root

    readonly property var order: [
        "capture", "performance", "resources", "tasks",
        "media", "voice", "audio", "gallery",
        "tactical", "session"
    ]
    readonly property string defaultCard: "performance"

    function asList(value) {
        return Array.isArray(value) ? value : [];
    }

    // The strip shows the remembered set; closing it leaves only pinned cards.
    readonly property var visibleCards: {
        const out = [];
        const pinned = root.asList(root.pinned);
        const opened = root.open ? root.asList(root.opened) : [];
        for (let i = 0; i < root.order.length; i++) {
            const id = root.order[i];
            if (pinned.indexOf(id) !== -1 || opened.indexOf(id) !== -1)
                out.push(id);
        }
        return out;
    }

    function isPinned(id) {
        return root.asList(root.pinned).indexOf(id) !== -1;
    }

    function toggleCard(id) {
        const open = root.asList(root.opened).slice();
        const pinned = root.asList(root.pinned).slice();
        const listed = open.indexOf(id) !== -1 || pinned.indexOf(id) !== -1;
        if (listed) {
            root.opened = open.filter(x => x !== id);
            root.pinned = pinned.filter(x => x !== id);
            return;
        }
        root.opened = open.concat([id]);
    }

    function setPinned(id, on) {
        if (on === root.isPinned(id))
            return;
        const opened = root.asList(root.opened);
        const pinned = root.asList(root.pinned);
        if (!on && root.open && opened.indexOf(id) === -1)
            root.opened = opened.concat([id]);
        root.pinned = on ? pinned.concat([id])
            : pinned.filter(x => x !== id);
    }

    function togglePinned(id) {
        root.setPinned(id, !root.isPinned(id));
    }

    function unpinAll() {
        const pinned = root.asList(root.pinned);
        if (pinned.length === 0)
            return;
        if (root.open) {
            const opened = root.asList(root.opened).slice();
            for (let i = 0; i < pinned.length; i++) {
                if (opened.indexOf(pinned[i]) === -1)
                    opened.push(pinned[i]);
            }
            root.opened = opened;
        }
        root.pinned = [];
    }

    function closeCard(id) {
        root.opened = root.asList(root.opened).filter(x => x !== id);
        root.pinned = root.asList(root.pinned).filter(x => x !== id);
    }

    function positionFor(id) {
        const list = root.asList(root.layout);
        for (let i = 0; i < list.length; i++) {
            if (list[i] && list[i].id === id)
                return list[i];
        }
        return null;
    }

    function setLayout(list) {
        root.layout = list;
    }

    property var previousLayout: []
    property string previousArrangement: ""
    readonly property bool canUndoLayout: root.asList(root.previousLayout).length > 0

    function saveLayoutSnapshot() {
        const list = root.asList(root.layout);
        if (list.length === 0)
            return;
        const copy = [];
        for (let i = 0; i < list.length; i++) {
            if (list[i])
                copy.push(Object.assign({}, list[i]));
        }
        root.previousLayout = copy;
        root.previousArrangement = root.arrangement;
    }

    function restoreLayout() {
        if (!root.canUndoLayout)
            return false;
        const prev = root.previousLayout;
        const prevArr = root.previousArrangement;
        root.previousLayout = [];
        root.previousArrangement = "";
        if (prevArr.length > 0)
            root.arrangement = prevArr;
        root.layout = prev;
        return true;
    }

    function clearLayout() {
        root.layout = [];
    }

    function place(id, x, y, us) {
        const next = root.asList(root.layout).filter(e => e && e.id !== id);
        next.push({ id: id, x: Math.round(x), y: Math.round(y), us: us });
        root.layout = next;
    }

    function sizeFor(id) {
        const list = root.asList(root.sizes);
        for (let i = 0; i < list.length; i++) {
            if (list[i] && list[i].id === id)
                return list[i];
        }
        return null;
    }

    function resize(id, w, h) {
        const next = root.asList(root.sizes).filter(e => e && e.id !== id);
        next.push({ id: id, w: Math.round(w), h: Math.round(h) });
        root.sizes = next;
    }

    function openBar(mon) {
        if (root.open)
            return;
        root.monitor = mon && mon.length > 0 ? mon : (Wm.focusedOutput || root.monitor);
        root.open = true;
    }

    function closeBar() {
        root.open = false;
    }

    function toggleBar(mon) {
        if (root.open)
            root.closeBar();
        else
            root.openBar(mon);
    }

    FileView {
        id: file
        path: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku/gamebar.json"
        blockLoading: true
        printErrors: false
        atomicWrites: true
        onAdapterUpdated: writeAdapter()

        JsonAdapter {
            id: adapter
            property bool open: false
            property var pinned: []
            property var cards: []
            property var layout: []
            property var sizes: []
            property string monitor: ""
            property int resourceTab: 0
            property string arrangement: "wings"
        }
    }

    property alias open: adapter.open
    property alias pinned: adapter.pinned
    property alias opened: adapter.cards
    property alias layout: adapter.layout
    property alias sizes: adapter.sizes
    property alias monitor: adapter.monitor
    property alias resourceTab: adapter.resourceTab
    property alias arrangement: adapter.arrangement

    // Running SessionCard clock state kept in the singleton so closing/unpinning,
    // locking the screen, or taking a capture never resets or drops elapsed time.
    property int sessionMode: 0
    property bool swRunning: false
    property real swStartedAt: 0
    property real swBaseMs: 0
    property var swSplits: []
    property int swNextSplit: 1

    property bool cdRunning: false
    property real cdDeadlineMs: 0
    property int cdTargetMin: 30
    property real cdRemainMs: 30 * 60 * 1000

    function sessionElapsed(nowMs) {
        const now = typeof nowMs === "number" ? nowMs : Date.now();
        return root.swBaseMs + (root.swRunning ? Math.max(0, now - root.swStartedAt) : 0);
    }

    function sessionRemain(nowMs) {
        const now = typeof nowMs === "number" ? nowMs : Date.now();
        if (!root.cdRunning)
            return root.cdRemainMs;
        return Math.max(0, root.cdDeadlineMs - now);
    }

    function sessionSetMode(mode) {
        if (mode === root.sessionMode)
            return;
        const now = Date.now();
        if (root.swRunning) {
            root.swBaseMs = root.sessionElapsed(now);
            root.swRunning = false;
        }
        if (root.cdRunning) {
            root.cdRemainMs = root.sessionRemain(now);
            root.cdRunning = false;
        }
        root.sessionMode = mode;
    }

    function sessionToggle() {
        const now = Date.now();
        if (root.sessionMode === 0) {
            if (root.swRunning) {
                root.swBaseMs = root.sessionElapsed(now);
                root.swRunning = false;
            } else {
                root.swStartedAt = now;
                root.swRunning = true;
            }
        } else {
            if (root.cdRunning) {
                root.cdRemainMs = root.sessionRemain(now);
                root.cdRunning = false;
            } else {
                if (root.cdRemainMs <= 0)
                    root.cdRemainMs = root.cdTargetMin * 60 * 1000;
                root.cdDeadlineMs = now + root.cdRemainMs;
                root.cdRunning = true;
            }
        }
    }

    function sessionReset() {
        if (root.sessionMode === 0) {
            root.swRunning = false;
            root.swBaseMs = 0;
            root.swStartedAt = 0;
            root.swSplits = [];
            root.swNextSplit = 1;
        } else {
            root.cdRunning = false;
            root.cdDeadlineMs = 0;
            root.cdRemainMs = root.cdTargetMin * 60 * 1000;
        }
    }

    function sessionSplit() {
        if (root.sessionMode !== 0)
            return;
        const cur = root.sessionElapsed(Date.now());
        if (cur <= 0)
            return;
        const prev = root.swSplits.length > 0 ? root.swSplits[0].ms : 0;
        const entry = {
            n: root.swNextSplit,
            ms: cur,
            delta: cur - prev
        };
        root.swNextSplit++;
        root.swSplits = [entry].concat(root.swSplits).slice(0, 6);
    }

    function sessionPickMinutes(mins) {
        root.cdRunning = false;
        root.cdDeadlineMs = 0;
        root.cdTargetMin = mins;
        root.cdRemainMs = mins * 60 * 1000;
    }

    function sessionTick(nowMs) {
        if (root.cdRunning && root.sessionRemain(nowMs) <= 0) {
            root.cdRemainMs = 0;
            root.cdRunning = false;
        }
    }

    Component.onCompleted: {
        let saved = null;
        try {
            saved = JSON.parse(file.text() || "null");
        } catch (e) {
            saved = null;
        }
        if (saved && typeof saved === "object") {
            const lists = ["pinned", "cards", "layout", "sizes"];
            for (let i = 0; i < lists.length; i++) {
                if (Array.isArray(saved[lists[i]]))
                    adapter[lists[i]] = saved[lists[i]];
            }
            if ("cards" in saved)
                return;
        }
        const pinned = root.asList(root.pinned);
        root.opened = pinned.length > 0 ? pinned.slice() : [root.defaultCard];
        file.writeAdapter();
    }
}
