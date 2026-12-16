pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Blobs
import Ryoku.Ui.Singletons
import "shellcontrols.js" as Controls
import "handwriting.js" as Hand

// Voice Control's "show numbers" and "show grid". `ryoku agent voice` sends
// the marks in output-local logical pixels; each is drawn as a keycap, on the
// control or in the middle of its grid cell. The window takes no input, so the
// pointer and keyboard still reach the app underneath.
Scope {
    id: root

    property var marks: null
    // where "show numbers" looks for the shell's own windows: the shell body
    property QtObject scanRoot: null

    // an agent's notes: circles, boxes, arrows, numbered
    // steps, pen strokes and handwriting over the screen, added one by one, gone
    // after 20 s (60 s for steps and writing) or on request. A ListModel, so a
    // new note leaves the ones already drawn alone instead of redrawing them.
    property string notesOutput: ""
    ListModel { id: notesModel }

    BusIpcHandler {
        target: "voicemarks"
        function show(json: string): void { root.marks = JSON.parse(json); }
        function hide(): void { root.marks = null; }
        function draw(json: string): void {
            const note = JSON.parse(json);
            if (note.output !== root.notesOutput)
                notesModel.clear();
            root.notesOutput = note.output;
            const life = note.kind === "write" || note.kind === "step" ? 60000 : 20000;
            notesModel.append({ json: json, until: Date.now() + life });
            root.expire();
        }
        function erase(): void { notesModel.clear(); }
        // the shell's own clickable parts on an output, as [[x, y, w, h], ...]
        // in output-local pixels: the bar, quick settings and the dock are no
        // app's windows, so the accessibility snapshot never lists them
        function controls(output: string): string { return JSON.stringify(root.controlsOn(output)); }
    }

    function controlsOn(output: string): var {
        const panels = [];
        const seen = new Set();
        const walk = (o, depth) => {
            if (!o || depth > 64 || seen.has(o))
                return;
            seen.add(o);
            if (o.exclusionMode !== undefined && o.contentItem !== undefined) {
                if (o.visible && o.screen?.name === output && o.contentItem !== null)
                    panels.push(o);
                return;
            }
            for (const child of ObjectTree.childrenOf(o))
                walk(child, depth + 1);
        };
        walk(root.scanRoot, 0);

        const zoneOf = w => w.exclusionMode === ExclusionMode.Ignore ? -1
            : w.exclusionMode === ExclusionMode.Auto ? (w.anchors.top !== w.anchors.bottom ? w.height : w.width)
            : w.exclusiveZone;
        const screen = panels[0]?.screen;
        if (!screen)
            return [];
        const zones = panels.map(w => ({ edge: Controls.zoneEdge(w.anchors), size: zoneOf(w) }));
        const usable = Controls.usableArea(screen.width, screen.height, zones);
        const full = { x: 0, y: 0, w: screen.width, h: screen.height };

        const rects = [];
        for (const w of panels) {
            // a surface under the app windows, like the desktop's icons, is covered
            if (w === marksLoader.item || w.aboveWindows === false)
                continue;
            const at = Controls.place({ anchors: w.anchors, margins: w.margins, w: w.width, h: w.height },
                zoneOf(w) !== 0 ? full : usable);
            const content = w.contentItem;
            const scan = (it, clip) => {
                if (!it.visible || it.opacity < 0.05 || it.scale < 0.05)
                    return;
                const p = it.mapToItem(content, 0, 0);
                const box = { x: p.x, y: p.y, w: it.width, h: it.height };
                if (root.clickable(it)) {
                    const x0 = Math.max(box.x, clip.x), y0 = Math.max(box.y, clip.y);
                    const x1 = Math.min(box.x + box.w, clip.x + clip.w), y1 = Math.min(box.y + box.h, clip.y + clip.h);
                    if (x1 > x0 && y1 > y0)
                        rects.push({ x: at.x + x0, y: at.y + y0, w: x1 - x0, h: y1 - y0 });
                }
                const inner = it.clip ? { x: Math.max(box.x, clip.x), y: Math.max(box.y, clip.y),
                    w: Math.min(box.x + box.w, clip.x + clip.w) - Math.max(box.x, clip.x),
                    h: Math.min(box.y + box.h, clip.y + clip.h) - Math.max(box.y, clip.y) } : clip;
                for (const child of it.children)
                    scan(child, inner);
            };
            scan(content, { x: 0, y: 0, w: w.width, h: w.height });
        }
        return Controls.tidy(rects, screen.width, screen.height);
    }

    // what a click does something to: a mouse area that takes a button, a
    // button, a text field, or an item with a tap handler
    function clickable(it: var): bool {
        if (!it.enabled)
            return false;
        if (it.pressAndHoldInterval !== undefined && it.acceptedButtons !== undefined)
            return it.acceptedButtons !== Qt.NoButton;
        if (it.autoRepeatDelay !== undefined && it.down !== undefined)
            return true;
        if (it.cursorPosition !== undefined && it.readOnly === false)
            return true;
        for (const r of it.resources ?? [])
            if (r?.gesturePolicy !== undefined && r.enabled)
                return true;
        return false;
    }

    function expire(): void {
        const now = Date.now();
        let next = Infinity;
        for (let i = notesModel.count - 1; i >= 0; i--) {
            const until = notesModel.get(i).until;
            if (until <= now)
                notesModel.remove(i);
            else
                next = Math.min(next, until);
        }
        if (next < Infinity) {
            notesTimer.interval = Math.max(1, next - now);
            notesTimer.restart();
        }
    }
    Timer {
        id: notesTimer
        onTriggered: root.expire()
    }

    // A hand-drawn loop around a box: it starts at the upper left, sweeps a
    // little past a full turn and drifts outward, so its ends never meet.
    function loop(w: real, h: real): var {
        const rx = w / 2 + 12, ry = h / 2 + 10, pts = [];
        for (let i = 0; i <= 56; i++) {
            const t = -2.4 + i / 56 * Math.PI * 2.15;
            const grow = 1 + 0.06 * i / 56 + 0.02 * Math.sin(i * 0.9);
            pts.push(Qt.point(w / 2 + Math.cos(t) * rx * grow, h / 2 + Math.sin(t) * ry * grow));
        }
        return pts;
    }

    // an underline that bows a little and hooks up at its end
    function underline(w: real, h: real): var {
        const pts = [];
        for (let i = 0; i <= 20; i++)
            pts.push(Qt.point(-4 + i / 20 * (w + 8), h + 6 + Math.sin(i / 20 * Math.PI) * 3));
        pts.push(Qt.point(w + 10, h + 1));
        return pts;
    }

    // an arrow from up and to the left that stops short of the box's corner
    function arrow(w: real, h: real): var {
        return root.curveArrow(Qt.point(-96, -72), Qt.point(-6, -6), 10);
    }

    // a line from a to b that bows `bow` px to its left, with an open head at b
    function curveArrow(a: point, b: point, bow: real): var {
        const dx = b.x - a.x, dy = b.y - a.y, d = Math.max(1, Math.hypot(dx, dy));
        const nx = dy / d, ny = -dx / d, pts = [];
        for (let i = 0; i <= 16; i++) {
            const f = i / 16, out = Math.sin(f * Math.PI) * bow;
            pts.push(Qt.point(a.x + dx * f + nx * out, a.y + dy * f + ny * out));
        }
        const end = pts[15], ex = b.x - end.x, ey = b.y - end.y, el = Math.max(1, Math.hypot(ex, ey));
        const head = turn => {
            const c = Math.cos(turn), s = Math.sin(turn);
            return Qt.point(b.x - (ex * c - ey * s) / el * 17, b.y - (ex * s + ey * c) / el * 17);
        };
        return pts.concat([head(0.5), b, head(-0.5)]);
    }

    // a box drawn by hand: a squarish loop that starts at the upper left,
    // wobbles a little and runs past its start, drifting outward
    function box(w: real, h: real): var {
        const a = w / 2 + 8, b = h / 2 + 8, phase = Math.random() * 6, pts = [];
        for (let i = 0; i <= 72; i++) {
            const t = -2.6 + i / 72 * Math.PI * 2.05;
            const c = Math.cos(t), s = Math.sin(t);
            const grow = 1 + 0.02 * i / 72 + 0.01 * Math.sin(i * 0.7 + phase);
            pts.push(Qt.point(w / 2 + Math.sign(c) * Math.pow(Math.abs(c), 0.25) * a * grow,
                h / 2 + Math.sign(s) * Math.pow(Math.abs(s), 0.25) * b * grow));
        }
        return pts;
    }

    // a step's badge sits up and to the left of its box, or on the other
    // side when the box is too near the screen's left or top edge
    function stepBadge(m: var): point {
        return Qt.point(m.x > 170 ? -150 : m.w + 60, m.y > 140 ? -92 : m.h + 92);
    }
    function stepArrow(m: var): var {
        const c = root.stepBadge(m);
        const tip = Qt.point(c.x < 0 ? -6 : m.w + 6, c.y < 0 ? -6 : m.h + 6);
        // it leaves the badge from below (or above), clear of the words beside it
        const from = Qt.point(c.x, c.y + (c.y < 0 ? 22 : -22));
        return root.curveArrow(from, tip, (tip.x > from.x) === (tip.y > from.y) ? -22 : 22);
    }

    function inkLength(pts: var): real {
        let n = 0;
        for (let i = 1; i < pts.length; i++)
            n += Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y);
        return n;
    }

    LazyLoader {
        active: notesModel.count > 0
        PanelWindow {
            id: notesWin

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")

            screen: Quickshell.screens.find(scr => scr.name === root.notesOutput) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-agent-notes"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            Repeater {
                model: notesModel
                delegate: Item {
                    id: note
                    required property string json
                    readonly property var m: JSON.parse(json)
                    readonly property string kind: m.kind ?? "underline"
                    // pen points are output-local; the rest are relative to the box
                    readonly property var ink: kind === "pen" ? (m.points ?? []).map(p => Qt.point(p[0] - x, p[1] - y))
                        : kind === "circle" ? root.loop(width, height)
                        : kind === "box" ? root.box(width, height)
                        : kind === "arrow" ? root.arrow(width, height)
                        : kind === "step" ? root.stepArrow(m)
                        : root.underline(width, height)
                    // a pen stroke goes at the speed of a hand, about 900 px a second
                    readonly property int inkMs: kind === "pen"
                        ? Math.max(250, Math.min(4000, root.inkLength(ink) / 900 * 1000)) : 520
                    readonly property var hand: kind === "write"
                        ? Hand.layout(m.text ?? "", m.size > 0 ? m.size : 30, m.w ?? 0) : null
                    x: m.x ?? 0
                    y: m.y ?? 0
                    width: m.w ?? 0
                    height: m.h ?? 0

                    Shape {
                        visible: note.kind !== "note" && note.kind !== "write"
                        preferredRendererType: Shape.CurveRenderer
                        // the pen `ryoku agent` picked for what is under the note, with an
                        // edge that sets it off; red with a light edge when it did not say
                        ShapePath {
                            strokeColor: note.m.edge ?? Qt.alpha("white", 0.85)
                            strokeWidth: stroke.strokeWidth + 3 * notesWin.s
                            fillColor: "transparent"
                            capStyle: ShapePath.RoundCap
                            joinStyle: ShapePath.RoundJoin
                            trim.end: stroke.trim.end
                            PathPolyline { path: note.ink }
                        }
                        ShapePath {
                            id: stroke
                            strokeColor: note.m.ink ?? L.Lithic.jasper
                            strokeWidth: 3.5 * notesWin.s
                            fillColor: "transparent"
                            capStyle: ShapePath.RoundCap
                            joinStyle: ShapePath.RoundJoin
                            trim.end: 0
                            PathPolyline { path: note.ink }
                        }
                        NumberAnimation on opacity { from: 0; to: 1; duration: L.Lithic.duration(120) }
                        Component.onCompleted: drawOn.start()
                        NumberAnimation {
                            id: drawOn
                            target: stroke.trim
                            property: "end"
                            to: 1
                            duration: L.Lithic.duration(note.inkMs)
                            easing.type: note.kind === "pen" ? Easing.InOutSine : Easing.OutCubic
                        }
                    }

                    // handwriting: every glyph stroke in one path, so a linear
                    // trim writes them in order at an even hand speed
                    Shape {
                        visible: note.hand !== null
                        preferredRendererType: Shape.CurveRenderer
                        ShapePath {
                            strokeColor: note.m.edge ?? Qt.alpha("white", 0.85)
                            strokeWidth: pen.strokeWidth + 3 * notesWin.s
                            fillColor: "transparent"
                            capStyle: ShapePath.RoundCap
                            joinStyle: ShapePath.RoundJoin
                            trim.end: pen.trim.end
                            PathMultiline { paths: penLines.paths }
                        }
                        ShapePath {
                            id: pen
                            strokeColor: note.m.ink ?? L.Lithic.jasper
                            strokeWidth: Math.max(3, (note.m.size > 0 ? note.m.size : 30) / 6.5) * notesWin.s
                            fillColor: "transparent"
                            capStyle: ShapePath.RoundCap
                            joinStyle: ShapePath.RoundJoin
                            trim.end: 0
                            PathMultiline {
                                id: penLines
                                paths: note.hand ? note.hand.strokes.map(st => st.map(p => Qt.point(p[0], p[1]))) : []
                            }
                        }
                        Component.onCompleted: if (note.hand) writeOn.start()
                        NumberAnimation {
                            id: writeOn
                            target: pen.trim
                            property: "end"
                            to: 1
                            duration: L.Lithic.duration(Math.max(250, Math.min(8000, (note.hand?.length ?? 0) / 900 * 1000)))
                        }
                    }

                    // a step's number, with its words beside it
                    Row {
                        visible: note.kind === "step"
                        x: root.stepBadge(note.m).x - height * notesWin.s / 2
                        y: root.stepBadge(note.m).y - height * notesWin.s / 2
                        spacing: L.LithicTokens.space.s2
                        scale: notesWin.s
                        transformOrigin: Item.TopLeft
                        L.CutRect {
                            width: Math.max(height, num.implicitWidth + L.LithicTokens.space.s2 * 2)
                            height: num.implicitHeight + L.LithicTokens.space.s1 * 2
                            part: "badge"
                            fill: L.Lithic.paint("menu")
                            strokeColor: L.Lithic.paint("focus")
                            strokeWidth: 2
                            L.Label {
                                id: num
                                anchors.centerIn: parent
                                text: note.m.n ?? ""
                                typeRole: "label"
                                ink: L.Lithic.paint("focus")
                            }
                        }
                        L.CutRect {
                            visible: (note.m.text ?? "") !== ""
                            width: stepWords.implicitWidth + L.LithicTokens.space.s3 * 2
                            height: stepWords.implicitHeight + L.LithicTokens.space.s2 * 2
                            anchors.verticalCenter: parent.verticalCenter
                            part: "menu"
                            fill: L.Lithic.paint("menu")
                            strokeColor: L.Lithic.paint("focus")
                            strokeWidth: 1
                            L.Label {
                                id: stepWords
                                anchors.centerIn: parent
                                width: Math.min(implicitWidth, 320)
                                wrapMode: Text.Wrap
                                text: note.m.text ?? ""
                                typeRole: "body"
                                inkRole: "fg"
                            }
                        }
                    }

                    // words go under the box, or at the point when there is none
                    L.CutRect {
                        visible: (note.m.text ?? "") !== "" && ["step", "write", "pen"].indexOf(note.kind) < 0
                        y: note.height + (note.kind === "underline" ? 16 : 10)
                        width: words.implicitWidth + L.LithicTokens.space.s3 * 2
                        height: words.implicitHeight + L.LithicTokens.space.s2 * 2
                        scale: notesWin.s
                        transformOrigin: Item.TopLeft
                        part: "menu"
                        fill: L.Lithic.paint("menu")
                        strokeColor: L.Lithic.paint("focus")
                        strokeWidth: 1

                        L.Label {
                            id: words
                            anchors.centerIn: parent
                            width: Math.min(implicitWidth, 360)
                            wrapMode: Text.Wrap
                            text: note.m.text ?? ""
                            typeRole: "body"
                            inkRole: "fg"
                        }
                    }
                }
            }
        }
    }

    LazyLoader {
        id: marksLoader
        active: root.marks !== null
        PanelWindow {
            id: win

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property bool grid: root.marks?.grid ?? false

            screen: Quickshell.screens.find(scr => scr.name === root.marks?.output) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-voice-marks"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            Repeater {
                model: root.marks?.marks ?? []
                delegate: Item {
                    id: mark
                    required property var modelData
                    x: modelData.x
                    y: modelData.y
                    width: modelData.w
                    height: modelData.h

                    Rectangle {
                        visible: win.grid
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: L.Lithic.paint("keyStroke")
                    }
                    // a control's number sits at its start, a cell's in its middle
                    L.CutRect {
                        x: win.grid ? (mark.width - width) / 2 : Math.max(0, Math.min(2, mark.width - width))
                        y: (mark.height - height) / 2
                        width: Math.max(height, capLabel.implicitWidth + L.LithicTokens.space.s2 * 2)
                        height: capLabel.implicitHeight + L.LithicTokens.space.s1 * 2
                        scale: win.s
                        part: "key"
                        fill: L.Lithic.paint("key")
                        strokeColor: L.Lithic.paint("keyStroke")
                        strokeWidth: 1

                        L.Label {
                            id: capLabel
                            anchors.centerIn: parent
                            text: mark.modelData.n
                            typeRole: "label"
                            inkRole: "fg"
                        }
                    }
                }
            }
        }
    }
}
