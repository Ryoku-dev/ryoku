pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui
import Ryoku.Ui.Singletons
import shell.services

// Caps Lock and Num Lock are xkb locks. The bound key asks this service on the
// press and it reads `ryoku wm locks`, which names every keyboard. The layout
// keyboard is often not the one that received the key, and it can keep Num
// Lock on forever, so reading it draws "On" for both presses. The keyboard
// whose flag changed is the one the key actually toggled.
// Scroll Lock, Win Lock and Fn Lock are not compositor locks at all. Their only
// observable state is the keyboard's LED class entry, so each is read from
// /sys/class/leds where the firmware exposes `*::scrolllock`, `*::winlock` or
// `*::fnlock`. A keyboard with no such LED shows nothing for that key, which is
// the honest answer rather than a pop-up that may describe the wrong state.
//
// The sysfs read has no wakeup: sysfs attributes do not emit inotify events, so
// Fn and Win Lock (which usually send no key event either) are polled. With no
// such LED the poll waits longer and looks again, so a keyboard connected later
// is still seen. Scroll Lock does send a key, so it is read on the key instead
// of on a timer. Each LED is kept per keyboard, so one device cannot speak for
// another.
Singleton {
    id: root

    // key -> last announced state. A value that never appeared yet announces
    // the first read, so a deferred probe cannot leave the OSD one press behind.
    property var lockState: ({})
    // name -> {caps, num} from the last devices read. A press publishes the
    // keyboard whose flag flipped, then replaces this snapshot.
    property var boardState: ({})
    property var scrollState: ({})
    property var ledState: ({})
    property int attempts: 0
    property int scrollAttempts: 0
    property string queued: ""
    property bool queuedScroll: false

    function flag(board, key) {
        const raw = key === "caps" ? board.capsLock : board.numLock;
        if (raw === true || raw === 1 || raw === "true")
            return true;
        if (raw === false || raw === 0 || raw === "false")
            return false;
        return null;
    }

    // only is "caps" or "num" when this read answered that key. The other flag
    // stays as it was, so a second press still sees its own change. A keyboard
    // with no snapshot is left out of a retry, so the press can still see that
    // it had no baseline. adopt stores that keyboard once the press is decided.
    function remember(boards, only, adopt) {
        const prevAll = root.boardState || {};
        const next = {};
        for (let i = 0; i < boards.length; ++i) {
            const board = boards[i];
            if (!board || !board.name)
                continue;
            const had = !!prevAll[board.name];
            const prev = prevAll[board.name] || { caps: false, num: false };
            const caps = root.flag(board, "caps");
            const num = root.flag(board, "num");
            if (!had) {
                if (only !== undefined && adopt !== true)
                    continue;
                next[board.name] = { caps: caps === true, num: num === true };
                continue;
            }
            next[board.name] = {
                caps: only === "num" ? prev.caps : caps === true,
                num: only === "caps" ? prev.num : num === true
            };
        }
        root.boardState = next;
    }

    // Keyboards whose caps or num bit flipped since the last snapshot.
    function toggled(boards, key) {
        const hits = [];
        for (let i = 0; i < boards.length; ++i) {
            const board = boards[i];
            if (!board || !board.name)
                continue;
            const prev = root.boardState[board.name];
            if (!prev)
                continue;
            const now = root.flag(board, key);
            if (now === null)
                continue;
            const was = key === "caps" ? prev.caps : prev.num;
            if (was !== now)
                hits.push({
                    on: now,
                    main: board.main === true
                });
        }
        return hits;
    }

    // A keyboard connected after the snapshot. Its current flag is the press
    // once no keyboard we already knew has changed.
    function unseen(boards, key) {
        const hits = [];
        for (let i = 0; i < boards.length; ++i) {
            const board = boards[i];
            if (!board || !board.name || root.boardState[board.name])
                continue;
            const now = root.flag(board, key);
            if (now === null)
                continue;
            hits.push({
                on: now,
                main: board.main === true
            });
        }
        return hits;
    }

    function choose(hits) {
        let chosen = hits[0];
        for (let i = 1; i < hits.length; ++i) {
            if (hits[i].main)
                chosen = hits[i];
        }
        return chosen;
    }

    function announce(key, on) {
        let text = "";
        switch (key) {
        case "caps":
            text = on ? I18n.tr("Caps Lock On") : I18n.tr("Caps Lock Off");
            break;
        case "num":
            text = on ? I18n.tr("Num Lock On") : I18n.tr("Num Lock Off");
            break;
        case "scroll":
            text = on ? I18n.tr("Scroll Lock On") : I18n.tr("Scroll Lock Off");
            break;
        case "win":
            text = on ? I18n.tr("Win Lock On") : I18n.tr("Win Lock Off");
            break;
        default:
            text = on ? I18n.tr("Fn Lock On") : I18n.tr("Fn Lock Off");
            break;
        }
        OsdFeed.showLock(text, key + "-lock");
    }

    // A key press always draws the state it just set. The poller is the only
    // caller that stays quiet when nothing changed.
    function publish(key, on) {
        if (on === 1 || on === "true")
            on = true;
        else if (on === 0 || on === "false")
            on = false;
        if (typeof on !== "boolean")
            return;
        root.lockState[key] = on;
        root.announce(key, on);
    }

    // One press asks for one readout. Scroll Lock reads the LED, Caps and Num
    // read the compositor. The bind fires on the press: Hyprland does not
    // deliver a release for Caps Lock, so a release bind never runs. The read
    // waits briefly so the xkb flag has flipped before it is published.
    function request(key) {
        if (key === "scroll") {
            if (scrollProbe.running || scrollDelay.running)
                root.queuedScroll = true;
            else {
                root.queuedScroll = false;
                scrollDelay.restart();
            }
            return;
        }
        if (key !== "caps" && key !== "num")
            return;
        if (lockProbe.running || lockDelay.running || lockProbe.seeding) {
            // a second tap inside one probe is not dropped
            root.queued = key;
            return;
        }
        root.attempts = 0;
        lockProbe.key = key;
        lockDelay.restart();
    }

    function next() {
        const key = root.queued;
        root.queued = "";
        if (key !== "")
            root.request(key);
        else if (root.queuedScroll)
            root.request("scroll");
    }

    // Seed on the first sight so a poll that starts mid-session does not pop a
    // readout for a state the user never changed.
    function applyLed(dev, key, on) {
        const id = dev + " " + key;
        const prev = root.ledState || {};
        if (prev[id] === on)
            return;
        const known = id in prev;
        const next = {};
        for (const name in prev)
            next[name] = prev[name];
        next[id] = on;
        root.ledState = next;
        if (known)
            root.announce(key, on);
    }

    function readLeds(text) {
        const lines = String(text || "").trim().split("\n");
        let found = false;
        for (const line of lines) {
            const parts = line.trim().split(" ");
            if (parts.length < 3)
                continue;
            found = true;
            const on = parts[parts.length - 1] === "1";
            const key = parts[parts.length - 2];
            const dev = parts.slice(0, parts.length - 2).join(" ");
            root.applyLed(dev, key, on);
        }
        // none right now: look again later, a keyboard may be connected
        ledTimer.interval = found ? 1000 : 30000;
    }

    // Caps and Num. The collector is read from the stream finish, which is the
    // buffer for this run; onExited can still be holding the previous one.
    Process {
        id: lockProbe
        property string key: "caps"
        property bool seeding: false
        command: ["ryoku", "wm", "locks"]
        stdout: StdioCollector {
            id: lockOut
            onStreamFinished: root.readBoards(lockOut.text)
        }
    }

    function readBoards(text) {
        let boards = [];
        try {
            const devices = JSON.parse(text);
            boards = (devices && devices.keyboards) || [];
        } catch (error) {
            boards = [];
        }
        if (lockProbe.seeding) {
            if (boards.length > 0)
                root.remember(boards);
            lockProbe.seeding = false;
            Qt.callLater(root.next);
            return;
        }
        const hits = boards.length > 0 ? root.toggled(boards, lockProbe.key) : [];
        if (hits.length > 0) {
            if (boards.length > 0)
                root.remember(boards, lockProbe.key, true);
            root.attempts = 0;
            root.publish(lockProbe.key, root.choose(hits).on);
            Qt.callLater(root.next);
            return;
        }
        // The flag has not flipped yet. Look again, and do not store a
        // keyboard that still has no baseline. A read that shows no change
        // is left unannounced, rather than inventing the other state.
        if (root.attempts < 5 && boards.length > 0) {
            root.remember(boards, lockProbe.key, false);
            root.attempts += 1;
            lockDelay.restart();
            return;
        }
        const fresh = boards.length > 0 ? root.unseen(boards, lockProbe.key) : [];
        if (boards.length > 0)
            root.remember(boards, lockProbe.key, true);
        root.attempts = 0;
        if (fresh.length > 0)
            root.publish(lockProbe.key, root.choose(fresh).on);
        Qt.callLater(root.next);
    }

    Component.onCompleted: {
        lockProbe.seeding = true;
        lockProbe.running = true;
        scrollProbe.seeding = true;
        scrollProbe.running = true;
    }
    Timer {
        id: lockDelay
        interval: 80
        onTriggered: if (!lockProbe.running) lockProbe.running = true
    }

    // Scroll Lock: the kernel owns the LED; the key only tells us when to look.
    function readScroll(text) {
        const now = {};
        const lines = String(text || "").trim().split("\n");
        for (let i = 0; i < lines.length; ++i) {
            const parts = lines[i].trim().split(" ");
            if (parts.length < 2)
                continue;
            const on = parts[parts.length - 1] === "1";
            const dev = parts.slice(0, parts.length - 1).join(" ");
            now[dev] = on;
        }
        const names = Object.keys(now);
        const changed = [];
        for (let j = 0; j < names.length; ++j) {
            const name = names[j];
            if (name in root.scrollState && root.scrollState[name] !== now[name])
                changed.push(now[name]);
        }
        const seeded = Object.keys(root.scrollState).length > 0;
        root.scrollState = now;
        if (scrollProbe.seeding) {
            scrollProbe.seeding = false;
            if (root.queuedScroll) {
                root.queuedScroll = false;
                scrollDelay.restart();
            }
            return;
        }
        if (changed.length > 0) {
            root.scrollAttempts = 0;
            root.publish("scroll", changed[changed.length - 1]);
        } else if (!seeded && names.length === 1) {
            root.scrollAttempts = 0;
            root.publish("scroll", now[names[0]]);
        } else if (root.scrollAttempts < 5 && names.length > 0) {
            root.scrollAttempts += 1;
            scrollDelay.restart();
            return;
        } else if (names.length === 1) {
            root.scrollAttempts = 0;
            root.publish("scroll", now[names[0]]);
        } else
            root.scrollAttempts = 0;
        if (root.queuedScroll) {
            root.queuedScroll = false;
            scrollDelay.restart();
        }
    }

    Process {
        id: scrollProbe
        property bool seeding: false
        command: ["sh", "-c",
            "for f in /sys/class/leds/*::scrolllock/brightness; do [ -f \"$f\" ] || continue; d=${f%/brightness}; d=${d##*/}; d=${d%%::*}; printf '%s %s\\n' \"$d\" \"$(cat \"$f\" 2>/dev/null)\"; done"]
        stdout: StdioCollector {
            id: scrollOut
            onStreamFinished: root.readScroll(scrollOut.text)
        }
    }
    Timer {
        id: scrollDelay
        interval: 80
        onTriggered: if (!scrollProbe.running) scrollProbe.running = true
    }

    // Fn and Win Lock: no key event on most keyboards, so watch their LEDs.
    Process {
        id: ledPoll
        command: ["sh", "-c",
            "for f in /sys/class/leds/*::fnlock/brightness /sys/class/leds/*::winlock/brightness; do [ -f \"$f\" ] || continue; case \"$f\" in *::fnlock*) k=fn;; *::winlock*) k=win;; esac; d=${f%/brightness}; d=${d##*/}; d=${d%%::*}; printf '%s %s %s\\n' \"$d\" \"$k\" \"$(cat \"$f\" 2>/dev/null)\"; done"]
        stdout: StdioCollector { onStreamFinished: root.readLeds(this.text) }
    }
    Timer {
        id: ledTimer
        interval: 1000
        repeat: true
        running: true
        onTriggered: if (!ledPoll.running) ledPoll.running = true;
    }

    // The key bind calls this. A global shortcut id is captured when Hyprland
    // loads its config and goes stale when this shell restarts, so the key
    // does not go through one.
    BusIpcHandler {
        target: "lockkeys"
        function request(key: string): void {
            root.request(key);
        }
    }
}
