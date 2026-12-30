import QtQuick
import Quickshell
import "modules/visualizer" as Viz
import "modules/visualizer/Singletons"
import "modules/desktop" as Desk
import "modules/stage" as Stage
import "modules/stage/Singletons" as StageCfg

SeatProbe {
    id: probe
    plan: () => Quickshell.env("PROBE_SLOW") === "1" ? probe.slowSteps() : probe.steps()

    property bool detachable: false
    property bool demo: false
    property string covered: ""
    property Component coverPick: null
    property string cutUrl: Quickshell.env("PROBE_CUT")
    readonly property var lookA: ({ id: "viz-1", style: "bars", x: 0.1, y: 0.5, w: 0.5, h: 0.35,
                                    angle: 12, bloom: 0.8, idleWave: true, color: "#ff8800" })
    readonly property var lookB: ({ id: "viz-2", style: "bars", x: 0.55, y: 0.05, w: 0.35, h: 0.2,
                                    idleWave: true, color: "#44ccff" })
    function look(base, changes) {
        return Object.assign({}, base, changes);
    }
    // on top of lookA
    readonly property var lookOver: probe.look(probe.lookB, { x: 0.2, y: 0.55 })

    function field(view) {
        return probe.find(view, c => c.drawBands !== undefined);
    }
    function motion(view) {
        return probe.find(view, c => c.stepScope !== undefined);
    }
    function inWindow(rec, wanted) {
        return rec.surface.item ? probe.find(rec.surface.item.window.contentItem, wanted) : null;
    }
    function windowLook(rec) {
        return probe.inWindow(rec, c => c.drawn !== undefined && c.follows !== undefined);
    }
    function windowCover(rec) {
        return probe.inWindow(rec, c => c.settled !== undefined && c.live !== undefined);
    }
    function copyOf(cover) {
        return probe.find(cover, c => c.animT !== undefined && c.follows !== undefined);
    }

    // Whatever the window's own view paints on the screen has to be inside it.
    function unclipped(r, what) {
        if (!probe.away(r)) {
            probe.check(probe.home(r), what + ": the look is left half way");
            return;
        }
        const paint = probe.field(probe.windowLook(r)).paintRect, area = r.surface.item.area;
        const box = rect => [rect.x, rect.y, rect.width, rect.height].map(Math.round).join(",");
        probe.check(area.x <= Math.max(0, paint.x) && area.y <= Math.max(0, paint.y)
                    && area.x + area.width >= Math.min(desk.width, paint.x + paint.width)
                    && area.y + area.height >= Math.min(desk.height, paint.y + paint.height),
                    what + ": the window " + box(area) + " clips the look, which paints " + box(paint));
    }

    function rec(id) {
        return probe.seats.find(r => r.seat.instanceId === id);
    }
    function watchLook(seat) {
        const view = probe.find(seat, c => c !== seat && c.drawn !== undefined);
        probe.watch(seat, () => view.drawn, view.drawnChanged).view = view;
    }

    // The window's size and place follow the look, on the screen only.
    function geometry(r, what) {
        const item = r.surface.item, area = r.seat.area, paint = r.view.paintRect;
        probe.check(item.x === area.x && item.y === area.y && item.width === area.width
                    && item.height === area.height, what + ": the window is not where the look is");
        probe.check(item.window.width === area.width && item.window.height === area.height,
                    what + ": the window has another size than its container");
        probe.check(area.x >= 0 && area.y >= 0 && area.x + area.width <= desk.width
                    && area.y + area.height <= desk.height, what + ": the window leaves the screen");
        probe.check(area.x <= Math.max(0, paint.x) && area.y <= Math.max(0, paint.y)
                    && area.x + area.width >= Math.min(desk.width, paint.x + paint.width)
                    && area.y + area.height >= Math.min(desk.height, paint.y + paint.height),
                    what + ": the window clips the look");
        probe.check(area.width * area.height < desk.width * desk.height,
                    what + ": the window covers the whole screen");
    }

    // A desktop that barely draws (a screen going dark) shows too few frames for
    // the window to close in time: time ends the return, and the look still leaves.
    function* slowSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the slow desktop never drew", 20000);
        Config.list = [probe.lookA];
        Config.enabled = true;
        yield probe.expect(() => probe.seats.length === 1, "one seat", 20000);
        const a = probe.rec("viz-1");
        probe.detachable = true;
        yield probe.expect(() => probe.away(a), "leaves a slow desktop", 30000);
        const opens = a.opened;
        probe.detachable = false;
        probe.detachable = true;
        yield probe.expect(() => !a.surface.active, "a return waits on a desktop that barely draws", 2000);
        yield probe.expect(() => a.opened > opens && probe.away(a),
                           "a look allowed out again never left a slow desktop", 30000);
    }

    function* steps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        Config.list = [probe.lookA, probe.lookB];
        Config.enabled = true;
        yield probe.expect(() => probe.seats.length === 2, "two seats");
        let a = probe.rec("viz-1"), b = probe.rec("viz-2");

        // --- not allowed out ---
        yield probe.pause(700);
        probe.check(probe.home(a) && probe.home(b) && a.opened === 0 && b.opened === 0,
                    "a window opened although the desktop does not allow it");

        // --- leaving, asked of a desktop at rest so the wait is the seat's own ---
        yield probe.expect(() => probe.motion(a.view).idleSettled && probe.motion(b.view).idleSettled,
                           "the looks come to rest", 9000);
        yield probe.pause(300);
        Config.adaptive = true;
        const drive = probe.motion(a.view);
        drive.govSince = Date.now();
        drive.govTier = 1;
        probe.check(Config.activeGovTier === 1, "the desktop's view does not publish the governor tier");
        const asked = Date.now();
        probe.detachable = true;
        yield probe.expect(() => probe.away(a) && probe.away(b), "both looks leave");
        probe.check(a.openedAt - asked >= 390, "a window opened before the placement held still, after "
                    + (a.openedAt - asked) + " ms");
        probe.geometry(a, "leaving");
        probe.geometry(b, "leaving");
        probe.check(Config.activeGovTier === 1, "the window's view overwrote the governor tier");
        drive.govTier = 0;
        Config.adaptive = false;

        // --- the hidden view holds still while the window follows the motion ---
        const still = probe.field(a.view), beat = probe.motion(a.view);
        const shown = probe.field(probe.windowLook(a));
        const before = JSON.stringify([still.levels, still.fade, still.phase, still.energy]);
        const phase = beat.phase;
        Spectrum.levels = Array.from({ length: 128 }, (_, i) => 0.2 + 0.6 * (i % 7) / 7);
        Spectrum.silent = false;
        yield probe.pause(600);
        probe.check(beat.phase > phase + 0.2, "the desktop's view stopped driving the motion");
        probe.check(JSON.stringify([still.levels, still.fade, still.phase, still.energy]) === before,
                    "the hidden desktop view kept taking values");
        probe.check(!still.visible, "the desktop still draws a look its window shows");
        probe.check(shown.visible && probe.same(shown.levels, beat.levels) && shown.phase === beat.phase,
                    "the window's view does not show the desktop view's motion");
        probe.check(probe.motion(probe.windowLook(a)).active === false,
                    "the window's view runs a motion of its own");

        // --- returning ---
        probe.detachable = false;
        probe.check(a.view.drawn && still.visible, "the desktop did not take the look back at once");
        probe.check(probe.same(still.levels, beat.levels) && still.phase === beat.phase,
                    "the desktop's view came back with stale values");
        probe.check(a.surface.active && a.surface.item.shown,
                    "the window let go before the desktop could draw the look");
        yield probe.expect(() => probe.home(a) && probe.home(b), "the windows close after a return");
        Spectrum.silent = true;

        // --- quick back and forth ---
        const openedBefore = a.opened;
        for (let n = 0; n < 12; n++) {
            probe.detachable = n % 2 === 0;
            yield probe.pause(60);
        }
        probe.detachable = false;
        probe.check(a.opened === openedBefore, "a flickering permission opened a window");
        probe.detachable = true;
        yield probe.expect(() => probe.away(a) && probe.away(b), "leaves after the flicker");
        probe.detachable = false;
        probe.detachable = true;
        probe.check(a.view.drawn, "back and out in one turn: the desktop did not take the look back");
        yield probe.expect(() => probe.away(a) && probe.away(b),
                           "a look allowed out again never left again", 4000);
        for (const [gap, allowed] of [[20, false], [20, true], [20, false], [200, true],
                                      [20, false], [500, true]]) {
            probe.detachable = allowed;
            yield probe.pause(gap);
        }
        yield probe.expect(() => probe.away(a) && probe.away(b), "settles outside after back and forth", 4000);

        // --- moved while outside ---
        const held = a.surface.item.area, times = a.opened, others = b.opened;
        Config.list = [probe.look(probe.lookA, { y: 0.45 }), probe.lookB];
        probe.check(a.view.drawn, "a moved look stayed in its old window");
        probe.check(a.surface.item.area === held, "the window moved while it still showed the look");
        yield probe.expect(() => a.opened > times && probe.away(a), "the moved look never left again", 4000);
        probe.geometry(a, "moved");
        probe.check(b.opened === others && probe.away(b), "moving one look sent the other one home");

        // --- settings changed while outside: fewer, fatter bars bloom further ---
        Spectrum.silent = false;
        for (const [from, to] of [[{}, { bars: 16 }], [{ style: "line" }, {}]]) {
            const what = JSON.stringify(from) + " to " + JSON.stringify(to);
            probe.detachable = false;
            yield probe.expect(() => probe.home(a), what + ": home first");
            Config.list = [probe.look(probe.lookA, Object.assign({ y: 0.45 }, from)), probe.lookB];
            yield probe.pause(300);
            probe.detachable = true;
            yield probe.expect(() => probe.away(a), what + ": outside before the change", 5000);
            yield probe.pause(300);
            Config.list = [probe.look(probe.lookA, Object.assign({ y: 0.45 }, to)), probe.lookB];
            yield probe.pause(1500);
            probe.unclipped(a, what);
        }
        Spectrum.silent = true;
        Config.list = [probe.look(probe.lookA, { y: 0.45 }), probe.lookB];
        yield probe.expect(() => probe.away(a) && probe.away(b), "outside again as before", 5000);

        // --- with a cover ---
        probe.coverPick = sceneCover;
        probe.check(a.view.drawn, "a new cover did not send the look home first");
        yield probe.expect(() => probe.away(a) && probe.away(b) && probe.windowCover(a) !== null,
                           "leaves with its cover", 5000);
        probe.check(probe.windowCover(a).settled && probe.windowCover(a).live,
                    "a painting look's cover is not settled and live");

        // --- a cover that reloads ---
        const windows = a.opened;
        probe.cutUrl = "file:///nowhere/cut.png";
        yield probe.expect(() => a.view.drawn, "a reloading cover kept the look in its window");
        probe.check(a.surface.active && a.surface.item.shown,
                    "the look vanished from the window before the desktop had it");
        yield probe.expect(() => a.opened > windows && a.surface.item !== null,
                           "no new window waits for the cover", 4000);
        yield probe.pause(700);
        probe.check(a.view.drawn && !a.surface.item.shown && !a.surface.item.ready,
                    "a window showed the look before its cover could hide it");
        probe.cutUrl = Quickshell.env("PROBE_CUT2");
        yield probe.expect(() => probe.away(a) && probe.away(b),
                           "the look never left once its cover settled", 5000);

        // --- the cover's copies follow while the look paints, and hold when it is silent ---
        const original = stageLayers.itemAt(0);
        StageCfg.Config.parallax.idle = "float";
        yield probe.expect(() => Math.abs(original.shiftY) > 2, "the desktop's cut never drifts", 6000);
        let copy = probe.copyOf(probe.windowCover(a));
        probe.check(copy !== null && Math.abs(copy.shiftY - original.shiftY) < 0.01,
                    "the window's copy of the cut is not on the desktop's pixel");
        probe.check(copy.animT === 0, "the window's copy runs an idle clock of its own");
        // Only the desktop's layer is told where the pointer is.
        original.mouseNX = 1;
        yield probe.expect(() => original.shiftX > 20, "the desktop's cut never followed the pointer", 4000);
        yield probe.pause(200);
        probe.check(Math.abs(copy.shiftX - original.shiftX) < 0.01,
                    "the window's copy of the cut did not follow the pointer: " + copy.shiftX.toFixed(2)
                    + " for " + original.shiftX.toFixed(2));
        Config.list = [probe.look(probe.lookA, { y: 0.45, idleWave: false }), probe.lookB];
        yield probe.expect(() => !a.view.painting && probe.away(a), "the look never fell silent outside", 9000);
        const cover = probe.windowCover(a);
        copy = probe.copyOf(cover);
        yield probe.pause(200);
        probe.check(!cover.live, "a silent look's cover stays live");
        const froze = copy.shiftY, stuck = copy.shiftX, seen = [original.shiftY];
        original.mouseNX = -1;
        for (let n = 0; n < 8; n++) {
            yield probe.pause(100);
            seen.push(original.shiftY);
        }
        probe.check(Math.max(...seen) - Math.min(...seen) > 0.5, "the desktop's cut stopped drifting");
        probe.check(original.shiftX < -20 && copy.shiftY === froze && copy.shiftX === stuck,
                    "a silent look's cover keeps repainting");
        original.mouseNX = 0;
        StageCfg.Config.parallax.idle = "none";
        probe.coverPick = null;
        Config.list = [probe.lookA, probe.lookB];
        yield probe.expect(() => probe.away(a) && probe.away(b), "leaves again without a cover", 5000);

        // --- overlapping looks ---
        Config.list = [probe.lookA, probe.lookOver];
        probe.check(a.view.drawn && b.view.drawn, "a look moved onto another did not bring both home");
        yield probe.pause(1000);
        probe.check(probe.home(a) && probe.home(b), "overlapping looks left the desktop");
        Config.list = [probe.lookA, probe.lookB];
        yield probe.expect(() => probe.away(a) && probe.away(b), "separate looks leave again", 4000);

        // --- something the window cannot draw sits over one ---
        probe.covered = "viz-1";
        probe.check(a.view.drawn, "a covered look stayed in its window");
        yield probe.expect(() => probe.home(a), "the covered look's window closes");
        yield probe.pause(700);
        probe.check(probe.home(a) && probe.away(b), "covering one look moved the wrong one");
        probe.covered = "";
        yield probe.expect(() => probe.away(a), "leaves once uncovered", 4000);

        // --- the Stage Editor's demo ---
        probe.demo = true;
        yield probe.expect(() => probe.home(a) && probe.home(b), "the demo keeps looks home");
        yield probe.pause(700);
        probe.check(probe.home(a) && probe.home(b), "a look left during the Stage Editor's demo");
        probe.demo = false;
        yield probe.expect(() => probe.away(a) && probe.away(b), "leaves after the demo", 4000);

        // --- looks that own the screen never leave ---
        for (const style of ["frame", "aura"]) {
            Config.list = [probe.look(probe.lookA, { style: style })];
            yield probe.expect(() => probe.seats.length === 1 && probe.home(probe.rec("viz-1")),
                               style + ": comes home");
            a = probe.rec("viz-1");
            const opens = a.opened;
            yield probe.pause(1000);
            probe.check(a.view.wholeScreen && probe.home(a) && a.opened === opens,
                        "the " + style + " look left the desktop");
            Config.list = [probe.lookA];
            yield probe.expect(() => probe.away(a), "bars leave again after " + style, 4000);
        }
        probe.detachable = false;
        yield probe.expect(() => probe.home(a), "home before starting as aura");
        Config.enabled = false;
        yield probe.expect(() => probe.seats.length === 0, "seats removed");
        Config.list = [probe.look(probe.lookA, { style: "aura" })];
        probe.detachable = true;
        Config.enabled = true;
        yield probe.expect(() => probe.seats.length === 1, "one seat");
        yield probe.pause(900);
        probe.check(probe.rec("viz-1").opened === 0, "a look born as aura opened a window");

        // --- a look added onto one that is outside ---
        Config.list = [probe.lookA];
        a = probe.rec("viz-1");
        yield probe.expect(() => probe.away(a), "the single look leaves", 4000);
        Config.list = [probe.lookA, probe.lookOver];
        yield probe.expect(() => probe.seats.length === 2, "the added seat");
        yield probe.pause(1200);
        probe.check(probe.home(probe.rec("viz-1")) && probe.home(probe.rec("viz-2")),
                    "a look added over one in its window: viz-1 outside=" + !probe.home(probe.rec("viz-1"))
                    + " viz-2 outside=" + !probe.home(probe.rec("viz-2")));

        // --- two looks that overlap from the start, as after a silent unload ---
        Config.enabled = false;
        yield probe.expect(() => probe.seats.length === 0, "seats removed again");
        Config.list = [probe.lookA, probe.lookOver];
        Config.enabled = true;
        yield probe.expect(() => probe.seats.length === 2, "two overlapping seats");
        yield probe.pause(1200);
        probe.check(probe.home(probe.rec("viz-1")) && probe.home(probe.rec("viz-2")),
                    "looks created overlapping: viz-1 outside=" + !probe.home(probe.rec("viz-1"))
                    + " viz-2 outside=" + !probe.home(probe.rec("viz-2")));

        // --- the same pixels from either surface ---
        Config.enabled = false;
        yield probe.expect(() => probe.seats.length === 0, "seats removed for the pictures");
        probe.detachable = false;
        probe.coverPick = sceneCover;
        probe.cutUrl = Quickshell.env("PROBE_CUT");
        StageCfg.Config.parallax.idle = "none";
        Spectrum.silent = true;
        yield probe.expect(() => original.settled, "the cut loads for the pictures", 5000);
        yield probe.pause(900);
        yield* probe.shot("bare");
        Config.list = [probe.lookA, probe.lookB];
        Config.enabled = true;
        yield probe.expect(() => probe.seats.length === 2, "two seats for the pictures");
        a = probe.rec("viz-1");
        b = probe.rec("viz-2");
        yield probe.expect(() => probe.motion(a.view).idleSettled && probe.motion(b.view).idleSettled,
                           "the motion settles", 9000);
        for (const r of [a, b]) {
            const m = probe.motion(r.view);
            m.levels = Array.from({ length: m.bands }, (_, i) => 0.35 + 0.6 * Math.abs(Math.sin(i * 0.37)));
            m.maxLevel = 0.95;
        }
        yield probe.pause(600);
        yield* probe.shot("home");
        probe.detachable = true;
        yield probe.expect(() => probe.away(a) && probe.away(b), "both leave for the picture", 5000);
        yield probe.pause(600);
        probe.check(probe.motion(a.view).idleSettled, "the motion restarted on leaving");
        yield* probe.shot("away");
    }

    FloatingWindow {
        id: win
        implicitWidth: 800
        implicitHeight: 600
        color: "#1d2733"

        Item {
            id: desk
            anchors.fill: parent

            // detail under the looks, so a window one pixel off shows
            Repeater {
                model: 40
                Rectangle {
                    required property int index
                    z: -2
                    x: index * 21
                    width: 3
                    height: desk.height
                    color: "#4a6076"
                }
            }
            Repeater {
                id: stageLayers
                model: 1
                delegate: Stage.StageLayer {
                    required property int index
                    layerIndex: index + 1
                    screenName: deskStub.monitorName
                    wallPath: deskStub.wallpaperPath
                    mode: deskStub.stageMode
                    url: probe.cutUrl
                    fit: deskStub.wallpaperFit
                    //@desktop:layerZ
                }
            }
            Viz.InlineVisualizer {
                anchors.fill: parent
                detachable: probe.detachable
                demo: probe.demo
                dpr: win.devicePixelRatio
                depthFor: instanceId => 1.5
                coveredAt: (instanceId, area) => probe.covered === instanceId
                coverFor: instanceId => probe.coverPick
                onItemAdded: (index, item) => probe.watchLook(item)
                onItemRemoved: (index, item) => probe.seats = probe.seats.filter(r => r.seat !== item)
            }
            Desk.DeckFrost {
                anchors.fill: parent
                z: 10
                focusRect: deskStub.deckFocusRect
                floorAlpha: deskStub.deckFrostFloor
                strength: deskStub.deckFrost
            }
        }
        Connections {
            target: desk.Window.window
            function onFrameSwapped() { probe.deskSwaps += 1; }
        }
    }

    // What the desktop paints over a look, as Desktop.qml hands it to the cover.
    QtObject {
        id: deskStub
        readonly property string monitorName: "probe"
        readonly property string wallpaperPath: "/probe/wall"
        readonly property string stageMode: "parallax"
        readonly property string wallpaperFit: "Cover"
        readonly property bool stageSpatial: false
        readonly property rect deckFocusRect: Qt.rect(desk.width * 0.3, desk.height * 0.3,
                                                      desk.width * 0.4, desk.height * 0.4)
        readonly property real deckFrostFloor: 0.2
        readonly property real deckFrost: 0.6
    }
    Component {
        id: sceneCover
        Desk.SceneCover { desktop: deskStub; layers: stageLayers }
    }
}
