import QtQuick
import Quickshell
import Quickshell.Io

// What the seat probes share: the checks, the scripted steps, screenshots, and a
// watch on every hand-over of a part between the desktop and its window.
ShellRoot {
    id: kit

    // returns the generator of steps to run
    property var plan: null
    property var seats: []
    property int deskSwaps: 0
    property var script: null
    property var waiting: null
    property int checks: 0
    property int failures: 0
    property var said: ({})

    function check(ok, label) {
        kit.checks += 1;
        if (!ok)
            kit.fail(label);
    }
    function fail(label) {
        if (kit.said[label])
            return;
        kit.said[label] = true;
        kit.failures += 1;
        console.log("SEAT-FAIL " + label);
    }
    function expect(until, label, ms) {
        return { until: until, deadline: Date.now() + (ms || 3000), label: label };
    }
    function pause(ms) {
        const end = Date.now() + ms;
        return { until: () => Date.now() >= end, deadline: end + 3000, label: "pause" };
    }
    function find(item, wanted) {
        if (!item)
            return null;
        if (wanted(item))
            return item;
        for (let i = 0; i < item.children.length; i++) {
            const hit = kit.find(item.children[i], wanted);
            if (hit)
                return hit;
        }
        return null;
    }
    function same(a, b) {
        return JSON.stringify(a) === JSON.stringify(b);
    }
    function away(r) {
        return !r.shows() && r.surface.active && r.surface.item !== null && r.surface.item.ready;
    }
    function home(r) {
        return r.shows() && !r.surface.active;
    }

    // Every change of hands is checked as it happens. `shows` says whether the
    // desktop draws the part, `changed` is the signal that it may have changed.
    function watch(seat, shows, changed) {
        let surface = null;
        for (let i = 0; i < seat.children.length; i++)
            if (seat.children[i].sourceComponent !== undefined)
                surface = seat.children[i];
        const r = { seat: seat, shows: shows, surface: surface, opened: 0, openedAt: 0,
                    childSwaps: 0, homeAt: 0, homeSwaps: 0, gone: false };
        surface.activeChanged.connect(() => {
            if (r.gone)
                return;
            if (surface.active) {
                r.opened += 1;
                r.openedAt = Date.now();
                r.childSwaps = 0;
                return;
            }
            kit.check(shows(), "the window closed while the desktop was not drawing the part");
            const since = r.homeSwaps, at = r.homeAt;
            Qt.callLater(() => kit.check(kit.deskSwaps - since >= 2 || Date.now() - at >= 900,
                "the window closed before the desktop had shown the part again, after "
                + (kit.deskSwaps - since) + " frames"));
        });
        surface.loaded.connect(() => surface.item.window.frameSwapped.connect(() => r.childSwaps += 1));
        changed.connect(() => {
            if (r.gone)
                return;
            if (shows()) {
                r.homeAt = Date.now();
                r.homeSwaps = kit.deskSwaps;
                return;
            }
            const item = surface.item;
            kit.check(item !== null && item.shown && item.window.visible,
                      "the part belongs to neither surface");
            Qt.callLater(() => kit.check(r.childSwaps >= 2,
                "the desktop let go before the window had presented the part, after "
                + r.childSwaps + " frames"));
        });
        kit.seats = kit.seats.concat([r]);
        return r;
    }

    function* shot(name) {
        grab.command = ["sh", "-c",
            'd="$1/.$2" && mkdir -p "$d" && cd "$d" && XDG_PICTURES_DIR="$d" weston-screenshooter && mv "$d"/*.png "$1/$2.png"',
            "sh", Quickshell.env("PROBE_SHOTS"), name];
        grab.running = true;
        yield kit.expect(() => !grab.running, "screenshot " + name, 10000);
    }
    Process { id: grab }

    // and between the changes, sampled
    Timer {
        interval: 1
        repeat: true
        running: true
        onTriggered: {
            for (const r of kit.seats) {
                if (r.shows())
                    continue;
                const item = r.surface.item;
                if (!(r.surface.active && item !== null && item.shown && item.window.visible))
                    kit.fail("sampled: the part belongs to neither surface");
            }
        }
    }

    Timer {
        interval: 15
        repeat: true
        running: true
        onTriggered: {
            if (kit.script === null)
                kit.script = kit.plan();
            if (kit.waiting !== null) {
                const met = kit.waiting.until();
                if (!met && Date.now() < kit.waiting.deadline)
                    return;
                kit.check(met, "timed out: " + kit.waiting.label);
                kit.waiting = null;
                if (!met) {
                    kit.finish();
                    return;
                }
            }
            let next;
            try {
                next = kit.script.next();
            } catch (error) {
                kit.fail("a step threw: " + error);
                kit.finish();
                return;
            }
            if (next.done)
                kit.finish();
            else
                kit.waiting = next.value;
        }
    }
    function finish() {
        console.log("SEAT-DONE " + kit.checks + " checks, " + kit.failures + " failures");
        kit.script = { next: () => ({ done: false, value: kit.pause(60000) }) };
        Qt.quit();
    }
}
