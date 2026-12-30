pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import QtQml.Models
import Quickshell
import Quickshell.Io
import Ryoku.Ui
import Ryoku.Ui.Singletons
import shell.services

// Prefer per-keyboard compositor flags on a bound Caps/Num press and an LED
// read on Scroll. Providers without the locks verb use passive LED reads for
// all five keys. Fn/Win always use LEDs because they may send no key event.
Singleton {
    id: root

    // name -> {caps, num} from the last devices read. A press publishes the
    // keyboard whose flag flipped, then replaces this snapshot.
    property var boardState: ({})
    property var scrollState: ({})
    property bool ledFallback: false
    property var lastLedNotice: ({})
    property var fallbackLedState: ({})
    property bool rescanLeds: false
    property double ledSettleUntil: 0
    readonly property string ledDir: "/sys/class/leds"
    readonly property var ledKeys: ledFallback ? ["caps", "num", "scroll", "fn", "win"] : ["fn", "win"]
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

    // One press asks for one readout. Scroll Lock reads the LED, Caps and Num
    // read the compositor. Wait briefly for the key to change the state.
    function request(key) {
        if (key === "scroll") {
            if (root.ledFallback)
                return;
            if (scrollProbe.seeding || scrollProbe.running || scrollDelay.running)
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
        let boards = null;
        try {
            boards = JSON.parse(text)?.keyboards;
        } catch (error) {}
        // A later bound press can re-establish native state if startup raced the provider.
        if (lockProbe.seeding || root.ledFallback) {
            const wasFallback = root.ledFallback;
            root.ledFallback = !Array.isArray(boards) || !boards.some(board => board?.name
                && (root.flag(board, "caps") !== null || root.flag(board, "num") !== null));
            if (!root.ledFallback)
                root.remember(boards);
            if (wasFallback && !root.ledFallback && !scrollProbe.running) {
                scrollProbe.seeding = true;
                scrollProbe.running = true;
            }
            if (lockProbe.seeding || wasFallback !== root.ledFallback)
                ledScan.running = true;
            lockProbe.seeding = false;
            Qt.callLater(root.next);
            return;
        }
        if (!Array.isArray(boards))
            boards = [];
        const hits = boards.length > 0 ? root.toggled(boards, lockProbe.key) : [];
        if (hits.length > 0) {
            if (boards.length > 0)
                root.remember(boards, lockProbe.key, true);
            root.attempts = 0;
            root.announce(lockProbe.key, root.choose(hits).on);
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
            root.announce(lockProbe.key, root.choose(fresh).on);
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
            root.announce("scroll", changed[changed.length - 1]);
        } else if (!seeded && names.length === 1) {
            root.scrollAttempts = 0;
            root.announce("scroll", now[names[0]]);
        } else if (root.scrollAttempts < 5 && names.length > 0) {
            root.scrollAttempts += 1;
            scrollDelay.restart();
            return;
        } else if (names.length === 1) {
            root.scrollAttempts = 0;
            root.announce("scroll", now[names[0]]);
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

    ListModel { id: ledNames }
    Process {
        id: ledScan
        workingDirectory: root.ledDir
        command: ["sh", "-c",
            'base=$PWD; for key do for led in *::"$key"lock; do'
                + ' if [ -r "$led/brightness" ] && cd -P "./$led"; then'
                + ' value=; case "$key" in caps|num|scroll) read -r value < brightness || value=;; esac;'
                + ' printf "%s\\t%s\\t%s\\t%s\\n" "$led" "$PWD" "$key" "$value";'
                + ' cd "$base" || exit 1; fi; done; done',
            "lock-leds", ...root.ledKeys]
        stdout: StdioCollector {
            id: ledList
            onStreamFinished: {
                const seen = new Map();
                const state = {};
                const unreadable = new Set();
                for (const line of ledList.text.split("\n").filter(Boolean)) {
                    const [name, path, key, value] = line.split("\t");
                    seen.set(name, path);
                    if (!root.ledFallback || key === "fn" || key === "win")
                        continue;
                    if (!/^\d+$/.test(value))
                        unreadable.add(key);
                    else
                        state[key] = state[key] || Number(value) > 0;
                }
                for (const key of unreadable)
                    delete state[key];

                // Follow the device instance, not a class link that a new device can reuse.
                let topologyChanged = false;
                for (let i = ledNames.count - 1; i >= 0; --i) {
                    const led = ledNames.get(i);
                    if (seen.get(led.fileName) !== led.devicePath) {
                        ledNames.remove(i);
                        topologyChanged = true;
                    } else
                        seen.delete(led.fileName);
                }
                for (const [name, path] of seen)
                    ledNames.append({ fileName: name, devicePath: path });

                const previous = root.fallbackLedState;
                const now = Date.now();
                if (topologyChanged || seen.size > 0) {
                    // shortcut: allow 450 ms after a keyboard changes for its LEDs to settle; use device events if enumeration takes longer.
                    root.ledSettleUntil = now + 450;
                } else if (now >= root.ledSettleUntil) {
                    for (const [key, on] of Object.entries(state)) {
                        if (!(key in previous) || previous[key] === on)
                            continue;
                        root.announce(key, on);
                    }
                }
                root.fallbackLedState = state;
            }
        }
    }
    // shortcut: sysfs hotplug does not notify file watchers; rescan periodically until a device event feed is available here.
    Timer {
        interval: root.ledFallback ? 3000 : 30000
        repeat: true
        running: true
        onTriggered: if (!ledScan.running) ledScan.running = true
    }

    Instantiator {
        id: leds
        model: ledNames
        delegate: FileView {
            id: led
            required property string fileName
            required property string devicePath
            readonly property string key: fileName.split("::").pop().slice(0, -4)
            property var previous: null
            path: devicePath + "/brightness"
            preload: true
            printErrors: false
            onLoadFailed: led.previous = null
            onLoaded: {
                if (!root.ledKeys.includes(led.key))
                    return;
                const value = led.text().trim();
                if (!/^\d+$/.test(value))
                    return;
                const on = Number(value) > 0;
                const changed = led.previous !== null && led.previous !== on;
                led.previous = on;
                if (!changed)
                    return;
                if (root.ledFallback && led.key !== "fn" && led.key !== "win") {
                    root.rescanLeds = true;
                    return;
                }
                // A seat may mirror the same lock change to several LEDs.
                const now = Date.now();
                const last = root.lastLedNotice[led.key];
                if (last && last.on === on && now - last.at < 50)
                    return;
                root.lastLedNotice[led.key] = { on: on, at: now };
                root.announce(led.key, on);
            }
        }
    }
    // Sysfs brightness does not emit file-change events. Read off-thread and
    // leave the sampling timer off when there are no matching LEDs.
    // shortcut: changes between samples can be missed; use native events if every press must be shown.
    Timer {
        interval: root.ledFallback ? 150 : 1000
        repeat: true
        running: leds.count > 0
        onTriggered: {
            if (!ledScan.running && root.rescanLeds) {
                root.rescanLeds = false;
                ledScan.running = true;
            }
            for (let i = 0; i < leds.count; ++i)
                leds.objectAt(i)?.reload();
        }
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
