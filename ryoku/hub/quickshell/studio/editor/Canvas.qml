import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components/about"
import "Arrange.js" as Arrange
import "Pen.js" as Pen
import "Studio.js" as Studio

// the studio's canvas: the reader's real card wearing the project, its planes drawn live where
// the baked pictures will be, or one plane alone when `focusPlane` names it. The tool in hand
// says what a press does: pick and move, pan, or draw something new. Every edit goes through
// the Project so it can be undone
Item {
    id: canvas
    property var project: null
    property var library: null
    property real time: 0
    property bool playing: false
    property bool previewing: false
    property string focusPlane: ""
    // select, hand, shape, line, draw, pen or text; a tool that makes something hands back to
    // select once it has, unless Shift is held
    property string tool: "select"
    property string toolShape: "shape/square"
    // 1 fits the card (or the focused plane) to the view
    property real zoom: 1
    property point pan: Qt.point(0, 0)
    // what floats over the foot of the view, kept clear when the card is fitted
    property real footRoom: 0
    // the card with its live planes, without selection, handles or guides
    readonly property Item cardItem: card
    readonly property bool playingScene: !canvas.focusPlane && canvas.playing && !canvas.pinned && !card.reverse && !!card.sceneActive
    readonly property Item design: drawn
    readonly property var problems: drawn.problems.concat(card.faceProblem !== "" ? [{ layer: "", problem: card.faceProblem }] : [])

    readonly property var doc: canvas.project ? canvas.project.data : null
    readonly property real loop: canvas.doc ? canvas.doc.loop : 2.4
    readonly property var selected: canvas.project ? canvas.project.selected || [] : []
    readonly property bool making: ["shape", "line", "draw", "pen", "text"].indexOf(canvas.tool) >= 0
    // renderAt's frozen moment holds until renderAt(-1)
    property bool pinned: false
    property var gesture: null
    property int serial: 0
    property var guides: []
    property string hovered: ""
    property bool spaceHeld: false
    property bool spacePanned: false
    // the size or angle a handle is at, shown by the pointer while it is dragged
    property string readout: ""
    property point pointer: Qt.point(0, 0)
    // the points of a pen drawing so far, on plane penPlane
    property var penPoints: []
    property string penPlane: ""

    signal menuRequested(point at)
    // files let go over the card, or a picture asked for: where, and on which plane
    signal filesDropped(var files, point at)

    // the card's own order, topmost first, for picking
    readonly property var pickOrder: card.sticker ? ["frame", "art3", "art2", "art1", "art0", "background"] : ["emblem", "art3", "art2", "art1", "art0", "frame", "background"]

    readonly property var marks: {
        // mapToItem is not tracked: name the view geometry the marks follow
        stage.x; stage.y; stage.scale; canvas.width; canvas.height;
        return canvas.measureSelection();
    }

    onToolChanged: {
        if (canvas.tool !== "pen")
            canvas.finishPen(false);
        if (canvas.tool !== "select")
            words.finish();
    }
    onSelectedChanged: if (words.layerId !== "" && canvas.selected.indexOf(words.layerId) < 0) words.finish()

    function planeItem(name) { return drawn.planeItem(name); }

    function renderAt(t) {
        if (t < 0) {
            canvas.pinned = false;
            return;
        }
        canvas.playing = false;
        canvas.pinned = true;
        canvas.time = t;
    }

    function thumbnail(path, callback) {
        var started = card.grabToImage(result => {
            // off view the layers let go of their pictures, and the drawing is empty
            var ok = card.visible && result.saveToFile(path);
            if (callback)
                callback(ok);
        }, Qt.size(315, 440));
        if (!started && callback)
            callback(false);
    }

    function fit() {
        canvas.zoom = 1;
        canvas.pan = Qt.point(0, 0);
    }

    function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }

    // where plane `name` is drawn on the card, in card units
    function planeRect(name) {
        var size = Studio.planeSize(name);
        var plane = canvas.doc && canvas.doc.planes ? canvas.doc.planes[name] || {} : {};
        return card.livePlaneRect(name, size.width / size.height, plane.depth || 0);
    }
    // the emblem plane rides the seal, which only a badge holder's card wears; focused, any
    // plane is drawn alone
    function planeOnView(name) {
        return !!canvas.focusPlane || (!card.reverse && (name !== "emblem" || (card.sticker ? !!card.badgePinItem : card.sealShown)));
    }
    function planeToView(name, x, y) {
        var size = Studio.planeSize(name);
        if (canvas.focusPlane)
            return focusView.mapToItem(canvas, x / size.width * focusView.width, y / size.height * focusView.height);
        var r = canvas.planeRect(name);
        return card.mapToItem(canvas, r.x + x / size.width * r.width, r.y + y / size.height * r.height);
    }
    function viewToPlane(name, vx, vy) {
        var size = Studio.planeSize(name);
        if (canvas.focusPlane) {
            var f = focusView.mapFromItem(canvas, vx, vy);
            return Qt.point(f.x / focusView.width * size.width, f.y / focusView.height * size.height);
        }
        var c = card.mapFromItem(canvas, vx, vy);
        var r = canvas.planeRect(name);
        return Qt.point((c.x - r.x) / r.width * size.width, (c.y - r.y) / r.height * size.height);
    }
    // view pixels per plane pixel
    function planeScale(name) {
        var a = canvas.planeToView(name, 0, 0), b = canvas.planeToView(name, 1, 0);
        return Math.max(1e-6, Math.hypot(b.x - a.x, b.y - a.y));
    }
    // a point of a layer's box (qx, qy from its centre, in box pixels) in the view
    function poseToView(name, p, qx, qy) {
        return canvas.planeToView(name, p.cx + p.a11 * qx + p.a12 * qy, p.cy + p.a21 * qx + p.a22 * qy);
    }
    function planeBoxInView(name) {
        var size = Studio.planeSize(name);
        return Arrange.ofPoints([canvas.planeToView(name, 0, 0), canvas.planeToView(name, size.width, size.height)]);
    }
    // the plane something new lands on: the one in focus, the chosen layer's, the picture
    // window's front one with something on it, or the whole card outside the window
    function planeFor(at) {
        if (canvas.focusPlane)
            return canvas.focusPlane;
        var only = canvas.selected.length === 1 ? canvas.project.layer(canvas.selected[0]) : null;
        if (card.sticker)
            return only ? only.plane : "frame";
        var inWindow = true;
        if (at) {
            var c = card.mapFromItem(canvas, at.x, at.y), box = card.livePlaneBox("art0");
            inWindow = c.x >= box.x && c.y >= box.y && c.x <= box.x + box.width && c.y <= box.y + box.height;
        }
        if (only && only.plane.indexOf("art") === 0 === inWindow)
            return only.plane;
        return inWindow ? canvas.project.homePlane() : "frame";
    }

    // the plane and centre for something new, let go at a view point or, with null, in the middle
    function spotFor(at) {
        var plane = canvas.planeFor(at);
        if (!at)
            return { plane: plane };
        var size = Studio.planeSize(plane), p = canvas.viewToPlane(plane, at.x, at.y);
        return { plane: plane, x: p.x / size.width, y: p.y / size.height };
    }

    // the topmost unlocked layer under a view point: {id, mirrored}, or null
    function hitAt(vx, vy) {
        var order = canvas.focusPlane ? [canvas.focusPlane] : canvas.pickOrder;
        var onCard = card.mapFromItem(canvas, vx, vy);
        for (var i = 0; i < order.length; ++i) {
            var plane = canvas.planeItem(order[i]);
            if (!plane || plane.empty || !canvas.planeOnView(order[i]))
                continue;
            if (!canvas.focusPlane) {
                var box = card.livePlaneBox(order[i]);
                if (onCard.x < box.x || onCard.y < box.y || onCard.x > box.x + box.width || onCard.y > box.y + box.height)
                    continue;
            }
            var p = canvas.viewToPlane(order[i], vx, vy);
            var hit = plane.hit(p.x, p.y);
            if (hit)
                return hit;
        }
        return null;
    }

    // a layer and the rest of its group, leaving out locked ones
    function idsFor(id) {
        var layer = canvas.project.layer(id);
        if (!layer || !layer.group)
            return layer && !layer.locked ? [id] : [];
        return canvas.doc.layers.filter(l => l.group === layer.group && !l.locked).map(l => l.id);
    }
    // a layer's corners in the view, or null while it is not drawn there
    function cornersOf(id) {
        var layer = canvas.project ? canvas.project.layer(id) : null;
        if (!layer || (canvas.focusPlane && layer.plane !== canvas.focusPlane) || !canvas.planeOnView(layer.plane))
            return null;
        var plane = canvas.planeItem(layer.plane);
        var item = plane ? plane.itemsFor(id)[0] : null;
        if (!item || !item.pose)
            return null;
        var p = item.pose;
        return [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(s => canvas.poseToView(layer.plane, p, s[0] * p.w / 2, s[1] * p.h / 2));
    }

    // the outlines of what is chosen, and the four corners its handles sit on: the layer's own
    // for one, the box round them all for several
    function measureSelection() {
        var outlines = [], free = [];
        var sel = canvas.selected;
        for (var i = 0; i < sel.length; ++i) {
            var corners = canvas.cornersOf(sel[i]);
            if (!corners)
                continue;
            outlines.push(corners);
            if (!canvas.project.layer(sel[i]).locked)
                free.push(corners);
        }
        var held = [];
        if (free.length === 1 && sel.length === 1)
            held = free[0];
        else if (free.length > 1) {
            var box = Arrange.bounds(free.map(c => Arrange.ofPoints(c)));
            held = [Qt.point(box.x, box.y), Qt.point(box.x + box.width, box.y), Qt.point(box.x + box.width, box.y + box.height), Qt.point(box.x, box.y + box.height)];
        }
        return { outlines: outlines, held: held, several: free.length > 1 };
    }

    function movable() {
        return canvas.selected.map(id => canvas.project.layer(id)).filter(l => l && !l.locked && canvas.cornersOf(l.id));
    }
    // moves layers by view pixels, each by its own shift, as one Undo step
    function shift(layers, moves, key) {
        var k = key || "arrange:" + (++canvas.serial);
        layers.forEach((l, i) => {
            var size = Studio.planeSize(l.plane), scale = canvas.planeScale(l.plane);
            canvas.project.update(l.id, { x: l.x + moves[i].dx / scale / size.width, y: l.y + moves[i].dy / scale / size.height }, k);
        });
    }
    // one layer lines up with its plane, several with each other
    function alignSelected(how) {
        var layers = canvas.movable();
        if (layers.length === 0)
            return;
        var rects = layers.map(l => Arrange.ofPoints(canvas.cornersOf(l.id)));
        canvas.shift(layers, Arrange.align(rects, how, layers.length === 1 ? canvas.planeBoxInView(layers[0].plane) : Arrange.bounds(rects)));
    }
    function spreadSelected(way) {
        var layers = canvas.movable();
        canvas.shift(layers, Arrange.spread(layers.map(l => Arrange.ofPoints(canvas.cornersOf(l.id))), way));
    }

    // ---- the pointer

    function press(at, button, modifiers) {
        canvas.forceActiveFocus();
        canvas.hovered = "";
        if (button === Qt.MiddleButton || canvas.tool === "hand" || canvas.spaceHeld) {
            canvas.spacePanned = true;
            canvas.gesture = { kind: "pan", start: at, pan: canvas.pan };
            return;
        }
        if (!canvas.project || !canvas.doc)
            return;
        words.finish();
        if (!canvas.focusPlane && canvas.tool === "select" && button === Qt.LeftButton && card.stickerItem) {
            var offset = card.stickerItem.mapFromItem(canvas, at.x, at.y);
            if (card.stickerItem.visible && card.stickerItem.contains(offset)) {
                canvas.project.select([]);
                canvas.gesture = { kind: "sticker", offset: offset, key: "sticker:" + (++canvas.serial) };
                return;
            }
            if (card.badgePinItem) {
                var pinOffset = card.badgePinItem.mapFromItem(canvas, at.x, at.y);
                if (card.badgePinItem.contains(pinOffset)) {
                    canvas.project.select([]);
                    canvas.gesture = { kind: "pin", offset: pinOffset, key: "pin:" + (++canvas.serial) };
                    return;
                }
            }
            // Pass other presses through to the world beneath the editing tools.
            if (canvas.playingScene)
                return false;
        }
        if (!canvas.focusPlane && card.reverse)
            return;
        var hit = canvas.hitAt(at.x, at.y);
        if (button === Qt.RightButton) {
            if (hit && canvas.selected.indexOf(hit.id) < 0)
                canvas.project.select(canvas.idsFor(hit.id));
            else if (!hit)
                canvas.project.select([]);
            canvas.menuRequested(at);
            return;
        }
        if (canvas.making) {
            canvas.startMaking(at);
            return;
        }
        var adding = modifiers & Qt.ShiftModifier;
        if (!hit) {
            if (!adding)
                canvas.project.select([]);
            canvas.gesture = { kind: "marquee", start: at, at: at, before: canvas.selected.slice(), moved: false };
            return;
        }
        var ids = canvas.idsFor(hit.id);
        var sel = canvas.selected.slice();
        var already = ids.every(id => sel.indexOf(id) >= 0) || sel.indexOf(hit.id) >= 0;
        if (adding) {
            canvas.project.select(already ? sel.filter(id => ids.indexOf(id) < 0) : sel.concat(ids.filter(id => sel.indexOf(id) < 0)));
            canvas.gesture = null;
            return;
        }
        if (!already) {
            canvas.project.select(ids);
            sel = ids;
        }
        canvas.playing = false;
        canvas.gesture = {
            kind: "move", start: at, grabbed: hit.id, mirrored: hit.mirrored, copying: !!(modifiers & Qt.AltModifier), moved: false,
            reselect: already && sel.length > ids.length ? ids : null, key: "move:" + (++canvas.serial)
        };
        canvas.holdStarts();
    }
    // where each chosen layer is as a move begins
    function holdStarts() {
        var g = canvas.gesture;
        g.starts = {};
        canvas.selected.forEach(id => {
            var l = canvas.project.layer(id);
            if (l && !l.locked)
                g.starts[id] = { x: l.x, y: l.y, plane: l.plane };
        });
        var lead = g.starts[g.grabbed] ? canvas.planeItem(g.starts[g.grabbed].plane).itemsFor(g.grabbed)[0] : null;
        g.pose = lead ? lead.pose : null;
    }
    function drag(at, modifiers) {
        var g = canvas.gesture;
        canvas.pointer = at;
        if (!g) {
            canvas.hover(at);
            return;
        }
        if (g.kind === "sticker" || g.kind === "pin") {
            var item = g.kind === "pin" ? card.badgePinItem : card.stickerItem;
            if (item) {
                var p = card.mapFromItem(canvas, at.x, at.y);
                var x = canvas.clamp((p.x - g.offset.x) / (card.width - item.width), 0, 1);
                var y = canvas.clamp((p.y - g.offset.y) / (card.height - item.height), 0, 1);
                canvas.project.setCard({ sticker: g.kind === "pin"
                    ? { pinX: x, pinY: y, pinMoved: true } : { x: x, y: y } }, g.key);
            }
            return;
        }
        if (g.kind === "pan") {
            canvas.pan = Qt.point(g.pan.x + at.x - g.start.x, g.pan.y + at.y - g.start.y);
            return;
        }
        if (g.kind === "make") {
            canvas.keepMaking(at, modifiers);
            return;
        }
        if (!g.moved && Math.hypot(at.x - g.start.x, at.y - g.start.y) < 3)
            return;
        if (g.kind === "marquee") {
            canvas.gesture = Object.assign({}, g, { at: at, moved: true });
            canvas.pickInside(Arrange.ofPoints([g.start, at]), g.before);
            return;
        }
        if (g.kind !== "move" || !g.pose)
            return;
        if (!g.moved && g.copying) {
            // the copies are dragged away and the originals stay
            var at0 = canvas.selected.indexOf(g.grabbed);
            var fresh = canvas.project.duplicate(canvas.selected, 0);
            if (fresh.length === 0)
                return;
            g.grabbed = fresh[Math.max(0, at0)] || fresh[0];
            g.reselect = null;
            canvas.holdStarts();
        }
        g.moved = true;
        var lead = g.starts[g.grabbed];
        var a = canvas.viewToPlane(lead.plane, g.start.x, g.start.y), b = canvas.viewToPlane(lead.plane, at.x, at.y);
        var dx = (b.x - a.x) * (g.mirrored ? -1 : 1), dy = b.y - a.y;
        if (modifiers & Qt.ShiftModifier) {
            if (Math.abs(dx) > Math.abs(dy))
                dy = 0;
            else
                dx = 0;
        }
        var snap = modifiers & Qt.ControlModifier ? { dx: 0, dy: 0, lines: [] } : canvas.snapLead(g, dx, dy);
        dx += snap.dx;
        dy += snap.dy;
        canvas.guides = snap.lines;
        var leadScale = canvas.planeScale(lead.plane);
        Object.keys(g.starts).forEach(id => {
            var s = g.starts[id], size = Studio.planeSize(s.plane);
            var ratio = leadScale / canvas.planeScale(s.plane);
            canvas.project.update(id, { x: s.x + dx * ratio / size.width, y: s.y + dy * ratio / size.height }, g.key);
        });
    }
    function release(at, modifiers) {
        var g = canvas.gesture;
        canvas.gesture = null;
        canvas.guides = [];
        canvas.readout = "";
        if (!g)
            return;
        if (g.kind === "move" && !g.moved && g.reselect)
            canvas.project.select(g.reselect);
        else if (g.kind === "make")
            canvas.finishMaking(g, modifiers || 0);
    }
    function hover(at) {
        if (canvas.tool === "pen" && canvas.penPoints.length > 0)
            return;
        var hit = canvas.tool === "select" && !canvas.spaceHeld ? canvas.hitAt(at.x, at.y) : null;
        canvas.hovered = hit ? hit.id : "";
    }
    // what a marquee touches, with whole groups, added to what was chosen before
    function pickInside(box, before) {
        var ids = before.slice();
        canvas.doc.layers.forEach(l => {
            var corners = l.visible && !l.locked && ids.indexOf(l.id) < 0 ? canvas.cornersOf(l.id) : null;
            if (!corners)
                return;
            var rect = Arrange.ofPoints(corners);
            // a layer bigger than the box on every side is the ground it is drawn over
            var under = rect.x < box.x && rect.y < box.y && rect.x + rect.width > box.x + box.width && rect.y + rect.height > box.y + box.height;
            if (!under && Arrange.overlaps(rect, box))
                canvas.idsFor(l.id).forEach(id => { if (ids.indexOf(id) < 0) ids.push(id); });
        });
        if (ids.join() !== canvas.selected.join())
            canvas.project.select(ids);
    }
    function doubleClick(at) {
        var hit = canvas.hitAt(at.x, at.y);
        var layer = hit && canvas.tool === "select" ? canvas.project.layer(hit.id) : null;
        if (!layer)
            return;
        // the first press took the whole group; the second goes into it
        canvas.project.select([layer.id]);
        if (layer.kind === "text")
            words.edit(layer.id);
    }

    // snaps the grabbed layer's centre to the plane's centre and other layers' centres, and its
    // bounds to the plane's edges; returns the extra shift and the guides caught
    function snapLead(g, dx, dy) {
        var lead = g.starts[g.grabbed], p = g.pose;
        var size = Studio.planeSize(lead.plane);
        var cx = lead.x * size.width + dx, cy = lead.y * size.height + dy;
        var hw = (Math.abs(p.a11) * p.w + Math.abs(p.a12) * p.h) / 2;
        var hh = (Math.abs(p.a21) * p.w + Math.abs(p.a22) * p.h) / 2;
        var tolerance = 6 / canvas.planeScale(lead.plane);
        var xs = [{ at: size.width / 2, by: 0 }, { at: 0, by: -hw }, { at: size.width, by: hw }];
        var ys = [{ at: size.height / 2, by: 0 }, { at: 0, by: -hh }, { at: size.height, by: hh }];
        canvas.doc.layers.forEach(l => {
            if (l.plane === lead.plane && l.visible && !g.starts[l.id]) {
                xs.push({ at: l.x * size.width, by: 0 });
                ys.push({ at: l.y * size.height, by: 0 });
            }
        });
        var sx = Arrange.nearest(cx, xs, tolerance), sy = Arrange.nearest(cy, ys, tolerance);
        var lines = [];
        if (sx) {
            var top = canvas.planeToView(lead.plane, sx.at, 0), bottom = canvas.planeToView(lead.plane, sx.at, size.height);
            lines.push({ vertical: true, at: top.x, from: top.y, to: bottom.y });
        }
        if (sy) {
            var left = canvas.planeToView(lead.plane, 0, sy.at), right = canvas.planeToView(lead.plane, size.width, sy.at);
            lines.push({ vertical: false, at: left.y, from: left.x, to: right.x });
        }
        return { dx: sx ? sx.d : 0, dy: sy ? sy.d : 0, lines: lines };
    }

    // ---- the handles: kind is "turn", or a side or corner as {sx, sy}

    function grabHandle(sx, sy, at) {
        var layers = canvas.movable();
        if (layers.length === 0)
            return;
        canvas.playing = false;
        var turning = sx === 0 && sy === 0;
        var g = { kind: turning ? "turn" : "size", sx: sx, sy: sy, start: at, key: "handle:" + (++canvas.serial), layers: layers };
        if (layers.length === 1) {
            g.pose = canvas.planeItem(layers[0].plane).itemsFor(layers[0].id)[0].pose;
            g.centre = canvas.poseToView(layers[0].plane, g.pose, 0, 0);
        } else {
            g.box = Arrange.bounds(layers.map(l => Arrange.ofPoints(canvas.cornersOf(l.id))));
            g.centre = Qt.point(g.box.x + g.box.width / 2, g.box.y + g.box.height / 2);
            g.centres = layers.map(l => {
                var b = Arrange.ofPoints(canvas.cornersOf(l.id));
                return Qt.point(b.x + b.width / 2, b.y + b.height / 2);
            });
        }
        canvas.gesture = g;
    }
    function dragHandle(at, modifiers) {
        var g = canvas.gesture;
        if (!g || g.kind !== "size" && g.kind !== "turn")
            return;
        canvas.pointer = at;
        var shift = modifiers & Qt.ShiftModifier, alt = modifiers & Qt.AltModifier;
        if (g.kind === "turn") {
            var turn = (Math.atan2(at.y - g.centre.y, at.x - g.centre.x) - Math.atan2(g.start.y - g.centre.y, g.start.x - g.centre.x)) * 180 / Math.PI;
            var only = g.layers.length === 1 ? g.layers[0] : null;
            if (shift)
                turn = Math.round(((only ? only.rotation : 0) + turn) / 15) * 15 - (only ? only.rotation : 0);
            var c = Math.cos(turn * Math.PI / 180), s = Math.sin(turn * Math.PI / 180);
            g.layers.forEach((l, i) => {
                var patch = { rotation: ((l.rotation + turn + 180) % 360 + 360) % 360 - 180 };
                if (!only) {
                    var ox = g.centres[i].x - g.centre.x, oy = g.centres[i].y - g.centre.y;
                    var size = Studio.planeSize(l.plane), scale = canvas.planeScale(l.plane);
                    patch.x = l.x + (ox * c - oy * s - ox) / scale / size.width;
                    patch.y = l.y + (ox * s + oy * c - oy) / scale / size.height;
                }
                canvas.project.update(l.id, patch, g.key);
            });
            canvas.readout = Math.round(only ? ((only.rotation + turn + 180) % 360 + 360) % 360 - 180 : turn) + "°";
            return;
        }
        if (g.layers.length === 1) {
            var layer = g.layers[0], plane = Studio.planeSize(layer.plane);
            // a corner keeps the proportions, as a picture wants; Shift lets them go
            var n = Arrange.resize(g.pose, g.sx, g.sy, canvas.viewToPlane(layer.plane, at.x, at.y), !shift, !!alt);
            if (!n)
                return;
            canvas.project.update(layer.id, {
                w: layer.w * n.w / g.pose.w, h: layer.h * n.h / g.pose.h,
                x: layer.x + n.dx / plane.width, y: layer.y + n.dy / plane.height
            }, g.key);
            canvas.readout = Math.round(n.w) + " × " + Math.round(n.h);
            return;
        }
        // several scale together, about the corner across
        var ax = g.sx > 0 ? g.box.x : g.box.x + g.box.width, ay = g.sy > 0 ? g.box.y : g.box.y + g.box.height;
        if (alt) {
            ax = g.centre.x;
            ay = g.centre.y;
        }
        var fx = g.sx > 0 ? g.box.x + g.box.width : g.box.x, fy = g.sy > 0 ? g.box.y + g.box.height : g.box.y;
        var k = Math.max(0.02, (at.x - ax) / (fx - ax || 1), (at.y - ay) / (fy - ay || 1));
        g.layers.forEach((l, i) => {
            var size = Studio.planeSize(l.plane), scale = canvas.planeScale(l.plane);
            canvas.project.update(l.id, {
                w: l.w * k, h: l.h * k,
                x: l.x + (g.centres[i].x - ax) * (k - 1) / scale / size.width, y: l.y + (g.centres[i].y - ay) * (k - 1) / scale / size.height
            }, g.key);
        });
        canvas.readout = Math.round(k * 100) + "%";
    }

    // ---- tools that make a layer

    function startMaking(at) {
        var plane = canvas.tool === "pen" && canvas.penPoints.length > 0 ? canvas.penPlane : canvas.planeFor(at);
        if (canvas.tool === "pen") {
            canvas.penPlane = plane;
            var first = canvas.penPoints[0];
            if (canvas.penPoints.length > 2 && Math.hypot(first.x - at.x, first.y - at.y) < 10) {
                canvas.finishPen(true);
                return;
            }
            canvas.penPoints = canvas.penPoints.concat([at]);
            return;
        }
        canvas.gesture = { kind: "make", tool: canvas.tool, plane: plane, start: at, at: at, points: [at] };
    }
    function keepMaking(at, modifiers) {
        var g = canvas.gesture;
        var to = at;
        if (modifiers & Qt.ShiftModifier && g.tool === "shape") {
            var side = Math.max(Math.abs(at.x - g.start.x), Math.abs(at.y - g.start.y));
            to = Qt.point(g.start.x + side * Math.sign(at.x - g.start.x || 1), g.start.y + side * Math.sign(at.y - g.start.y || 1));
        } else if (modifiers & Qt.ShiftModifier && g.tool === "line") {
            var length = Math.hypot(at.x - g.start.x, at.y - g.start.y);
            var angle = Math.round(Math.atan2(at.y - g.start.y, at.x - g.start.x) / (Math.PI / 12)) * Math.PI / 12;
            to = Qt.point(g.start.x + length * Math.cos(angle), g.start.y + length * Math.sin(angle));
        }
        canvas.gesture = Object.assign({}, g, { at: to, points: g.tool === "draw" ? g.points.concat([at]) : [g.start, to] });
    }
    function finishMaking(g, modifiers) {
        var size = Studio.planeSize(g.plane);
        var a = canvas.viewToPlane(g.plane, g.start.x, g.start.y), b = canvas.viewToPlane(g.plane, g.at.x, g.at.y);
        var drawnOut = Math.hypot(g.at.x - g.start.x, g.at.y - g.start.y) > 4;
        var accent = canvas.doc.card.palette.accent, made = "";
        if (g.tool === "text") {
            made = canvas.project.addLayer({ kind: "text", plane: g.plane, text: I18n.tr("Your words"), x: a.x / size.width, y: a.y / size.height });
        } else if (g.tool === "shape") {
            var spec = { kind: "shape", src: canvas.toolShape, plane: g.plane, color: accent, x: a.x / size.width, y: a.y / size.height };
            if (drawnOut) {
                spec.x = (a.x + b.x) / 2 / size.width;
                spec.y = (a.y + b.y) / 2 / size.height;
                spec.w = Math.abs(b.x - a.x) / size.width;
                spec.h = Math.abs(b.y - a.y) / size.height;
            }
            var item = canvas.library ? canvas.library.item(canvas.toolShape) : null;
            if (item)
                spec.name = item.name;
            made = canvas.project.addLayer(spec);
        } else if (drawnOut) {
            made = canvas.keepDrawing(g.points, g.plane, false, g.tool === "draw", 8);
        }
        if (made !== "" && !(modifiers & Qt.ShiftModifier && g.tool !== "line"))
            canvas.tool = "select";
        if (made !== "" && g.tool === "text")
            words.edit(made);
    }
    function keepDrawing(points, plane, closed, smooth, stroke) {
        var on = points.map(p => canvas.viewToPlane(plane, p.x, p.y));
        if (smooth)
            on = Pen.simplify(on, 2.5 / canvas.planeScale(plane));
        var spec = Pen.layerFrom(on, Studio.planeSize(plane), closed, smooth);
        return canvas.project.addLayer(Object.assign(spec, { kind: "path", plane: plane, stroke: closed ? 0 : stroke, color: canvas.doc.card.palette.accent }));
    }
    function finishPen(closed) {
        var points = canvas.penPoints;
        canvas.penPoints = [];
        if (points.length < 2)
            return;
        canvas.keepDrawing(points, canvas.penPlane, closed, false, 8);
        canvas.tool = "select";
    }

    // ---- keys

    function nudge(dx, dy) {
        var ids = canvas.selected.filter(id => {
            var l = canvas.project.layer(id);
            return l && !l.locked;
        });
        ids.forEach(id => {
            var l = canvas.project.layer(id), size = Studio.planeSize(l.plane);
            canvas.project.update(id, { x: l.x + dx / size.width, y: l.y + dy / size.height }, "nudge:" + ids.join(","));
        });
    }

    function zoomAt(factor, at) {
        var next = canvas.clamp(canvas.zoom * factor, 0.25, 12);
        var k = next / canvas.zoom;
        var cx = canvas.width / 2 + canvas.pan.x, cy = (canvas.height - canvas.footRoom) / 2 + canvas.pan.y;
        canvas.pan = Qt.point(canvas.pan.x + (cx - at.x) * (k - 1), canvas.pan.y + (cy - at.y) * (k - 1));
        canvas.zoom = next;
    }
    function zoomBy(factor) { canvas.zoomAt(factor, Qt.point(canvas.width / 2, (canvas.height - canvas.footRoom) / 2)); }

    focus: true
    clip: true

    Keys.onPressed: event => {
        if (canvas.previewing) {
            if (player.item && event.modifiers === Qt.NoModifier)
                event.accepted = player.item.navigateScene(event.key);
            return;
        }
        var ctrl = event.modifiers & Qt.ControlModifier, shift = event.modifiers & Qt.ShiftModifier;
        var step = shift ? 10 : 1;
        if (event.key === Qt.Key_Space) {
            if (!event.isAutoRepeat) {
                canvas.spaceHeld = true;
                canvas.spacePanned = false;
            }
        } else if (!canvas.project)
            return;
        else if (event.key === Qt.Key_Left)
            canvas.nudge(-step, 0);
        else if (event.key === Qt.Key_Right)
            canvas.nudge(step, 0);
        else if (event.key === Qt.Key_Up)
            canvas.nudge(0, -step);
        else if (event.key === Qt.Key_Down)
            canvas.nudge(0, step);
        else if (event.key === Qt.Key_Delete || event.key === Qt.Key_Backspace) {
            if (canvas.penPoints.length > 0)
                canvas.penPoints = canvas.penPoints.slice(0, -1);
            else
                canvas.project.remove(canvas.selected);
        } else if (event.key === Qt.Key_Escape) {
            if (canvas.penPoints.length > 0)
                canvas.penPoints = [];
            else if (canvas.tool !== "select")
                canvas.tool = "select";
            else
                canvas.project.select([]);
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            var only = canvas.selected.length === 1 ? canvas.project.layer(canvas.selected[0]) : null;
            if (canvas.penPoints.length > 0)
                canvas.finishPen(false);
            else if (only && only.kind === "text")
                words.edit(only.id);
            else
                return;
        } else if (ctrl && event.key === Qt.Key_D)
            canvas.project.duplicate(canvas.selected);
        else if (ctrl && event.key === Qt.Key_A)
            canvas.project.select(canvas.doc.layers.filter(l => l.visible && !l.locked && (!canvas.focusPlane || l.plane === canvas.focusPlane)).map(l => l.id));
        else if (ctrl && event.key === Qt.Key_Z)
            shift ? canvas.project.redo() : canvas.project.undo();
        else if (ctrl && event.key === Qt.Key_Y)
            canvas.project.redo();
        else if (ctrl && event.key === Qt.Key_G)
            shift ? canvas.project.ungroup(canvas.selected) : canvas.project.group(canvas.selected);
        else if (event.key === Qt.Key_BracketRight || event.key === Qt.Key_BraceRight)
            canvas.project.order(canvas.selected, ctrl || shift ? "front" : "forward");
        else if (event.key === Qt.Key_BracketLeft || event.key === Qt.Key_BraceLeft)
            canvas.project.order(canvas.selected, ctrl || shift ? "back" : "backward");
        else if (ctrl && event.key === Qt.Key_0)
            canvas.fit();
        else if (ctrl && (event.key === Qt.Key_Equal || event.key === Qt.Key_Plus))
            canvas.zoomBy(1.25);
        else if (ctrl && event.key === Qt.Key_Minus)
            canvas.zoomBy(0.8);
        else if (!ctrl && canvas.toolKeys[event.key] !== undefined) {
            var t = canvas.toolKeys[event.key];
            if (t.shape)
                canvas.toolShape = t.shape;
            canvas.tool = t.tool;
        } else
            return;
        event.accepted = true;
    }
    Keys.onReleased: event => {
        if (canvas.previewing || !canvas.spaceHeld || event.key !== Qt.Key_Space || event.isAutoRepeat)
            return;
        // held it pans, tapped it plays
        canvas.spaceHeld = false;
        if (!canvas.spacePanned && !canvas.pinned)
            canvas.playing = !canvas.playing;
        event.accepted = true;
    }
    onActiveFocusChanged: if (!canvas.activeFocus) canvas.spaceHeld = false
    readonly property var toolKeys: {
        var keys = {};
        keys[Qt.Key_V] = { tool: "select" };
        keys[Qt.Key_H] = { tool: "hand" };
        keys[Qt.Key_R] = { tool: "shape", shape: "shape/square" };
        keys[Qt.Key_O] = { tool: "shape", shape: "shape/circle" };
        keys[Qt.Key_L] = { tool: "line" };
        keys[Qt.Key_P] = { tool: "pen" };
        keys[Qt.Key_B] = { tool: "draw" };
        keys[Qt.Key_T] = { tool: "text" };
        return keys;
    }

    FrameAnimation {
        running: canvas.playing && !canvas.pinned && canvas.visible && canvas.loop > 0
        onTriggered: canvas.time = (canvas.time + frameTime) % canvas.loop
    }

    // the planes at their baked size. Unseen here, they reach the screen through the card's
    // textures, and the Baker grabs them directly
    LiveDesign {
        id: drawn
        project: canvas.project
        library: canvas.library
        time: canvas.time
        playing: canvas.playing && !canvas.pinned
    }

    // Preview borrows the rendered layers but owns its camera and mesh.
    // Dropping the player discards gestures, including an unfinished drag.
    Loader {
        id: player
        active: canvas.previewing
        anchors.centerIn: parent
        width: Studio.CARD.width
        height: Studio.CARD.height
        scale: Math.min(canvas.width / width, canvas.height / height) * .94
        onLoaded: {
            canvas.forceActiveFocus();
            if (item.sceneActive && !item.flipped)
                item.replayScene();
        }
        sourceComponent: TradingCard {
            liveDesign: drawn.design
            wearsLive: false
            captureAt: canvas.time
            editingPin: true
            flipped: !!canvas.project && !!canvas.project.previewBack
            foil: hover.hovered && !Lithic.reduceMotion
                ? Qt.vector2d(2 * hover.point.position.x / width - 1, 2 * hover.point.position.y / height - 1)
                : Qt.vector2d(0, 0)
            HoverHandler { id: hover }
        }
    }
    Item {
        id: stage
        visible: !canvas.previewing
        readonly property var size: canvas.focusPlane ? Studio.planeSize(canvas.focusPlane) : Studio.CARD
        readonly property real room: Math.max(1, canvas.height - canvas.footRoom)
        readonly property real fitScale: Math.min(canvas.width / stage.size.width, stage.room / stage.size.height) * 0.94
        width: stage.size.width
        height: stage.size.height
        transformOrigin: Item.TopLeft
        scale: stage.fitScale * canvas.zoom
        x: (canvas.width - stage.width * stage.scale) / 2 + canvas.pan.x
        y: (stage.room - stage.height * stage.scale) / 2 + canvas.pan.y

        TradingCard {
            id: card
            opacity: canvas.focusPlane ? 0 : 1
            // Release the world while its preview is running.
            liveDesign: canvas.previewing ? null : drawn.design
            wearsLive: false
            captureAt: canvas.time
            editingPin: !canvas.pinned
            onMeshEdited: points => {
                if (!canvas.previewing && canvas.playingScene)
                    canvas.project.setCard({ scene: { mesh: points } }, "");
            }
            foil: canvas.playingScene && track.hovered
                ? Qt.vector2d(2 * track.point.position.x / width - 1, 2 * track.point.position.y / height - 1) : Qt.vector2d(0, 0)
            HoverHandler { id: track; enabled: canvas.playingScene }
            previewPin: !!canvas.project && !!canvas.project.previewPin
            flipped: !canvas.pinned && !canvas.focusPlane && !!canvas.project && !!canvas.project.previewBack
        }
        // one plane alone, over the card's plate so its transparent parts read as such
        Rectangle {
            visible: !!canvas.focusPlane
            anchors.fill: parent
            color: canvas.doc ? canvas.doc.card.palette.plate : Lithic.ground
            ShaderEffectSource {
                id: focusView
                anchors.fill: parent
                sourceItem: canvas.focusPlane ? canvas.planeItem(canvas.focusPlane) : null
                smooth: true
            }
        }
    }

    MouseArea {
        anchors.fill: parent
        enabled: !canvas.previewing
        acceptedButtons: Qt.LeftButton | Qt.MiddleButton | Qt.RightButton
        hoverEnabled: true
        preventStealing: true
        cursorShape: canvas.gesture && canvas.gesture.kind === "pan" ? Qt.ClosedHandCursor
            : canvas.tool === "hand" || canvas.spaceHeld ? Qt.OpenHandCursor
            : canvas.tool === "text" ? Qt.IBeamCursor : canvas.making ? Qt.CrossCursor
            : canvas.gesture && (canvas.gesture.kind === "move" || canvas.gesture.kind === "sticker" || canvas.gesture.kind === "pin") ? Qt.SizeAllCursor : Qt.ArrowCursor
        onPressed: mouse => {
            if (canvas.press(Qt.point(mouse.x, mouse.y), mouse.button, mouse.modifiers) === false)
                mouse.accepted = false;
        }
        onPositionChanged: mouse => canvas.drag(Qt.point(mouse.x, mouse.y), mouse.modifiers)
        onReleased: mouse => canvas.release(Qt.point(mouse.x, mouse.y), mouse.modifiers)
        onCanceled: canvas.gesture = null
        onExited: canvas.hovered = ""
        onDoubleClicked: mouse => {
            if (canvas.tool === "pen")
                canvas.finishPen(false);
            else if (mouse.button === Qt.LeftButton)
                canvas.doubleClick(Qt.point(mouse.x, mouse.y));
        }
        onWheel: wheel => {
            if (canvas.playingScene && wheel.modifiers === Qt.NoModifier)
                wheel.accepted = false;
            else if (wheel.modifiers & Qt.ControlModifier)
                canvas.zoomAt(Math.pow(1.1, wheel.angleDelta.y / 120), Qt.point(wheel.x, wheel.y));
            else if (wheel.modifiers & Qt.ShiftModifier)
                canvas.pan = Qt.point(canvas.pan.x + wheel.angleDelta.y / 2, canvas.pan.y);
            else
                canvas.pan = Qt.point(canvas.pan.x + wheel.angleDelta.x / 2, canvas.pan.y + wheel.angleDelta.y / 2);
        }
    }

    DropArea {
        id: drops
        enabled: !canvas.previewing
        anchors.fill: parent
        keys: ["text/uri-list"]
        onDropped: drop => {
            if (!drop.hasUrls)
                return;
            canvas.filesDropped(drop.urls.map(u => String(u)), Qt.point(drop.x, drop.y));
            drop.accept();
        }
    }
    Rectangle {
        anchors.fill: parent
        visible: drops.containsDrag
        color: Lithic.alpha(Lithic.sel, 0.12)
        border.width: 2
        border.color: Lithic.sel
    }

    Guides {
        visible: !canvas.previewing
        anchors.fill: parent
        lines: canvas.guides
    }
    Sketch {
        visible: !canvas.previewing
        anchors.fill: parent
        gesture: canvas.gesture
        penPoints: canvas.penPoints
        pointer: canvas.pointer
        hover: canvas.hovered !== "" && canvas.selected.indexOf(canvas.hovered) < 0 ? canvas.cornersOf(canvas.hovered) : null
        readout: canvas.readout
    }
    TransformHandles {
        anchors.fill: parent
        visible: !canvas.previewing && !card.reverse && !canvas.playingScene && canvas.tool === "select" && words.layerId === ""
        outlines: canvas.marks.outlines
        corners: canvas.marks.held
        several: canvas.marks.several
        onGrab: (sx, sy, at) => canvas.grabHandle(sx, sy, at)
        onDrag: (at, modifiers) => canvas.dragHandle(at, modifiers)
        onDrop: canvas.release()
    }
    WordsEditor {
        id: words
        canvas: canvas
    }
}
