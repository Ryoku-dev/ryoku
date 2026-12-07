pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// a live schematic of how a window manager arranges windows, drawn as an instrument:
// hairline window frames filled with a dot matrix, a mono tag in each, a readout in the
// corner. mode "dwindle" (Hyprland): every new window splits the focused one along its
// longer side and the frames re-flow on the move curve, up to five, then they close back
// to one. mode "scroll" (niri): a strip of columns wider than the screen slides sideways
// under a fixed viewport frame, a new column appending at the right. A step every 2.4 s
// while `running`; otherwise it stands still mid-story. `tone` (0..1) runs from dim fg3
// dots to full fg with the focused window in sel
Item {
    id: root

    property string mode: "dwindle"
    property real tone: 1
    property real unit: 1
    property bool running: false

    readonly property real _u: root.unit
    readonly property real _gap: Math.round(8 * root._u)
    readonly property bool _scroll: root.mode === "scroll"
    readonly property var _tags: ["TERM", "WEB", "FILES", "EDIT", "MUSIC", "CHAT", "MAIL", "NOTES"]

    function _mix(a, b, t) {
        return Qt.rgba(a.r + (b.r - a.r) * t, a.g + (b.g - a.g) * t, a.b + (b.b - a.b) * t,
            a.a + (b.a - a.a) * t);
    }
    readonly property color _frame: root._mix(Lithic.fg3, Lithic.fg, root.tone)
    readonly property color _focus: root._mix(Lithic.fg3, Lithic.sel, root.tone)
    readonly property color _ink: root._mix(Lithic.fg3, Lithic.fg2, root.tone)

    // ───────────── the dot matrix ─────────────

    // the tiles are drawn in device pixels and laid at 1/dpr, so every dot lands whole on
    // the screen's own grid at any scale
    readonly property real _dpr: Math.max(1, Screen.devicePixelRatio)
    readonly property int _cell: Math.max(4, Math.round(7 * root._u * root._dpr))

    component DotCell: Canvas {
        id: cell
        property color ink: Lithic.fg
        property real dot: 1
        property string url: ""
        property bool _fresh: false
        width: root._cell
        height: root._cell
        opacity: 0
        enabled: false
        renderTarget: Canvas.Image
        onInkChanged: cell.requestPaint()
        onDotChanged: cell.requestPaint()
        onWidthChanged: cell.requestPaint()
        onPaint: {
            const ctx = cell.getContext("2d");
            ctx.clearRect(0, 0, cell.width, cell.height);
            ctx.fillStyle = cell.ink;
            ctx.beginPath();
            ctx.arc(cell.width / 2, cell.height / 2, cell.dot, 0, Math.PI * 2);
            ctx.fill();
            cell._fresh = true;
        }
        // read the cell once per paint
        onPainted: {
            if (!cell._fresh)
                return;
            cell._fresh = false;
            cell.url = cell.toDataURL("image/png");
        }
    }

    DotCell { id: dimCell; ink: Lithic.fg3; dot: Math.max(1, 0.9 * root._u * root._dpr) }
    DotCell { id: fgCell; ink: Lithic.fg; dot: Math.max(1, 1.0 * root._u * root._dpr) }
    DotCell { id: selCell; ink: Lithic.sel; dot: Math.max(1.2, 1.25 * root._u * root._dpr) }

    component Dots: Item {
        id: dots
        property string source: ""
        clip: true
        Image {
            width: dots.width * root._dpr
            height: dots.height * root._dpr
            scale: 1 / root._dpr
            transformOrigin: Item.TopLeft
            fillMode: Image.Tile
            horizontalAlignment: Image.AlignLeft
            verticalAlignment: Image.AlignTop
            source: dots.source
            visible: dots.source.length > 0
            smooth: false
            cache: true
        }
    }

    // one window: a dot-matrix fill (dim fg3 dots crossfading to fg, sel when focused, by
    // tone), a hairline frame, its tag. A ghost (off the screen) is a faint fg3 outline
    component Pane: Item {
        id: pane
        property string tag: ""
        property bool focused: false
        property bool ghost: false
        property real fade: 1

        readonly property color _line: pane.ghost ? Lithic.alpha(Lithic.fg3, 0.5)
            : pane.focused ? root._focus : root._frame

        opacity: pane.fade

        Dots {
            anchors.fill: parent
            anchors.margins: Math.round(3 * root._u)
            source: dimCell.url
            opacity: pane.ghost ? 0.3 : (1 - root.tone) * 0.85
            visible: opacity > 0.01
        }
        Dots {
            anchors.fill: parent
            anchors.margins: Math.round(3 * root._u)
            source: pane.focused ? selCell.url : fgCell.url
            opacity: pane.ghost ? 0 : root.tone * (pane.focused ? 0.85 : 0.42)
            visible: opacity > 0.01
        }
        Rectangle {
            anchors.fill: parent
            color: "transparent"
            border.width: 1
            border.color: pane._line
        }
        // a title bar line under the tag, the window's own chrome
        Rectangle {
            x: 1
            y: Math.round(20 * root._u)
            width: Math.max(0, pane.width - 2)
            height: 1
            color: pane._line
            opacity: 0.5
            visible: pane.height > 40 * root._u
        }
        Rectangle {
            x: 1
            y: 1
            width: Math.max(0, pane.width - 2)
            height: Math.min(pane.height - 2, Math.round(19 * root._u))
            color: Lithic.ground
            visible: pane.height > 40 * root._u
        }
        Label {
            x: Math.round(7 * root._u)
            y: Math.round(5 * root._u)
            visible: pane.height > 40 * root._u && pane.width > 60 * root._u
            text: pane.tag
            typeRole: "monoSm"
            ink: pane.ghost ? Lithic.alpha(Lithic.fg3, 0.6) : pane.focused ? root._focus : root._ink
            font.pixelSize: Math.max(7, Math.round(9 * root._u))
            lineHeight: Math.round(11 * root._u)
            elide: Text.ElideNone
        }
    }

    readonly property var _move: [0.65, 0, 0.35, 1, 1, 1]

    // ───────────── dwindle ─────────────

    // windows in 0..1 of the box: {wid, nx, ny, nw, nh, ntag, closing}
    ListModel { id: wins }
    property int _serial: 0

    function _dwindleReset() {
        wins.clear();
        root._serial = 0;
        root._addWindow({ x: 0, y: 0, w: 1, h: 1 }, null);
        // the still picture: three windows already split
        root._split(false);
        root._split(false);
    }

    function _addWindow(rect, from) {
        const start = from || rect;
        wins.append({ wid: root._serial, ntag: root._tags[root._serial % root._tags.length],
            nx: start.x, ny: start.y, nw: start.w, nh: start.h, closing: false });
        root._serial++;
        if (from)
            Qt.callLater(() => {
                const i = wins.count - 1;
                if (i >= 0) {
                    wins.setProperty(i, "nx", rect.x);
                    wins.setProperty(i, "ny", rect.y);
                    wins.setProperty(i, "nw", rect.w);
                    wins.setProperty(i, "nh", rect.h);
                }
            });
    }

    // the focused (newest) window gives up half of itself along its longer side
    function _split(animate) {
        const i = wins.count - 1;
        const g = wins.get(i);
        const r = { x: g.nx, y: g.ny, w: g.nw, h: g.nh };
        const aw = r.w * Math.max(1, dwindle.width), ah = r.h * Math.max(1, dwindle.height);
        let keep, give, from;
        if (aw >= ah) {
            keep = { w: r.w / 2, h: r.h };
            give = { x: r.x + r.w / 2, y: r.y, w: r.w / 2, h: r.h };
            from = { x: r.x + r.w, y: r.y, w: 0, h: r.h };
        } else {
            keep = { w: r.w, h: r.h / 2 };
            give = { x: r.x, y: r.y + r.h / 2, w: r.w, h: r.h / 2 };
            from = { x: r.x, y: r.y + r.h, w: r.w, h: 0 };
        }
        wins.setProperty(i, "nw", keep.w);
        wins.setProperty(i, "nh", keep.h);
        root._addWindow(give, animate ? from : null);
    }

    function _dwindleStep() {
        if (wins.count < 5) {
            root._split(true);
            return;
        }
        // all but the first close; the first takes the whole screen again
        for (let i = 1; i < wins.count; i++)
            wins.setProperty(i, "closing", true);
        wins.setProperty(0, "nw", 1);
        wins.setProperty(0, "nh", 1);
        closeLater.restart();
    }

    Timer {
        id: closeLater
        interval: 260
        onTriggered: {
            while (wins.count > 1)
                wins.remove(wins.count - 1);
        }
    }

    Item {
        id: dwindle
        width: parent.width
        height: Math.max(0, parent.height - root._foot)
        visible: !root._scroll

        Repeater {
            model: wins

            Pane {
                id: win
                required property int index
                required property real nx
                required property real ny
                required property real nw
                required property real nh
                required property string ntag
                required property bool closing

                // the model's numbers drive a geometry of their own, so the move curve can run
                property real gx: win.nx
                property real gy: win.ny
                property real gw: win.nw
                property real gh: win.nh
                Behavior on gx { enabled: !Lithic.reduceMotion; NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: root._move } }
                Behavior on gy { enabled: !Lithic.reduceMotion; NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: root._move } }
                Behavior on gw { enabled: !Lithic.reduceMotion; NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: root._move } }
                Behavior on gh { enabled: !Lithic.reduceMotion; NumberAnimation { duration: 360; easing.type: Easing.BezierSpline; easing.bezierCurve: root._move } }

                x: Math.round(win.gx * dwindle.width + root._gap / 2)
                y: Math.round(win.gy * dwindle.height + root._gap / 2)
                width: Math.max(0, Math.round(win.gw * dwindle.width - root._gap))
                height: Math.max(0, Math.round(win.gh * dwindle.height - root._gap))
                tag: win.ntag
                focused: win.index === wins.count - 1 && !win.closing
                fade: win.closing ? 0 : 1
                Behavior on fade { NumberAnimation { duration: 230; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.7, 0, 0.84, 0, 1, 1] } }
            }
        }
    }

    // ───────────── scroll (niri) ─────────────

    // niri with Ryoku's defaults: the screen is a fixed viewport onto an endless strip of
    // columns (preset widths 1/3, 1/2, 2/3 of the screen, never resized by others). Opening a
    // window inserts a column right of the focused one, focused at once with a quick fade and
    // scale in; the view moves only as far as it must to show the focused column whole
    // (center-focused-column never). The view is clamped like niri's: while the strip is
    // wider than the screen there is no gap at either end, while it fits it stands whole
    // (from the left edge, or centred when it is a lone column). Consume moves the focused
    // window into the left column's stack and its emptied column closes. Widths and the view
    // run on niri's spring (critically damped, stiffness 800) frame by frame, and the clamp
    // holds on every frame. The strip is drawn twice: a dim ghost everywhere, and full
    // strength clipped exactly to the screen frame.
    //
    // columns, left to right: {cid, tw (target width, of the screen), stack, fs (focused
    // slot), tags ("A|B"), arrive (the slot that plays its arrival when it appears, or -1),
    // arriveKind (0 open, 1 travel in from fromDx), fromDx, dying (closing column)}
    ListModel { id: cols }
    // animated per column, index-aligned with cols: widths and their speeds
    property var _aw: []
    property var _av: []
    // left edges from the animated widths, their sum, and the drawn view offset
    property var _px: []
    property real _totalA: 0
    property real _off: 0
    // the view's spring and its goal
    property real _view: 0
    property real _viewV: 0
    property real _viewT: 0
    property int _focusIdx: 0
    property bool _snap: false
    property bool _moving: false
    property int _step: 0
    property string _action: ""
    property real _stripIn: 1
    // the curve the slot re-flow and the travelling window use, close to the spring
    readonly property var _spring: [0.2, 0.9, 0.25, 1, 1, 1]
    readonly property real _omega: Math.sqrt(800)

    // the story, one niri action per step, then a fresh start
    readonly property var _story: [
        { op: "open", w: 1 / 2 },
        { op: "open", w: 1 / 2 },
        { op: "open", w: 1 / 3 },
        { op: "consume" },
        { op: "left" },
        { op: "left" },
        { op: "open", w: 2 / 3 },
        { op: "reset" }
    ]

    // the range the drawn view may take for a strip `total` wide: no gap at either end
    // while it is wider than the screen, the whole strip on screen while it fits
    function _range(total) {
        return total > 1 ? [0, total - 1] : [total - 1, 0];
    }

    // the target layout (closing columns already gone)
    function _targets() {
        const xs = [];
        let x = 0, live = 0;
        for (let i = 0; i < cols.count; i++) {
            const c = cols.get(i);
            xs.push(x);
            x += c.tw;
            if (!c.dying)
                live++;
        }
        return { xs: xs, total: x, live: live };
    }

    // the least move that shows the focused column whole, inside the clamp; a lone column
    // is centred, a strip that fits starts at the left edge
    function _ensure() {
        if (cols.count === 0)
            return;
        const t = root._targets();
        let v;
        if (t.live <= 1 && t.total <= 1) {
            v = (t.total - 1) / 2;
        } else if (t.total <= 1) {
            v = 0;
        } else {
            const x0 = t.xs[root._focusIdx];
            const x1 = x0 + cols.get(root._focusIdx).tw;
            v = root._viewT;
            if (x0 < v)
                v = x0;
            else if (x1 > v + 1)
                v = x1 - 1;
            v = Math.max(0, Math.min(t.total - 1, v));
        }
        root._viewT = v;
        root._kick();
    }

    // start the springs (or, without motion, land everything at once)
    function _kick() {
        if (root._snap || Lithic.reduceMotion) {
            const aw = [];
            for (let i = 0; i < cols.count; i++)
                aw.push(cols.get(i).tw);
            root._aw = aw;
            root._av = aw.map(() => 0);
            root._view = root._viewT;
            root._viewV = 0;
            root._dropDead();
            root._publish();
            return;
        }
        root._moving = true;
    }

    // positions, the strip's length and the clamped view from the animated widths
    function _publish() {
        const px = [];
        let x = 0;
        for (let i = 0; i < root._aw.length; i++) {
            px.push(x);
            x += Math.max(0, root._aw[i]);
        }
        root._px = px;
        root._totalA = x;
        const r = root._range(x);
        root._off = Math.max(r[0], Math.min(r[1], root._view));
    }

    // closed columns leave the model once they have folded away
    function _dropDead() {
        for (let i = cols.count - 1; i >= 0; i--) {
            if (cols.get(i).dying && Math.abs(root._aw[i] || 0) < 0.001) {
                cols.remove(i);
                const aw = root._aw.slice(), av = root._av.slice();
                aw.splice(i, 1);
                av.splice(i, 1);
                root._aw = aw;
                root._av = av;
                if (root._focusIdx > i)
                    root._focusIdx--;
            }
        }
    }

    // one frame of the critically damped springs (substeps keep it stable at any rate)
    function _tick(dt) {
        const w = root._omega;
        const aw = root._aw.slice(), av = root._av.slice();
        let view = root._view, vv = root._viewV;
        let left = Math.min(0.05, Math.max(0, dt));
        while (left > 0) {
            const h = Math.min(left, 1 / 240);
            left -= h;
            for (let i = 0; i < aw.length; i++) {
                const target = cols.get(i).tw;
                const acc = w * w * (target - aw[i]) - 2 * w * av[i];
                av[i] += acc * h;
                aw[i] += av[i] * h;
            }
            const accV = w * w * (root._viewT - view) - 2 * w * vv;
            vv += accV * h;
            view += vv * h;
        }
        let still = Math.abs(root._viewT - view) < 0.0005 && Math.abs(vv) < 0.005;
        for (let i = 0; i < aw.length; i++) {
            const target = cols.get(i).tw;
            if (Math.abs(target - aw[i]) < 0.0005 && Math.abs(av[i]) < 0.005) {
                aw[i] = target;
                av[i] = 0;
            } else {
                still = false;
            }
        }
        if (still) {
            view = root._viewT;
            vv = 0;
        }
        root._aw = aw;
        root._av = av;
        root._view = view;
        root._viewV = vv;
        root._dropDead();
        root._publish();
        if (still)
            root._moving = false;
    }

    FrameAnimation {
        running: root._moving && root._scroll
        onTriggered: root._tick(frameTime)
    }

    function _two(n) {
        return (n < 10 ? "0" : "") + n;
    }

    function _open(w) {
        const at = cols.count === 0 ? 0 : root._focusIdx + 1;
        cols.insert(at, { cid: root._serial, tw: w, stack: 1, fs: 0,
            tags: root._tags[root._serial % root._tags.length], arrive: root._snap ? -1 : 0,
            arriveKind: 0, fromDx: 0, dying: false });
        // the new column grows out of nothing beside its neighbour, which slide to make room
        const aw = root._aw.slice(), av = root._av.slice();
        aw.splice(at, 0, 0);
        av.splice(at, 0, 0);
        root._aw = aw;
        root._av = av;
        root._serial++;
        root._focusIdx = at;
        root._publish();
        root._ensure();
        root._action = "OPEN  COLUMN " + root._two(at + 1);
    }

    function _consume() {
        const f = root._focusIdx;
        if (f < 1)
            return;
        const left = cols.get(f - 1);
        const moved = String(cols.get(f).tags).split("|")[0];
        const slot = left.stack;
        // the window travels from its own column into the stack: it starts where it stood
        const fromDx = (root._px[f] || 0) - (root._px[f - 1] || 0);
        cols.setProperty(f - 1, "tags", left.tags + "|" + moved);
        cols.setProperty(f - 1, "fromDx", fromDx);
        cols.setProperty(f - 1, "arriveKind", 1);
        cols.setProperty(f - 1, "arrive", root._snap ? -1 : slot);
        cols.setProperty(f - 1, "fs", slot);
        cols.setProperty(f - 1, "stack", slot + 1);
        // its emptied column closes: it folds to nothing and leaves
        cols.setProperty(f, "stack", 0);
        cols.setProperty(f, "dying", true);
        cols.setProperty(f, "tw", 0);
        root._focusIdx = f - 1;
        root._ensure();
        root._action = "CONSUME  INTO COLUMN " + root._two(f);
    }

    function _left() {
        root._focusIdx = Math.max(0, root._focusIdx - 1);
        root._ensure();
        root._action = "FOCUS LEFT  COLUMN " + root._two(root._focusIdx + 1);
    }

    function _do(step) {
        if (step.op === "open")
            root._open(step.w);
        else if (step.op === "consume")
            root._consume();
        else if (step.op === "left")
            root._left();
    }

    // one centred half column
    function _fresh() {
        root._moving = false;
        cols.clear();
        root._aw = [];
        root._av = [];
        root._serial = 0;
        root._focusIdx = 0;
        root._viewT = 0;
        root._snap = true;
        root._open(1 / 2);
        root._snap = false;
        root._action = "COLUMN 01";
        root._step = 0;
    }

    // the still picture: three steps in, the strip already past the screen's edge
    function _scrollReset() {
        root._fresh();
        root._snap = true;
        for (let i = 0; i < 3; i++)
            root._do(root._story[i]);
        root._snap = false;
        root._step = 3;
    }

    function _scrollStep() {
        const step = root._story[root._step % root._story.length];
        root._step = (root._step + 1) % root._story.length;
        if (step.op === "reset") {
            if (Lithic.reduceMotion) {
                root._fresh();
                return;
            }
            restart.restart();
            return;
        }
        root._do(step);
    }

    // the strip fades out, starts again with one column, and fades back in
    SequentialAnimation {
        id: restart
        NumberAnimation { target: root; property: "_stripIn"; to: 0; duration: 230; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.7, 0, 0.84, 0, 1, 1] }
        ScriptAction { script: root._fresh() }
        NumberAnimation { target: root; property: "_stripIn"; to: 1; duration: 420; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1] }
    }

    // one copy of the strip; its x is the strip's origin
    component StripLayer: Item {
        id: strip
        property bool ghost: false
        width: Math.max(1, root._totalA) * scroll.vw
        height: scroll.vh

        Repeater {
            model: cols

            Item {
                id: col
                required property int index
                required property real tw
                required property int stack
                required property int fs
                required property string tags
                required property int arrive
                required property int arriveKind
                required property real fromDx

                // a column taking a window in draws over its neighbours while it travels
                z: col.arriveKind === 1 ? 1 : 0

                readonly property var _names: String(col.tags).split("|")
                // place and width from the springs, so neighbours slide as a column grows
                // in or folds away
                readonly property real _w: root._aw[col.index] || 0
                x: Math.round((root._px[col.index] || 0) * scroll.vw + root._gap / 2)
                y: Math.round(root._gap / 2)
                width: Math.max(0, Math.round(col._w * scroll.vw - root._gap))
                height: Math.max(0, Math.round(scroll.vh - root._gap))
                visible: col.width > 0

                Repeater {
                    model: 3

                    Item {
                        id: slot
                        required property int index
                        readonly property bool shown: slot.index < col.stack
                        readonly property real _h: (col.height + root._gap) / Math.max(1, col.stack)

                        visible: slot.shown
                        x: 0
                        y: Math.round(slot.index * slot._h)
                        width: col.width
                        height: Math.max(0, Math.round(slot._h - root._gap))
                        Behavior on y {
                            enabled: !Lithic.reduceMotion && !root._snap
                            NumberAnimation { duration: 380; easing.type: Easing.BezierSpline; easing.bezierCurve: root._spring }
                        }
                        Behavior on height {
                            enabled: !Lithic.reduceMotion && !root._snap
                            NumberAnimation { duration: 380; easing.type: Easing.BezierSpline; easing.bezierCurve: root._spring }
                        }

                        // niri's open: a quick fade and a scale up from 0.9, ease-out expo. A
                        // consumed window instead travels from where it stood into its slot
                        property real _b: 1
                        property real _p: 1
                        function arriveIfNew() {
                            if (!slot.shown || slot.index !== col.arrive || Lithic.reduceMotion || root._snap)
                                return;
                            if (col.arriveKind === 1) {
                                slot._p = 0;
                                travel.restart();
                                return;
                            }
                            slot._b = 0;
                            born.restart();
                        }
                        onShownChanged: slot.arriveIfNew()
                        Component.onCompleted: slot.arriveIfNew()
                        NumberAnimation {
                            id: born
                            target: slot
                            property: "_b"
                            to: 1
                            duration: 190
                            easing.type: Easing.OutExpo
                        }
                        NumberAnimation {
                            id: travel
                            target: slot
                            property: "_p"
                            to: 1
                            duration: 380
                            easing.type: Easing.BezierSpline
                            easing.bezierCurve: root._spring
                        }

                        Pane {
                            anchors.fill: parent
                            ghost: strip.ghost
                            tag: col._names[slot.index] || ""
                            focused: !strip.ghost && col.index === root._focusIdx && slot.index === col.fs
                            opacity: slot._b
                            scale: 0.9 + 0.1 * slot._b
                            transform: Translate {
                                x: Math.round(col.fromDx * scroll.vw * (1 - slot._p))
                                y: Math.round(-slot.y * (1 - slot._p))
                            }
                        }
                    }
                }
            }
        }
    }

    Item {
        id: scroll
        width: parent.width
        height: Math.max(0, parent.height - root._foot)
        visible: root._scroll
        clip: true

        // the screen: a 16:10 frame centred, the strip runs past it on both sides
        readonly property real vy: Math.round(6 * root._u)
        readonly property real vh: Math.max(0, scroll.height - scroll.vy * 2)
        readonly property real vw: Math.round(Math.min(scroll.width * 0.62, scroll.vh * 1.6))
        readonly property real vx: Math.round((scroll.width - scroll.vw) / 2)

        // what is off the screen: the strip as a ghost
        StripLayer {
            ghost: true
            x: Math.round(scroll.vx - root._off * scroll.vw)
            y: scroll.vy
            opacity: root._stripIn
        }

        // the screen: the strip at full strength, clipped exactly at the frame
        Item {
            x: scroll.vx
            y: scroll.vy
            width: scroll.vw
            height: scroll.vh
            clip: true

            Rectangle {
                anchors.fill: parent
                color: Lithic.ground
            }
            StripLayer {
                x: Math.round(-root._off * scroll.vw)
                opacity: root._stripIn
            }
        }

        // the screen's frame: a hairline and sel corners at full tone
        Rectangle {
            x: scroll.vx
            y: scroll.vy
            width: scroll.vw
            height: scroll.vh
            color: "transparent"
            border.width: 1
            border.color: root._mix(Lithic.vein, Lithic.edge, root.tone)
        }
        Brackets {
            x: scroll.vx
            y: scroll.vy
            width: scroll.vw
            height: scroll.vh
            arm: Math.round(14 * root._u)
            line: Math.max(1, Math.round(1.25 * root._u))
            outset: Math.round(4 * root._u)
            color: root._focus
        }
    }

    // ───────────── the footer: readout, and for scroll the strip's track ─────────────

    readonly property real _foot: Math.round(22 * root._u)

    Label {
        id: readout
        x: Math.round(root._gap / 2)
        y: root.height - root._foot + Math.round((root._foot - height) / 2)
        text: root._scroll
            ? "NIRI  " + root._action
            : "DWINDLE  " + (wins.count < 10 ? "0" : "") + wins.count + " WINDOWS"
        typeRole: "monoSm"
        ink: root._ink
        font.pixelSize: Math.max(7, Math.round(9 * root._u))
        lineHeight: Math.round(11 * root._u)
        elide: Text.ElideNone
    }

    // where the screen sits on the strip: a hairline track for the strip, the screen's
    // stretch on it in sel
    Item {
        id: track
        visible: root._scroll
        x: Math.round(root.width * 0.42)
        width: Math.max(0, root.width - x - Math.round(root._gap / 2))
        y: Math.round(readout.y + readout.height / 2)
        height: 1
        readonly property real lo: Math.min(0, root._off)
        readonly property real hi: Math.max(root._totalA, root._off + 1)
        readonly property real span: Math.max(0.001, track.hi - track.lo)
        Rectangle {
            x: Math.round(track.width * (0 - track.lo) / track.span)
            width: Math.round(track.width * root._totalA / track.span)
            height: 1
            color: Lithic.vein
        }
        Rectangle {
            x: Math.round(track.width * (root._off - track.lo) / track.span)
            y: -1
            width: Math.max(2, Math.round(track.width / track.span))
            height: 3
            color: root._focus
        }
    }

    Timer {
        interval: root._scroll ? 1800 : 2400
        repeat: true
        running: root.running && root.visible && !Lithic.reduceMotion && root.width > 0
        onTriggered: {
            if (root._scroll)
                root._scrollStep();
            else
                root._dwindleStep();
        }
    }

    onModeChanged: root._reset()
    Component.onCompleted: root._reset()
    function _reset() {
        if (root._scroll)
            root._scrollReset();
        else
            root._dwindleReset();
    }
}
