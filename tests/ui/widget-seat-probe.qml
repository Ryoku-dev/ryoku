import QtQuick
import QtQuick.Effects
import Quickshell
import Ryoku.Ui
import Ryoku.Ui.Singletons
import shell.services as Services
import shell.modules.desktop.Singletons
import "modules/desktop"
import "modules/desktop/aio"
import "modules/stage" as Stage
import "modules/stage/Singletons" as StageCfg

// The scenes and steps of widget-seat-probe.sh, which fills each "@desktop:"
// line with the block Desktop.qml itself holds, so that wiring is what runs.
SeatProbe {
    id: probe
    // at scale 2 the pictures are the ones a second scale can change
    readonly property bool light: Quickshell.env("PROBE_SCALE") === "2"
    plan: () => ({ slow: probe.slowSteps, pictures: probe.pictureSteps, spatial: probe.spatialSteps,
        "spatial-pictures": probe.spatialPictures, cover: probe.coverSteps,
        fraction: probe.fractionSteps }[Quickshell.env("PROBE_KIND")] || probe.steps)()

    property var slot: null
    property var face: null
    property var cuts: ["", ""]
    // a desktop of another logical size than the window it is drawn in
    property size logical: Qt.size(0, 0)
    property bool tileOn: false
    property rect lookArea
    // what a look's seat binds to: Desktop.qml's own answer
    readonly property bool lookCovered: probe.lookArea.width > 0
        && root.visualizerCovered("back", probe.lookArea)
    // two other widgets: one declared before the all-in-one, one after
    property bool underOn: false
    property bool overOn: false
    property point underAt: Qt.point(0, 0)
    property point overAt: Qt.point(0, 0)
    property bool music: false
    property int beat: 0
    readonly property var september: new Date(2026, 8, 30, 12, 34)
    readonly property var may: new Date(2026, 4, 1, 12, 34)
    // the longest month: the one the tall face cannot hold
    readonly property var february: new Date(2026, 1, 28, 12, 34)
    // logical desktops a widget can drift furthest on
    readonly property var screens: [[1920, 1080], [3440, 1440], [3840, 2160]]
    // pointer places: rest and the screen's corners, then places in between
    readonly property var corners: [[0, 0], [-1, -1], [1, -1], [-1, 1], [1, 1]]
    readonly property var wander: [[-1, -1], [1, 1], [1, -1], [-1, 1], [1, 0], [0, -1], [0.5, -0.6],
        [-0.3, 0.8], [0, 0]]

    function set(key, value) {
        const patch = {};
        patch[key] = value;
        Config.set(patch);
    }
    function levels(value) {
        Services.AudioBars.levels = Array.from({ length: 40 }, () => value);
    }
    function point(at) {
        StageCfg.StageBackend.cursorNX = at[0];
        StageCfg.StageBackend.cursorNY = at[1];
    }
    // the Stage's motion settings, as shipped or at their strongest
    function strong(on) {
        const m = StageCfg.Config.parallax;
        m.amount = on ? "strong" : "normal";
        m.sensitivity = on ? 2 : 1;
        m.range = on ? 2 : 1;
    }
    function findAll(item, wanted, out) {
        if (!item)
            return out;
        if (wanted(item))
            out.push(item);
        for (let i = 0; i < item.children.length; i++)
            probe.findAll(item.children[i], wanted, out);
        return out;
    }
    function card(item) {
        return probe.find(item, c => c.inkRect !== undefined && c.tall !== undefined);
    }
    function twin(r) {
        return r.surface.item ? probe.card(r.surface.item.window.contentItem) : null;
    }
    function bars(card) {
        return probe.findAll(card, c => c.lvl !== undefined, [])
            .map(c => c.children.length ? c.children[0].height : c.height);
    }
    function barsAt(card, height) {
        const all = probe.bars(card);
        return all.length >= 34 && all.every(h => Math.abs(h - height) < 0.01);
    }
    function heights(card) {
        return probe.bars(card).slice(0, 4).map(h => h.toFixed(1)).join(",");
    }
    // the one analyser claim, and whether it is the given window's
    function owners() {
        return Services.AudioBars.activeOwners;
    }
    function within(item, root) {
        for (let i = item; i; i = i.parent)
            if (i === root)
                return true;
        return false;
    }

    // What the content paints, from its own corner: all of its box, or with
    // nothing to cut it, its ink.
    function paints(card) {
        return Performance.shadowsDisabled ? card.inkRect : Qt.rect(0, 0, card.width, card.height);
    }
    // where the desktop would paint it right now, and where the window's copy does
    function drawn() {
        const f = probe.face, r = probe.paints(f);
        return f.mapToItem(desk, r.x, r.y, r.width, r.height);
    }
    function mirrored(r) {
        const t = probe.twin(r), ink = probe.paints(t);
        const p = t.mapToItem(r.surface.item.window.contentItem, ink.x, ink.y, ink.width, ink.height);
        return Qt.rect(p.x + r.surface.item.x, p.y + r.surface.item.y, p.width, p.height);
    }
    function box(b) {
        return [b.x, b.y, b.width, b.height].map(v => Math.round(v * 10) / 10).join(",");
    }
    function near(a, b) {
        return Math.abs(a.x - b.x) < 0.01 && Math.abs(a.y - b.y) < 0.01
            && Math.abs(a.width - b.width) < 0.01 && Math.abs(a.height - b.height) < 0.01;
    }
    // all of `b` that is on the screen lies inside `area`
    function holds(area, b) {
        return area.x <= Math.max(0, b.x) + 0.01 && area.y <= Math.max(0, b.y) + 0.01
            && area.x + area.width >= Math.min(desk.width, b.x + b.width) - 0.01
            && area.y + area.height >= Math.min(desk.height, b.y + b.height) - 0.01;
    }
    // the effect that draws the content's shadow, and all it may draw into
    function shadowOf(slot) {
        const holder = probe.findAll(slot, c => !!c.layer && c.layer.enabled
            && c.layer.effect === slot.contentEffect, [])[0];
        return probe.findAll(slot, c => !!holder && !!c.source && c.source.sourceItem === holder, [])[0];
    }
    function padded(effect) {
        const r = effect.itemRect;
        return effect.mapToItem(desktopContent, r.x, r.y, r.width, r.height);
    }
    // every pixel a slot can touch right now: its box, what its shadows may draw
    // into, and without them the all-in-one's ink
    function footprint(slot, effects) {
        const rects = [slot.mapToItem(desktopContent, 0, 0, slot.width, slot.height)];
        for (const effect of effects)
            if (effect.visible)
                rects.push(probe.padded(effect));
        if (slot === probe.slot && Performance.shadowsDisabled) {
            const f = probe.face, ink = f.inkRect;
            rects.push(f.mapToItem(desktopContent, ink.x, ink.y, ink.width, ink.height));
        }
        return rects;
    }
    function union(rects) {
        const x = Math.min(...rects.map(r => r.x)), y = Math.min(...rects.map(r => r.y));
        return Qt.rect(x, y, Math.max(...rects.map(r => r.x + r.width)) - x,
            Math.max(...rects.map(r => r.y + r.height)) - y);
    }
    function asks(area) {
        try {
            return root.visualizerCovered("back", area);
        } catch (error) {
            probe.fail("visualizerCovered threw: " + error);
            return undefined;
        }
    }
    function gap(a, b) {
        return Math.max(b.x - a.x - a.width, a.x - b.x - b.width,
            b.y - a.y - a.height, a.y - b.y - b.height);
    }

    // The widget Desktop.qml's loader built, watched like any seat.
    function take() {
        const kids = aioLoader.item.children;
        let seat = null;
        for (let i = 0; i < kids.length; i++) {
            if (kids[i].widget === "aio")
                probe.slot = kids[i];
            else if (kids[i].twin !== undefined)
                seat = kids[i];
        }
        probe.face = probe.card(probe.slot);
        const face = probe.face;
        const r = probe.watch(seat, () => face.visible, face.visibleChanged);
        r.atShow = [];
        r.surface.loaded.connect(() => {
            const item = r.surface.item;
            const note = () => {
                if (item.shown && !r.gone)
                    r.atShow = probe.bars(probe.twin(r));
            };
            item.shownChanged.connect(note);
            note();
        });
        return r;
    }
    function drop(r) {
        r.gone = true;
        probe.seats = [];
    }

    // What the widget paints, from the slot and its face alone, and how far
    // beyond that: the shadow's 28 px blur and 2 px offset, the frost's 24.
    function geometry(r, what) {
        const s = probe.slot, item = r.surface.item, area = r.seat.area;
        if (!item || !area) {
            probe.check(false, what + ": no window to measure");
            return;
        }
        const content = Qt.rect(s.x + s.pad, s.y + s.pad, s.cw, s.ch), ink = probe.face.inkRect;
        const paints = Performance.shadowsDisabled
            ? Qt.rect(content.x + ink.x, content.y, ink.width, ink.height) : content;
        const reach = (Performance.shadowsDisabled ? 0 : 30) + (root.deckFrostGlass ? 24 : 0);
        probe.check(item.x === area.x && item.y === area.y && item.width === area.width
                    && item.height === area.height && item.window.width === area.width
                    && item.window.height === area.height, what + ": the window is not where the seat says");
        probe.check(item.window.flags & Qt.WindowTransparentForInput,
                    what + ": the window takes the pointer from the widget under it");
        probe.check(area.x >= 0 && area.y >= 0 && area.x + area.width <= desk.width
                    && area.y + area.height <= desk.height, what + ": the window leaves the screen");
        probe.check(area.x <= Math.max(0, paints.x - reach) && area.y <= Math.max(0, paints.y - reach)
                    && area.x + area.width >= Math.min(desk.width, paints.x + paints.width + reach)
                    && area.y + area.height >= Math.min(desk.height, paints.y + paints.height + reach),
                    what + ": the window " + probe.box(area) + " clips the widget, which paints "
                    + probe.box(paints) + " and reaches " + reach + " px further");
        probe.check(area.width * area.height < desk.width * desk.height, what + ": the window covers the screen");
    }
    // the same wherever the scene has put the widget: the window holds it, and
    // the copy inside sits on the desktop's own pixels
    function spot(r, what) {
        if (!r.surface.item) {
            probe.check(false, what + ": no window to measure");
            return;
        }
        const mine = probe.drawn(), area = r.seat.area;
        probe.check(probe.holds(area, mine), what + ": the window " + probe.box(area)
                    + " cuts the widget at " + probe.box(mine));
        probe.check(probe.near(probe.mirrored(r), mine), what + ": the window draws it at "
                    + probe.box(probe.mirrored(r)) + ", the desktop at " + probe.box(mine));
        probe.check(r.surface.item.window.flags & Qt.WindowTransparentForInput,
                    what + ": the window takes the pointer from the widget under it");
    }

    function* settleAway(r, what) {
        yield probe.expect(() => probe.away(r), what + ": never left for its window", 4000);
        yield probe.pause(150);
    }

    // Home in the very turn the reason appears, staying while it lasts, and
    // out again once it is gone.
    function* keptHome(r, set, reset, what) {
        set();
        probe.check(probe.face.visible, what + ": not home at once");
        yield probe.pause(650);
        probe.check(probe.home(r), what + ": left while it lasted");
        reset();
        yield* probe.settleAway(r, what + ", once over");
    }
    function* leftAlone(r, set, what) {
        const opens = r.opened;
        set();
        probe.check(probe.away(r), what + ": sent it home");
        yield probe.pause(500);
        probe.check(probe.away(r) && r.opened === opens, what + ": moved it");
    }
    // a neighbour goes where asked while it is not there to be reckoned with
    function* put(which, x, y) {
        probe[which + "At"] = Qt.point(x, y);
        yield probe.pause(350);
    }

    function* steps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        yield* probe.shot("never");
        probe.set("aioEnabled", true);
        yield probe.expect(() => aioLoader.item !== null, "the widget never loaded");
        let r = probe.take();
        probe.check(probe.bars(probe.face).length === 34, "the wide face has no 34 bars to measure");

        // --- not allowed out ---
        yield probe.pause(800);
        probe.check(probe.home(r) && r.opened === 0, "a window opened although the desktop does not allow it");
        probe.check(probe.owners().length === 1, "on the desktop: " + probe.owners().length + " analyser owners");
        probe.levels(0.7);
        probe.check(!probe.barsAt(probe.face, 84), "the desktop's bars jump to a new level instead of easing");
        yield probe.pause(300);
        probe.check(probe.barsAt(probe.face, 84), "the desktop's bars do not reach the level: "
                    + probe.heights(probe.face));

        // --- leaving, after 400 ms of rest; cuts on, so the window has to wait for its cover ---
        probe.cuts = probe.cutFiles;
        yield probe.expect(() => stageLayers.itemAt(0).settled && stageLayers.itemAt(1).settled,
                           "the cuts never loaded");
        yield probe.pause(500);
        const asked = Date.now();
        root.surfaceReady = true;
        yield probe.expect(() => probe.away(r), "the widget never left for its window");
        probe.check(r.openedAt - asked >= 390, "a window opened before the widget rested 400 ms, after "
                    + (r.openedAt - asked) + " ms");
        probe.geometry(r, "leaving");
        probe.check(r.atShow.length === 34 && r.atShow.every(h => Math.abs(h - 84) < 0.01),
                    "the window's bars came up easing from rest: " + r.atShow.slice(0, 4).join(","));
        yield probe.pause(150);
        probe.check(probe.owners().length === 1
                    && probe.within(probe.owners()[0], r.surface.item.window.contentItem),
                    "away: " + probe.owners().length + " analyser owners, or not the window's");

        // --- only the window draws while music plays ---
        probe.music = true;
        yield probe.pause(500);
        const desktopFrames = probe.deskSwaps, windowFrames = r.childSwaps;
        yield probe.pause(1000);
        probe.check(probe.deskSwaps === desktopFrames, "the desktop drew " + (probe.deskSwaps - desktopFrames)
                    + " frames in a second of music while the widget was away");
        probe.check(r.childSwaps - windowFrames >= 10, "the window's bars do not move: "
                    + (r.childSwaps - windowFrames) + " frames in a second");
        probe.check(probe.barsAt(probe.face, 6), "the hidden copy's bars do not rest: " + probe.heights(probe.face));
        probe.music = false;
        probe.levels(0.2);
        yield probe.pause(300);
        probe.check(probe.barsAt(probe.twin(r), 24), "the window's bars do not follow the level: "
                    + probe.heights(probe.twin(r)));
        probe.levels(0.7);
        probe.check(!probe.barsAt(probe.twin(r), 84), "the window's bars jump to a new level instead of easing");
        yield probe.pause(300);
        probe.check(probe.barsAt(probe.twin(r), 84), "the window's bars do not reach the level");

        // --- back at once, at full height ---
        root.surfaceReady = false;
        probe.check(probe.face.visible, "the desktop did not take the widget back at once");
        probe.check(probe.barsAt(probe.face, 84), "the desktop's bars came back easing up: "
                    + probe.heights(probe.face));
        probe.check(r.surface.active && r.surface.item.shown, "the window let go before the desktop could draw");
        yield probe.expect(() => probe.home(r), "the window never closed after a return");
        probe.check(probe.owners().length === 1 && probe.within(probe.owners()[0], probe.face),
                    "home again: " + probe.owners().length + " analyser owners, or not the desktop's");
        probe.cuts = ["", ""];

        // --- quick back and forth ---
        let opens = r.opened;
        for (let n = 0; n < 10; n++) {
            root.surfaceReady = n % 2 === 0;
            yield probe.pause(60);
        }
        root.surfaceReady = false;
        probe.check(r.opened === opens, "a flickering permission opened a window");
        root.surfaceReady = true;
        yield* probe.settleAway(r, "after the flicker");

        // --- a drag, held still and then let go ---
        const s = probe.slot;
        const grab = Qt.point(s.x + 20, s.y + 20);
        probe.check(s.stageBeginMove(grab, 0), "the slot refused a drag");
        s.stageUpdateMove(Qt.point(grab.x + 40, grab.y + 30), 0);
        s.stageUpdateMove(Qt.point(grab.x + 140, grab.y + 90), 0);
        probe.check(s.dragging && probe.face.visible, "a drag did not bring the widget home at once");
        yield probe.pause(650);
        probe.check(probe.home(r), "a window opened under a held drag");
        s.stageEndMove(0);
        yield* probe.settleAway(r, "dropped");
        probe.check(s.x > 100 && s.y > 80, "the drag did not move the widget: " + s.x + "," + s.y);
        probe.geometry(r, "after a drag");
        // the slot glides to a new place, and is home by its first step
        opens = r.opened;
        probe.set("aioX", 40);
        probe.set("aioY", 40);
        yield probe.expect(() => probe.face.visible, "a moved widget stayed in its old window", 200);
        yield probe.expect(() => probe.away(r) && r.opened > opens, "a moved widget never left again", 4000);
        probe.geometry(r, "moved back");

        // --- a resize, the scale preview of the wheel and the inspector ---
        yield* probe.keptHome(r,
            () => s.stageBeginResize("br", Qt.point(s.x + s.width, s.y + s.height), 0),
            () => s.stageCancelResize(), "a resize");
        yield* probe.keptHome(r, () => s.inspectorScale = 0.55, () => s.inspectorScale = 0, "a scale preview");

        // --- what keeps the whole desktop together ---
        yield* probe.keptHome(r, () => root.stageComposing = true, () => root.stageComposing = false,
                              "the Stage Editor composing");
        yield* probe.keptHome(r, () => root.stageEditing = true, () => root.stageEditing = false,
                              "the Stage Editor framing");
        yield* probe.keptHome(r, () => win.kbWanted = 1, () => win.kbWanted = 0, "text entry on the desktop");
        yield* probe.keptHome(r, () => depthPick.visible = true, () => depthPick.visible = false,
                              "the depth picker");
        yield* probe.keptHome(r, () => Wm._overviewOpen = true, () => Wm._overviewOpen = false,
                              "the compositor's overview");
        yield* probe.keptHome(r, () => Services.WindowBlur.cached = true,
                              () => Services.WindowBlur.cached = false, "a window blurred from a kept picture");
        yield* probe.keptHome(r, () => itemCanvas.active = true, () => itemCanvas.active = false,
                              "a subshell's widget canvas");

        // --- another widget: painted over it, within 44 px sends it home ---
        const d = Qt.rect(s.x + s.pad, s.y + s.pad, s.cw, s.ch);
        const sides = [["beside", gap => [d.x + d.width + gap, d.y]], ["below", gap => [d.x, d.y + d.height + gap]]];
        for (const [side, at] of sides) {
            yield* probe.put("over", ...at(45));
            yield* probe.leftAlone(r, () => probe.overOn = true, "a widget over it 45 px " + side);
            probe.overOn = false;
            yield* probe.put("over", ...at(43));
            yield* probe.keptHome(r, () => probe.overOn = true, () => probe.overOn = false,
                                  "a widget over it 43 px " + side);
        }

        // --- painted under it, it never matters, even overlapping ---
        const onTop = [d.x + 20, d.y + 20];
        yield* probe.put("under", ...onTop);
        yield* probe.leftAlone(r, () => probe.underOn = true, "a widget under it, overlapping");
        probe.underOn = false;
        // declared after it but lower: under. Declared before but higher: over.
        Config.depths = { weather: 0.2 };
        yield* probe.put("over", ...onTop);
        yield* probe.leftAlone(r, () => probe.overOn = true, "a lower widget declared after it, overlapping");
        probe.overOn = false;
        Config.depths = { clock: 0.8 };
        yield* probe.put("under", d.x + d.width + 43, d.y);
        yield* probe.keptHome(r, () => probe.underOn = true, () => probe.underOn = false,
                              "a higher widget declared before it, 43 px away");
        Config.depths = ({});

        // --- a look within 44 px: in front of the subject, or the plain one over the desktop ---
        const beside = gap => Qt.rect(d.x + d.width + gap, d.y, 100, 100);
        const look = (id, gap) => ({ instanceId: id, paintRect: beside(gap) });
        const plain = gap => ({ count: 1, itemAt: () => look("back", gap) });
        root.hostsVisualizer = true;
        yield* probe.leftAlone(r, () => stagedLooks.list = [look("back", 10)], "a look behind the widgets");
        yield* probe.leftAlone(r, () => stagedLooks.list = [look("front", 45)], "a front look 45 px away");
        yield* probe.keptHome(r, () => stagedLooks.list = [look("front", 43)],
                              () => stagedLooks.list = [], "a front look 43 px away");
        root.hostsVisualizer = false;
        root.plainVisualizer = true;
        yield* probe.leftAlone(r, () => plainLooks.item = plain(45), "the plain look 45 px away");
        yield* probe.keptHome(r, () => plainLooks.item = plain(43), () => plainLooks.item = null,
                              "the plain look 43 px away");
        root.plainVisualizer = false;

        // --- the frost: away with it, blurred by the same amount, and back to none ---
        opens = r.opened;
        root.deckFrost = 0.1;
        probe.check(root.deckFrostGlass, "the frost's glass did not come up");
        yield probe.expect(() => probe.away(r) && r.opened > opens, "frosted: no window with room for the blur came out", 4000);
        probe.geometry(r, "frosted");
        opens = r.opened;
        for (let f = 2; f <= 9; f++) {
            root.deckFrost = f / 10;
            yield probe.pause(40);
        }
        yield probe.pause(500);
        probe.check(probe.away(r) && r.opened === opens, "a deepening frost moved the widget");
        probe.check(r.surface.item.blurred && Math.abs(r.surface.item.blur - 0.9) < 0.001
                    && r.surface.item.blurMax === 24, "the window blurs "
                    + r.surface.item.blur + " x " + r.surface.item.blurMax + ", the desktop 0.9 x 24");
        root.deckFrost = 0;
        yield probe.pause(600);
        probe.check(probe.away(r) && r.opened === opens && r.surface.item.blur === 0,
                    "the frost going back to zero moved the widget or left it blurred");
        root.itemOwnsWidgets = true;
        root.itemOwnsWidgets = false;
        probe.check(!root.deckFrostGlass, "the glass outlived what made it impossible");
        yield probe.pause(500);
        yield* probe.settleAway(r, "without the glass");

        // --- a new style while away: the tall face, its bars and its window ---
        probe.levels(0.5);
        opens = r.opened;
        Config.aioStyle = "tall";
        probe.check(probe.face.visible, "a new style did not bring it home first");
        yield probe.expect(() => probe.away(r) && r.opened > opens, "the tall face never left", 4000);
        yield probe.pause(300);
        probe.geometry(r, "tall");
        probe.check(probe.twin(r).tall && probe.barsAt(probe.twin(r), 28), "the window's tall bars are wrong: "
                    + probe.heights(probe.twin(r)));
        probe.check(probe.owners().length === 1
                    && probe.within(probe.owners()[0], r.surface.item.window.contentItem),
                    "tall and away: " + probe.owners().length + " analyser owners, or not the window's");
        probe.check(probe.barsAt(probe.face, 2), "the hidden tall bars do not rest: " + probe.heights(probe.face));
        root.surfaceReady = false;
        probe.check(probe.barsAt(probe.face, 28), "the desktop's tall bars came back easing up: "
                    + probe.heights(probe.face));
        yield probe.expect(() => probe.home(r), "the tall window never closed");
        Config.aioStyle = "wide";
        root.surfaceReady = true;
        yield* probe.settleAway(r, "wide again");

        // --- shadows on: cut at the slot, so the window need not hold the spill ---
        probe.check(probe.face.inkRect.width > probe.face.width + 10,
                    "the long date no longer runs past the box: " + probe.face.inkRect.width);
        probe.check(r.seat.area.x + r.seat.area.width <= probe.slot.x + probe.slot.pad + probe.slot.cw + 33,
                    "with shadows on the window reaches past what the slot's layer keeps");

        // --- shadows off: the date rolls over while away and the window grows with it ---
        Now.date = probe.may;
        Performance.shadowsDisabled = true;
        yield probe.pause(500);
        yield* probe.settleAway(r, "shadows off");
        const narrow = probe.face.inkRect.width;
        probe.geometry(r, "a short date");
        opens = r.opened;
        Now.date = probe.september;
        probe.check(probe.face.inkRect.width > narrow + 10, "the hidden face did not measure the new date");
        yield probe.expect(() => probe.away(r) && r.opened > opens, "no window with room for the longer date came out", 4000);
        probe.geometry(r, "a long date rolled over while away");
        probe.check(probe.same(probe.twin(r).inkRect, probe.face.inkRect), "the two faces paint different boxes");
        // the 44 px count from what is drawn, past the slot included
        const ink = probe.face.inkRect, end = s.x + s.pad + ink.x + ink.width;
        probe.check(end > s.x + s.pad + s.cw + 2, "the long date does not reach past the slot");
        yield* probe.put("over", end + 43, s.y + s.pad);
        yield* probe.keptHome(r, () => probe.overOn = true, () => probe.overOn = false,
                              "a widget 43 px past a long date");
        Config.aioStyle = "tall";
        Now.date = probe.february;
        yield probe.pause(500);
        yield* probe.settleAway(r, "tall, shadows off");
        probe.check(probe.face.inkRect.x < -5, "the long month no longer runs past the box: "
                    + probe.face.inkRect.x);
        probe.geometry(r, "tall with a long month");
        Config.aioStyle = "wide";
        Performance.shadowsDisabled = false;
        yield probe.pause(500);
        yield* probe.settleAway(r, "as before");

        // --- disabled while away: nothing left behind, on screen or on the analyser ---
        probe.drop(r);
        probe.set("aioEnabled", false);
        yield probe.expect(() => aioLoader.item === null, "the widget never unloaded");
        yield probe.pause(500);
        probe.check(probe.owners().length === 0, "disabled: " + probe.owners().length + " analyser owners left");
        yield* probe.shot("gone");
    }

    // Spatial, which a Parallax wallpaper with a depth map turns on: the scene
    // moves the widget with the pointer, and the window stands still over it all.
    function* spatialSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        probe.set("aioEnabled", true);
        yield probe.expect(() => aioLoader.item !== null, "the widget never loaded");
        const r = probe.take();
        const s = probe.slot;
        root.surfaceReady = true;
        yield* probe.settleAway(r, "without Spatial");
        const flat = JSON.stringify(r.seat.area);

        // --- turned on while away: out again, in the right place and size ---
        let opens = r.opened;
        root.stageSpatial = true;
        probe.check(probe.face.visible, "turning Spatial on did not bring it home first");
        yield probe.expect(() => probe.away(r) && r.opened > opens, "with Spatial on the widget never left", 4000);
        yield probe.pause(300);
        probe.spot(r, "with Spatial on");
        probe.check(JSON.stringify(r.seat.area) !== flat, "Spatial on: the window kept its old box");

        // --- the pointer moves the widget, never the window ---
        opens = r.opened;
        const held = JSON.stringify(r.seat.area), item = r.surface.item, rest = probe.drawn();
        let moved = 0;
        for (const at of probe.wander) {
            probe.point(at);
            yield probe.pause(60);
            probe.check(probe.away(r) && r.opened === opens && r.surface.item === item
                        && JSON.stringify(r.seat.area) === held,
                        "pointer at " + at + ": the window opened, closed or moved");
            probe.spot(r, "pointer at " + at);
            moved = Math.max(moved, Math.abs(probe.drawn().x - rest.x), Math.abs(probe.drawn().y - rest.y));
        }
        probe.check(moved > 2, "the pointer barely moves the widget, so nothing was tried: " + moved);

        // --- a resting pointer and music: only the window draws ---
        probe.point([0.7, -0.3]);
        yield probe.pause(500);
        probe.levels(0.7);
        probe.music = true;
        yield probe.pause(500);
        const desktopFrames = probe.deskSwaps, windowFrames = r.childSwaps;
        yield probe.pause(1000);
        probe.check(probe.deskSwaps === desktopFrames, "Spatial: the desktop drew "
                    + (probe.deskSwaps - desktopFrames) + " frames in a second of music");
        probe.check(r.childSwaps - windowFrames >= 10, "Spatial: the window's bars do not move: "
                    + (r.childSwaps - windowFrames) + " frames in a second");
        probe.check(probe.barsAt(probe.face, 6), "Spatial: the hidden copy's bars do not rest");
        probe.music = false;
        probe.point([0, 0]);

        // --- turned off while away: back to the very box it had ---
        opens = r.opened;
        root.stageSpatial = false;
        probe.check(probe.face.visible, "turning Spatial off did not bring it home first");
        yield probe.expect(() => probe.away(r) && r.opened > opens, "Spatial off again: it never left", 4000);
        yield probe.pause(150);
        probe.check(JSON.stringify(r.seat.area) === flat, "Spatial off again: the window is "
                    + JSON.stringify(r.seat.area) + ", not " + flat);
        probe.spot(r, "Spatial off again");
        root.stageSpatial = true;
        yield* probe.settleAway(r, "Spatial on again");

        // --- motion settings changed while away ---
        probe.strong(true);
        yield probe.pause(900);
        yield* probe.settleAway(r, "stronger motion");
        probe.point([1, 1]);
        probe.spot(r, "stronger motion, pointer in a corner");
        probe.point([0, 0]);
        StageCfg.Config.parallax.mouse = false;
        yield probe.pause(900);
        yield* probe.settleAway(r, "the mouse not followed");
        probe.spot(r, "the mouse not followed");
        StageCfg.Config.parallax.mouse = true;
        probe.strong(false);
        yield probe.pause(900);
        yield* probe.settleAway(r, "motion as shipped");

        // --- a gesture still brings it home ---
        yield* probe.keptHome(r,
            () => s.stageBeginResize("br", Qt.point(s.x + s.width, s.y + s.height), 0),
            () => s.stageCancelResize(), "Spatial: a resize");
        const grab = Qt.point(s.x + 20, s.y + 20);
        probe.check(s.stageBeginMove(grab, 0), "Spatial: the slot refused a drag");
        s.stageUpdateMove(Qt.point(grab.x + 40, grab.y + 30), 0);
        s.stageUpdateMove(Qt.point(grab.x + 140, grab.y + 90), 0);
        probe.check(s.dragging && probe.face.visible, "Spatial: a drag did not bring it home at once");
        yield probe.pause(650);
        probe.check(probe.home(r), "Spatial: a window opened under a held drag");
        s.stageEndMove(0);
        yield* probe.settleAway(r, "Spatial: dropped");
        probe.spot(r, "Spatial: after a drag");

        // --- every pointer place, near each edge, at the ends of the settings ---
        probe.strong(true);
        for (const [x, y] of [[0, 0], [800, 600], [0, 600], [800, 0], [230, 170]]) {
            probe.set("aioX", x);
            probe.set("aioY", y);
            yield probe.pause(350);
            for (const depth of [0, 1])
                for (const pivot of [2.5, 2.9, 3.3])
                    for (const quiet of [false, true])
                        for (const style of ["wide", "tall"]) {
                            Config.depths = { aio: depth };
                            StageCfg.StageBackend.pivot = pivot;
                            Performance.shadowsDisabled = quiet;
                            Config.aioStyle = style;
                            yield probe.pause(30);
                            const what = "at " + x + "," + y + " depth " + depth + " pivot " + pivot
                                + (quiet ? " shadows off " : " ") + style;
                            const shadow = probe.shadowOf(s);
                            probe.check(quiet === !shadow, what + ": no content shadow to hold, or one with shadows off");
                            let cut = "";
                            for (let i = -4; i <= 4 && !cut; i++)
                                for (let j = -4; j <= 4 && !cut; j++) {
                                    probe.point([i / 4, j / 4]);
                                    if (!probe.holds(r.seat.area, probe.drawn()))
                                        cut = "pointer " + i / 4 + "," + j / 4 + " paints " + probe.box(probe.drawn())
                                            + " past the window " + probe.box(r.seat.area);
                                    else if (shadow && !probe.holds(r.seat.area, probe.padded(shadow)))
                                        cut = "pointer " + i / 4 + "," + j / 4 + " throws its shadow to "
                                            + probe.box(probe.padded(shadow)) + ", past the window "
                                            + probe.box(r.seat.area);
                                }
                            probe.check(!cut, what + ": " + cut);
                            probe.check(r.seat.area.width * r.seat.area.height < desk.width * desk.height,
                                        what + ": the window covers the screen");
                        }
        }
        probe.point([0, 0]);
        Config.depths = ({});
        StageCfg.StageBackend.pivot = 2.9;
        Performance.shadowsDisabled = false;
        Config.aioStyle = "wide";
        probe.set("aioX", 40);
        probe.set("aioY", 40);
        yield probe.pause(900);
        yield* probe.settleAway(r, "as before");

        // --- two widgets that drift together keep their distance ---
        // gaps are reckoned at the same pointer place, never across two of them
        const n = overSlot;
        const theirs = (x, y, depth) => probe.corners.map(at => {
            const w = n.width, h = n.height;
            const v = StageCfg.StageBackend.widgetSceneAt(depth, StageCfg.StageBackend.pivot, at[0], at[1],
                7.2, x + w / 2, y + h / 2, w, h, desk.width, desk.height);
            return Qt.rect(x + v.dx + w * (1 - v.scale) / 2, y + v.dy + h * (1 - v.scale) / 2,
                w * v.scale, h * v.scale);
        });
        let mine = [];
        const measure = () => {
            mine = probe.corners.map(at => {
                probe.point(at);
                return probe.drawn();
            });
            probe.point([0, 0]);
        };
        const same = boxes => Math.min(...boxes.map((b, i) => probe.gap(mine[i], b)));
        const across = boxes => Math.min(...boxes.map(b => Math.min(...mine.map(m => probe.gap(m, b)))));
        const first = (depth, wanted) => {
            for (let x = Math.ceil(mine[0].x + mine[0].width); x < 700; x++)
                if (wanted(theirs(x, mine[0].y, depth)))
                    return x;
            return -1;
        };

        Config.depths = { aio: 1, weather: 1 };
        yield probe.pause(600);
        yield* probe.settleAway(r, "both near");
        measure();
        const together = first(1, b => same(b) >= 45.5 && across(b) < 42);
        const close = first(1, b => same(b) >= 41 && same(b) <= 43);
        probe.check(together > 0 && close > 0, "no place tells drifting together from apart: "
                    + together + ", " + close);
        const y = mine[0].y;
        yield* probe.put("over", together, y);
        probe.check(probe.corners.every((at, i) => {
            probe.point(at);
            return probe.near(n.mapToItem(desk, 0, 0, n.width, n.height), theirs(together, y, 1)[i]);
        }), "the neighbour is not where it was reckoned to be");
        probe.point([0, 0]);
        yield* probe.leftAlone(r, () => probe.overOn = true, "two that drift together, 45 px apart");
        probe.overOn = false;
        yield* probe.put("over", close, y);
        yield* probe.keptHome(r, () => probe.overOn = true, () => probe.overOn = false,
                              "two that drift together, 43 px apart");

        // a nearer one over a farther widget drifts into it at a corner only
        Config.depths = { aio: 0, weather: 1 };
        yield probe.pause(600);
        yield* probe.settleAway(r, "one far, one near");
        measure();
        const drifts = first(1, b => probe.gap(mine[0], b[0]) >= 45 && same(b) <= 36);
        probe.check(drifts > 0, "no place is apart at rest and close in a corner");
        yield* probe.put("over", drifts, mine[0].y);
        yield* probe.keptHome(r, () => probe.overOn = true, () => probe.overOn = false,
                              "a nearer widget that drifts into it");

        // --- a plugin tile over it is compared where the scene draws it ---
        Config.depths = ({});
        yield probe.pause(600);
        yield* probe.settleAway(r, "before a plugin tile");
        measure();
        const edge = Math.max(...mine.map(m => m.x + m.width));
        const drawnTiles = () => probe.corners.map(at => {
            probe.point(at);
            return pluginTile.mapToItem(desktopContent, 0, 0, pluginTile.width, pluginTile.height);
        });
        const closest = tiles => Math.min(...tiles.map((t, i) => probe.gap(mine[i], t)));
        // near: clear of every box of the widget at rest, drawn into one in a corner
        pluginTile.depthV = 1;
        pluginTile.freeX = Math.ceil(edge + 45);
        pluginTile.freeY = mine[0].y;
        yield probe.pause(400);
        const near = closest(drawnTiles());
        probe.point([0, 0]);
        probe.check(mine.every(m => probe.gap(m, pluginTile.stageBox) >= 44.5) && near < 30,
                    "the tile does not drift into the widget, so nothing was tried: drawn " + near + " px apart");
        yield* probe.keptHome(r, () => probe.tileOn = true, () => probe.tileOn = false,
                              "a plugin tile drifting into it");
        pluginTile.freeX = Math.ceil(edge + 90);
        yield probe.pause(400);
        const far = closest(drawnTiles());
        probe.point([0, 0]);
        probe.check(far >= 45, "the far tile still reaches the widget: " + far);
        yield* probe.leftAlone(r, () => probe.tileOn = true, "a plugin tile it never reaches");
        probe.tileOn = false;
        pluginTile.depthV = 0.5;

        Config.depths = ({});
        yield probe.pause(600);
        yield* probe.settleAway(r, "level again");
        measure();
        yield* probe.put("under", mine[0].x + 20, mine[0].y + 20);
        yield* probe.leftAlone(r, () => probe.underOn = true, "Spatial: a widget under it, overlapping");
        probe.underOn = false;
    }

    function* spatialPictures() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        const some = [[0, 0], [1, 1], [-0.7, 0.6]];
        const scene = extra => Object.assign({ spatial: true, places: some }, extra);
        // bottom right: the slot's edges on the screen's
        const far = scene({ name: "s-far", depth: 1, strong: true, places: probe.corners, x: 800, y: 600 });
        const scenes = [
            scene({ name: "s-wide" }),
            scene({ name: "s-tall", style: "tall", floor: 8 }),
            scene({ name: "s-shadowless", quiet: true }),
            scene({ name: "s-tall-shadowless", style: "tall", quiet: true, date: probe.february, floor: 8 }),
            far
        ];
        yield* probe.pictures(probe.light ? scenes : scenes.concat([
            scene({ name: "s-far-left", depth: 1, strong: true, places: probe.corners, x: 0, y: 0,
                    style: "tall", floor: 8 }),
            scene({ name: "s-cuts", cuts: true }),
            scene({ name: "s-frost", cuts: true, frost: 0.8, floor: 16 }),
            scene({ name: "s-under", under: true })
        ]));
    }

    // A look behind the subject stays home wherever the scene can bring a widget's
    // ink or shadow to it, and may leave once 48 px past all it ever paints.
    function* coverSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        root.stageSpatial = true;
        const nowhere = Qt.rect(-4000, -4000, 10, 10);
        // corners and the centre; a slot clamps itself to the screen
        const places = (w, h) => [[0, 0], [w, h], [w, 0], [0, h], [w / 2 - 180, h / 2 - 110]];
        const all = { name: "the all-in-one", spots: 5, slot: () => probe.slot,
            show: () => probe.set("aioEnabled", true), hide: () => probe.set("aioEnabled", false),
            move: (x, y) => { probe.set("aioX", x); probe.set("aioY", y); },
            depth: d => Config.depths = { aio: d } };
        // on a card, as the clock can be: its shadow is the wider one
        const widget = { name: "a widget on a card", spots: 2, slot: () => overSlot,
            show: () => { overSlot.bg = "card"; probe.overOn = true; },
            hide: () => { probe.overOn = false; overSlot.bg = "none"; },
            move: (x, y) => probe.overAt = Qt.point(x, y), depth: d => Config.depths = { weather: d } };
        const plugin = { name: "a plugin tile", spots: 2, slot: () => pluginTile,
            show: () => probe.tileOn = true, hide: () => probe.tileOn = false,
            move: (x, y) => { pluginTile.freeX = x; pluginTile.freeY = y; },
            depth: d => pluginTile.depthV = d };
        for (const who of [all, widget, plugin]) {
            let seat = null;
            who.show();
            if (who === all) {
                yield probe.expect(() => aioLoader.item !== null, "the widget never loaded");
                seat = probe.take();
            }
            yield probe.pause(400);
            const free = probe.asks(nowhere) === false;
            probe.check(free, who.name + ": a look nowhere near is held back");
            // nothing below means anything if every place counts as covered
            for (const [W, H] of free ? probe.screens : []) {
                probe.logical = Qt.size(W, H);
                for (const hard of [false, true]) {
                    StageCfg.Config.parallax.amount = hard ? "strong" : "subtle";
                    StageCfg.Config.parallax.sensitivity = hard ? 2 : 1;
                    StageCfg.Config.parallax.range = hard ? 2 : 1;
                    yield probe.pause(300);
                    for (const [x, y] of places(W, H).slice(0, who.spots)) {
                        who.move(x, y);
                        yield probe.pause(350);
                        for (const depth of [0, 1])
                            for (const pivot of [2.9, 3.3]) {
                                who.depth(depth);
                                StageCfg.StageBackend.pivot = pivot;
                                probe.reached(who.slot(), who.name + ", " + W + "x" + H + (hard ? " strong" : " weak")
                                    + " depth " + depth + " pivot " + pivot + " at " + Math.round(who.slot().x)
                                    + "," + Math.round(who.slot().y));
                            }
                    }
                }
            }
            if (who === all) {
                yield* probe.coverInk();
                yield* probe.coverFollows();
                probe.drop(seat);
            }
            who.hide();
            Config.depths = ({});
            StageCfg.StageBackend.pivot = 2.9;
            yield probe.pause(300);
        }
    }
    // Every look area is 4 px into the furthest the slot ever paints from that
    // side, or 48 px past it.
    function reached(slot, what) {
        const effects = probe.findAll(slot, c => c.shadowEnabled === true && c.itemRect !== undefined, []);
        let painted = [];
        for (const x of [-1, -0.5, 0, 0.5, 1])
            for (const y of [-1, -0.5, 0, 0.5, 1]) {
                probe.point([x, y]);
                painted = painted.concat(probe.footprint(slot, effects));
            }
        probe.point([0, 0]);
        const u = probe.union(painted), right = u.x + u.width, bottom = u.y + u.height;
        for (const [side, into, past] of [
                ["left", Qt.rect(u.x - 36, u.y, 40, u.height), Qt.rect(u.x - 88, u.y, 40, u.height)],
                ["right", Qt.rect(right - 4, u.y, 40, u.height), Qt.rect(right + 48, u.y, 40, u.height)],
                ["top", Qt.rect(u.x, u.y - 36, u.width, 40), Qt.rect(u.x, u.y - 88, u.width, 40)],
                ["bottom", Qt.rect(u.x, bottom - 4, u.width, 40), Qt.rect(u.x, bottom + 48, u.width, 40)]]) {
            probe.check(probe.asks(into) === true, what + ": a look 4 px into what it paints on the "
                        + side + " may leave, over " + probe.box(u));
            probe.check(probe.asks(past) === false, what + ": a look 48 px past all it paints on the "
                        + side + " is held back, past " + probe.box(u));
        }
    }
    // with shadows off the long date and month are drawn well past the slot
    function* coverInk() {
        Performance.shadowsDisabled = true;
        probe.set("aioScale", 1);
        for (const [style, date] of [["wide", probe.september], ["tall", probe.february]]) {
            Config.aioStyle = style;
            Now.date = date;
            yield probe.pause(350);
            for (const [W, H] of [probe.screens[0], probe.screens[2]]) {
                probe.logical = Qt.size(W, H);
                probe.set("aioX", W / 3);
                probe.set("aioY", H / 3);
                yield probe.pause(350);
                const s = probe.slot, ink = probe.face.inkRect;
                // the long date reaches past the 44 px margin, the tall month only past the slot
                probe.check(Math.max(-ink.x, ink.x + ink.width - s.width) > (style === "wide" ? 45 : 10),
                            style + " " + W + "x" + H + ": the ink stays near its slot, so nothing was tried: "
                            + probe.box(ink));
                for (const depth of [0, 1]) {
                    Config.depths = { aio: depth };
                    probe.reached(s, "ink past the slot, " + style + " " + W + "x" + H + " depth " + depth);
                }
            }
        }
        Performance.shadowsDisabled = false;
        probe.set("aioScale", 0.5);
        Config.aioStyle = "wide";
        Now.date = probe.september;
    }
    // the seat hears of it when the scene's motion alone changes
    function* coverFollows() {
        const motion = hard => {
            StageCfg.Config.parallax.amount = hard ? "strong" : "subtle";
            StageCfg.Config.parallax.sensitivity = hard ? 2 : 1;
            StageCfg.Config.parallax.range = hard ? 2 : 1;
        };
        const reach = () => {
            const effects = probe.findAll(probe.slot, c => c.shadowEnabled === true && c.itemRect !== undefined, []);
            let painted = [];
            for (const at of probe.corners) {
                probe.point(at);
                painted = painted.concat(probe.footprint(probe.slot, effects));
            }
            probe.point([0, 0]);
            return probe.union(painted);
        };
        // where strong and weak motion differ most: a far widget in a corner
        probe.logical = Qt.size(3840, 2160);
        probe.set("aioX", 0);
        probe.set("aioY", 0);
        Config.depths = { aio: 0 };
        motion(false);
        yield probe.pause(400);
        const weak = reach();
        motion(true);
        yield probe.pause(400);
        const strong = reach();
        probe.check(weak.x - strong.x > 60, "strong motion does not reach further left: " + weak.x + " " + strong.x);
        motion(false);
        probe.lookArea = Qt.rect(strong.x - 36, strong.y, 40, strong.height);
        yield probe.pause(400);
        probe.check(!probe.lookCovered, "a look beyond weak motion's reach is held back");
        motion(true);
        probe.check(probe.lookCovered, "stronger motion never reached the look's seat");
        motion(false);
        probe.check(!probe.lookCovered, "weaker motion again never let the look go");
        probe.lookArea = Qt.rect(0, 0, 0, 0);
    }

    // a fractional device pixel ratio: the window has to land on whole pixels
    function* fractionSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        probe.check(Math.abs(win.devicePixelRatio - 1.25) < 0.001,
                    "the run is not at a fractional scale: " + win.devicePixelRatio);
        // off the 4 px grid that whole device pixels ask for at 1.25
        const at = { x: 41, y: 43 };
        yield* probe.pictures([
            Object.assign({ name: "f-plain" }, at),
            Object.assign({ name: "f-cuts", cuts: true }, at),
            Object.assign({ name: "f-spatial", spatial: true, places: [[0, 0], [1, 1], [-0.7, 0.6]] }, at)
        ]);
    }

    // The same pixels from either surface.
    function* pictureSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the desktop never drew", 8000);
        const scenes = [
            { name: "plain" },
            { name: "ink", color: "#35d0ff", opacity: 0.6 },
            { name: "cuts", cuts: true, places: [[0.6, 0]] },
            { name: "front", cuts: true, front: true },
            { name: "frost", cuts: true, frost: 0.8, floor: 16 },
            { name: "thawed", cuts: true, frost: 0.8, thaw: true },
            { name: "shadowless", quiet: true, cuts: true },
            // the half-clear day number's edges round a few levels apart at scale 2
            { name: "tall", style: "tall", floor: 8 },
            { name: "tall-shadowless", style: "tall", quiet: true, date: probe.february, floor: 8 },
            { name: "under", under: true },
            { name: "under-frost", under: true, frost: 0.8, floor: 16 }
        ];
        yield* probe.pictures(probe.light
            ? scenes.filter(scene => !["ink", "front", "thawed", "under"].includes(scene.name))
            : scenes);
    }

    // Puts the desktop as a scene asks, everything else as it starts.
    function apply(scene) {
        probe.cuts = scene.cuts ? probe.cutFiles : ["", ""];
        StageCfg.Config.aioFront = !!scene.front;
        Performance.shadowsDisabled = !!scene.quiet;
        Config.aioStyle = scene.style || "wide";
        root.stageSpatial = !!scene.spatial;
        probe.strong(!!scene.strong);
        Config.depths = scene.depth !== undefined ? { aio: scene.depth } : ({});
        probe.set("aioX", scene.x ?? 40);
        probe.set("aioY", scene.y ?? 40);
        probe.set("aioColor", scene.color || "");
        probe.set("aioOpacity", scene.opacity || 1);
        probe.underAt = Qt.point((scene.x ?? 40) + 40, (scene.y ?? 40) + 40);
        probe.underOn = !!scene.under;
        Now.date = scene.date || probe.september;
    }

    // Each picture is the desktop without the widget, with it, and with the
    // widget in its window. The lines printed say what the script compares.
    function* pictures(scenes) {
        console.log("SEAT-PICTURES " + scenes.reduce((n, scene) => n + (scene.places || [0]).length, 0));
        for (const scene of scenes) {
            const places = scene.places || [[0, 0]];
            const tag = i => places.length > 1 ? scene.name + "-" + i : scene.name;
            probe.apply(scene);
            // no glass left over from the last scene: it pads the window by 24 px
            root.deckFrost = 0;
            root.itemOwnsWidgets = true;
            root.itemOwnsWidgets = false;
            root.deckFrost = scene.frost || 0;
            // a thawed glass is up and blurs nothing
            if (scene.thaw) {
                yield probe.pause(300);
                root.deckFrost = 0;
            }
            probe.point(places[0]);
            yield probe.pause(500);
            probe.check(root.deckFrostGlass === !!scene.frost, scene.name + ": the glass is not as set");
            for (let i = 0; i < places.length; i++) {
                probe.point(places[i]);
                yield probe.pause(places.length > 1 ? 150 : 0);
                yield* probe.shot(tag(i) + "-bare");
            }
            probe.set("aioEnabled", true);
            yield probe.expect(() => aioLoader.item !== null, scene.name + ": the widget never loaded");
            const r = probe.take();
            probe.levels(0.7);
            probe.point(places[0]);
            yield probe.pause(600);
            for (let i = 0; i < places.length; i++) {
                probe.point(places[i]);
                yield probe.pause(places.length > 1 ? 150 : 0);
                yield* probe.shot(tag(i) + "-home");
            }
            probe.point(places[0]);
            root.surfaceReady = true;
            yield* probe.settleAway(r, scene.name);
            yield probe.pause(300);
            const opens = r.opened;
            for (let i = 0; i < places.length; i++) {
                probe.point(places[i]);
                yield probe.pause(places.length > 1 ? 150 : 0);
                yield* probe.shot(tag(i) + "-away");
                probe.check(probe.away(r) && r.opened === opens, tag(i) + ": the widget was not away for its picture");
                const s = probe.slot, ink = probe.face.inkRect, right = s.x + s.pad + s.cw;
                const spill = scene.quiet && !scene.spatial ? ink.x + ink.width - s.cw : 0;
                const area = r.seat.area;
                console.log("SEAT-PICTURE " + tag(i) + " " + (scene.floor || 4) + " "
                    + [area.x, area.y, area.width, area.height].join(" ") + (spill > 0
                    ? " " + [right + 1, s.y, Math.min(desk.width - right - 1, spill), s.ch].join(" ") : ""));
            }
            probe.point([0, 0]);
            root.surfaceReady = false;
            yield probe.expect(() => probe.home(r), scene.name + ": home again");
            probe.drop(r);
            probe.set("aioEnabled", false);
            yield probe.expect(() => aioLoader.item === null, scene.name + ": unloaded");
        }
    }

    // A desktop that barely draws shows too few frames for the window to close in
    // time: time ends the return, and the widget still leaves again.
    function* slowSteps() {
        yield probe.expect(() => probe.deskSwaps >= 1, "the slow desktop never drew", 20000);
        probe.set("aioEnabled", true);
        yield probe.expect(() => aioLoader.item !== null, "the widget never loaded", 20000);
        const r = probe.take();
        root.surfaceReady = true;
        yield probe.expect(() => probe.away(r), "leaves a slow desktop", 30000);
        const opens = r.opened;
        root.surfaceReady = false;
        root.surfaceReady = true;
        yield probe.expect(() => !r.surface.active, "a return waits on a desktop that barely draws", 2000);
        yield probe.expect(() => r.opened > opens && probe.away(r),
                           "a widget allowed out again never left a slow desktop", 30000);
    }

    readonly property var cutFiles: [Quickshell.env("PROBE_BEHIND"), Quickshell.env("PROBE_FRONT")]

    Timer {
        interval: 33
        repeat: true
        running: probe.music
        onTriggered: {
            probe.beat += 1;
            Services.AudioBars.levels = Array.from({ length: 40 },
                (_, i) => 0.15 + 0.8 * Math.abs(Math.sin((i + probe.beat) * 0.37)));
        }
    }

    // What Desktop.qml's widget wiring asks of the desktop around it.
    QtObject {
        id: root
        property bool active: true
        property bool surfaceReady: false
        property bool stageComposing: false
        property bool stageEditing: false
        property bool stageSpatial: false
        property bool itemOwnsWidgets: false
        property bool hostsVisualizer: false
        property bool plainVisualizer: false
        property bool stageCut: true
        property bool stageOn: true
        property bool widgetsShown: true
        property bool reloadReady: true
        property bool deckFrostEnabled: true
        property string videoUrl: ""
        property bool videoPaused: false
        property bool wallpaperLive: false
        property real deckFrost: 0
        readonly property real deckFrostFloor: 0.2
        readonly property rect deckFocusRect: Qt.rect(470, 240, 280, 280)
        readonly property string monitorName: "probe"
        readonly property string wallpaperPath: "/probe/wall"
        readonly property string wallpaperFit: "Cover"
        readonly property string stageMode: "parallax"
        readonly property var screen: ({ name: "probe" })
        readonly property real editGridSize: 32
        readonly property bool editGridSnap: true
        readonly property var addItems: [
            { id: "clock", enabled: probe.underOn },
            { id: "aio", enabled: Config.get("aioEnabled") },
            { id: "weather", enabled: probe.overOn },
            { id: "plugin:x", enabled: probe.tileOn },
            { id: "visualizer", enabled: true }
        ]
        function slotFor(id) {
            return id === "aio" ? probe.slot : id === "clock" ? underSlot : id === "weather" ? overSlot
                : id === "plugin:x" ? pluginTile : null;
        }
        function widgetValue(widget, suffix) { return Config.get(widget + suffix, root.monitorName); }
        function widgetDepth(id) { return Config.widgetDepth(id, root.monitorName); }
        function openWidgetMenu(widget, x, y) {}
        function stageRecordGesture(slot) {}

        //@desktop:widgetZ
        //@desktop:frost
        //@desktop:parts
        //@desktop:front
        //@desktop:covered
        //@desktop:paintedOver
        //@desktop:reach
        //@desktop:vcovered
    }
    QtObject {
        id: desktopIcons
        property var item: null
    }
    QtObject {
        id: stageSelection
        property bool inputBlocked: false
        property real framingDim: 0
        function widgetDragStarted(widget) {
            return { minX: -Infinity, maxX: Infinity, minY: -Infinity, maxY: Infinity };
        }
        function widgetDragMoved(widget, x, y) { return { x: x, y: y }; }
        function widgetDragEnded(widget, x, y) { return false; }
        function widgetDragCancelled(widget) {}
    }
    QtObject {
        id: depthPick
        property bool visible: false
    }
    QtObject {
        id: stagedLooks
        property var list: []
        readonly property int count: stagedLooks.list.length
        function itemAt(i) { return stagedLooks.list[i]; }
    }
    QtObject {
        id: plainLooks
        property var item: null
    }

    // Another widget in a host of its own, as Desktop.qml gives each one.
    component Neighbour: WidgetSlot {
        monitor: "probe"
        spatial: root.stageSpatial
        mouseNX: StageCfg.StageBackend.cursorNX
        mouseNY: StageCfg.StageBackend.cursorNY
        anchor: "free"
        Rectangle {
            implicitWidth: 100
            implicitHeight: 80
            color: "#e23a7a"
        }
    }

    FloatingWindow {
        id: win
        implicitWidth: 800
        implicitHeight: 600
        color: "#1d2733"
        property int kbWanted: 0
        function flashDrop(box) {}

        Item {
            id: desk
            anchors.fill: parent

            Item {
                id: desktopContent
                width: probe.logical.width || desk.width
                height: probe.logical.height || desk.height
                //@desktop:glass

                // detail under the widget, so a window one pixel off shows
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
                    model: 24
                    Rectangle {
                        required property int index
                        z: -2
                        y: index * 27
                        width: desk.width
                        height: 2
                        color: "#35485c"
                    }
                }
                Item {
                    id: itemCanvas
                    property bool active: false
                }
                Repeater {
                    id: stageLayers
                    model: 2
                    delegate: Stage.StageLayer {
                        required property int index
                        layerIndex: index + 1
                        screenName: root.monitorName
                        wallPath: root.wallpaperPath
                        mode: root.stageMode
                        url: probe.cuts[index]
                        fit: root.wallpaperFit
                        //@desktop:layerZ
                        mouseNX: StageCfg.StageBackend.cursorNX
                        mouseNY: StageCfg.StageBackend.cursorNY
                        spatial: root.stageSpatial
                    }
                }
                //@desktop:frostCover
                //@desktop:widgetCover
                Item {
                    anchors.fill: parent
                    z: root.widgetZ("clock")
                    Neighbour {
                        id: underSlot
                        widget: "clock"
                        depthV: root.widgetDepth("clock")
                        z: root.widgetZ("clock")
                        visible: probe.underOn
                        freeX: probe.underAt.x
                        freeY: probe.underAt.y
                    }
                }
                //@desktop:aio
                // the shell's own tile, painted over the all-in-one as its host declares it
                PluginDesktopSlot {
                    id: pluginTile
                    pluginId: "x"
                    monitor: "probe"
                    contentUrl: Quickshell.env("PROBE_TILE")
                    z: root.widgetZ("x")
                    visible: probe.tileOn
                    spatial: root.stageSpatial
                    mouseNX: StageCfg.StageBackend.cursorNX
                    mouseNY: StageCfg.StageBackend.cursorNY
                }
                Item {
                    anchors.fill: parent
                    z: root.widgetZ("weather")
                    Neighbour {
                        id: overSlot
                        widget: "weather"
                        depthV: root.widgetDepth("weather")
                        z: root.widgetZ("weather")
                        visible: probe.overOn
                        freeX: probe.overAt.x
                        freeY: probe.overAt.y
                    }
                }
            }
            //@desktop:haze
        }
        Connections {
            target: desk.Window.window
            function onFrameSwapped() { probe.deskSwaps += 1; }
        }
    }
}
