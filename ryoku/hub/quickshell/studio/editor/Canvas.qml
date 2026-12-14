import QtQuick
import Lithic
import "../../components/about"
import "Studio.js" as Studio

// the emblem editor's canvas: the reader's real card wearing the project, its planes drawn live
// where the baked pictures will be, or one plane alone when `focusPlane` names it. Click picks
// the topmost layer (Shift adds), dragging moves it, the handles scale, turn and skew it, and
// every edit goes through the Project so it can be undone
Item {
    id: canvas
    property var project: null
    property var library: null
    property real time: 0
    property bool playing: false
    property string focusPlane: ""
    // 1 fits the card (or the focused plane) to the view
    property real zoom: 1
    property point pan: Qt.point(0, 0)
    // the card with its live planes, without selection, handles or guides
    readonly property Item cardItem: card

    readonly property var doc: canvas.project ? canvas.project.data : null
    readonly property real loop: canvas.doc ? canvas.doc.loop : 2.4
    readonly property var selected: canvas.project ? canvas.project.selected || [] : []
    // renderAt's frozen moment holds until renderAt(-1)
    property bool pinned: false
    property var gesture: null
    property int serial: 0
    property var guides: []

    // the card's own order, topmost first, for picking
    readonly property var pickOrder: ["emblem", "art3", "art2", "art1", "art0", "frame", "background"]

    // the card-wide part of the design, as text, so a layer edit does not rebind the card
    readonly property string cardKey: canvas.doc ? JSON.stringify({ name: canvas.doc.name, card: canvas.doc.card }) : ""
    // the planes a bake would include: those with a visible layer, with their depth and blend
    readonly property string planesKey: {
        var used = [];
        var layers = canvas.doc ? canvas.doc.layers || [] : [];
        Studio.planes.forEach(name => {
            if (!layers.some(l => l.plane === name && l.visible))
                return;
            var plane = canvas.doc.planes && canvas.doc.planes[name] ? canvas.doc.planes[name] : {};
            used.push({ name: name, depth: plane.depth || 0, blend: plane.blend || "normal" });
        });
        return JSON.stringify(used);
    }
    readonly property var liveDesign: {
        if (!canvas.cardKey || planes.count < Studio.planes.length)
            return null;
        var c = JSON.parse(canvas.cardKey);
        var design = {
            name: c.name, palette: c.card.palette, effects: c.card.effects || [], words: c.card.words, badge: c.card.badge,
            background: null, frame: null, emblem: null, art: []
        };
        JSON.parse(canvas.planesKey).forEach(p => {
            var item = canvas.planeItem(p.name);
            if (p.name.indexOf("art") === 0)
                design.art.push({ name: p.name, item: item, depth: p.depth, blend: p.blend });
            else
                design[p.name] = item;
        });
        // as the bake does, so the window is not empty while there is an emblem
        if (design.art.length === 0 && design.emblem)
            design.art.push({ name: "emblem", item: emblemArt, depth: 0, blend: "normal" });
        return design;
    }
    readonly property var marks: {
        // mapToItem is not tracked: name the view geometry the marks follow
        stage.x; stage.y; stage.scale; canvas.width; canvas.height;
        return canvas.measureSelection();
    }

    function planeItem(name) {
        for (var i = 0; i < planes.count; ++i) {
            var item = planes.itemAt(i);
            if (item && item.name === name)
                return item;
        }
        return null;
    }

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
            var ok = result.saveToFile(path);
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
        return !!canvas.focusPlane || name !== "emblem" || card.sealShown;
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

    function measureSelection() {
        var outlines = [], single = null;
        var sel = canvas.selected;
        for (var i = 0; i < sel.length; ++i) {
            var layer = canvas.project.layer(sel[i]);
            if (!layer || (canvas.focusPlane && layer.plane !== canvas.focusPlane) || !canvas.planeOnView(layer.plane))
                continue;
            var plane = canvas.planeItem(layer.plane);
            var item = plane ? plane.itemsFor(sel[i])[0] : null;
            if (!item || !item.pose)
                continue;
            var p = item.pose;
            var corners = [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(s => canvas.poseToView(layer.plane, p, s[0] * p.w / 2, s[1] * p.h / 2));
            outlines.push(corners);
            if (sel.length === 1 && !layer.locked) {
                var centre = canvas.poseToView(layer.plane, p, 0, 0);
                var top = canvas.poseToView(layer.plane, p, 0, -p.h / 2);
                var reach = Math.hypot(top.x - centre.x, top.y - centre.y);
                var ux = reach > 0.5 ? (top.x - centre.x) / reach : 0, uy = reach > 0.5 ? (top.y - centre.y) / reach : -1;
                single = {
                    corners: corners,
                    rotate: Qt.point(top.x + ux * 24, top.y + uy * 24),
                    skew: canvas.poseToView(layer.plane, p, 0, p.h / 2)
                };
            }
        }
        return { outlines: outlines, single: single };
    }

    // pointer gestures: picking and moving layers, panning with the middle button
    function press(at, button, modifiers) {
        canvas.forceActiveFocus();
        if (button === Qt.MiddleButton) {
            canvas.gesture = { kind: "pan", start: at, pan: canvas.pan };
            return;
        }
        if (!canvas.project)
            return;
        var hit = canvas.hitAt(at.x, at.y);
        var adding = modifiers & Qt.ShiftModifier;
        if (!hit) {
            if (!adding)
                canvas.project.select([]);
            canvas.gesture = null;
            return;
        }
        var ids = canvas.idsFor(hit.id);
        var sel = canvas.selected.slice();
        var already = ids.every(id => sel.indexOf(id) >= 0);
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
        var starts = {};
        sel.forEach(id => {
            var l = canvas.project.layer(id);
            if (l && !l.locked)
                starts[id] = { x: l.x, y: l.y, plane: l.plane };
        });
        var lead = canvas.planeItem(starts[hit.id].plane).itemsFor(hit.id)[0];
        canvas.gesture = {
            kind: "move", start: at, starts: starts, grabbed: hit.id, mirrored: hit.mirrored,
            pose: lead ? lead.pose : null, moved: false,
            reselect: already && sel.length > ids.length ? ids : null,
            key: "move:" + (++canvas.serial)
        };
    }
    function drag(at, modifiers) {
        var g = canvas.gesture;
        if (!g)
            return;
        if (g.kind === "pan") {
            canvas.pan = Qt.point(g.pan.x + at.x - g.start.x, g.pan.y + at.y - g.start.y);
            return;
        }
        if (g.kind !== "move" || !g.pose)
            return;
        if (!g.moved && Math.hypot(at.x - g.start.x, at.y - g.start.y) < 3)
            return;
        g.moved = true;
        var lead = g.starts[g.grabbed];
        var a = canvas.viewToPlane(lead.plane, g.start.x, g.start.y), b = canvas.viewToPlane(lead.plane, at.x, at.y);
        var dx = (b.x - a.x) * (g.mirrored ? -1 : 1), dy = b.y - a.y;
        var snap = modifiers & Qt.AltModifier ? { dx: 0, dy: 0, lines: [] } : canvas.snapLead(g, dx, dy);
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
    function release() {
        var g = canvas.gesture;
        if (g && g.kind === "move" && !g.moved && g.reselect)
            canvas.project.select(g.reselect);
        canvas.gesture = null;
        canvas.guides = [];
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
        function nearest(centre, lines) {
            var best = null;
            lines.forEach(line => {
                var d = line.at - (centre + line.by);
                if (Math.abs(d) <= tolerance && (!best || Math.abs(d) < Math.abs(best.d)))
                    best = { d: d, at: line.at };
            });
            return best;
        }
        var sx = nearest(cx, xs), sy = nearest(cy, ys);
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

    // the single selected layer's handles
    function grabHandle(kind, at) {
        var id = canvas.selected[0];
        var layer = canvas.project.layer(id);
        var item = layer ? canvas.planeItem(layer.plane).itemsFor(id)[0] : null;
        if (!item || !item.pose)
            return;
        canvas.playing = false;
        canvas.gesture = {
            kind: kind, id: id, plane: layer.plane, layer: layer, pose: item.pose, motion: item.motion,
            start: canvas.viewToPlane(layer.plane, at.x, at.y), key: kind + ":" + (++canvas.serial)
        };
    }
    function dragHandle(at, modifiers) {
        var g = canvas.gesture;
        if (!g || g.kind === "move" || g.kind === "pan")
            return;
        var p = g.pose, size = Studio.planeSize(g.plane);
        var point = canvas.viewToPlane(g.plane, at.x, at.y);
        var dx = point.x - p.cx, dy = point.y - p.cy;
        var shift = modifiers & Qt.ShiftModifier;
        if (g.kind === "rotate") {
            var turn = (Math.atan2(dy, dx) - Math.atan2(g.start.y - p.cy, g.start.x - p.cx)) * 180 / Math.PI;
            var rotation = ((g.layer.rotation + turn + 180) % 360 + 360) % 360 - 180;
            canvas.project.update(g.id, { rotation: shift ? Math.round(rotation / 15) * 15 : rotation }, g.key);
        } else if (g.kind === "skew") {
            var c = Math.cos(p.rotation), s = Math.sin(p.rotation);
            var qx = (c * dx + s * dy) / p.sx, qy = (-s * dx + c * dy) / p.sy;
            if (qy <= 1)
                return;
            var skew = Math.atan(qx / qy) * 180 / Math.PI - g.motion.skewX;
            canvas.project.update(g.id, { skewX: canvas.clamp(skew, -60, 60) }, g.key);
        } else {
            var det = p.a11 * p.a22 - p.a12 * p.a21;
            if (Math.abs(det) < 1e-9)
                return;
            var hx = Math.abs((p.a22 * dx - p.a12 * dy) / det), hy = Math.abs((-p.a21 * dx + p.a11 * dy) / det);
            var w = 2 * hx / size.width, h = 2 * hy / size.height;
            if (shift) {
                var k = Math.max(hx / (p.w / 2), hy / (p.h / 2));
                w = g.layer.w * k;
                h = g.layer.h * k;
            }
            canvas.project.update(g.id, { w: canvas.clamp(w, 0.01, 4), h: canvas.clamp(h, 0.01, 4) }, g.key);
        }
    }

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
        var next = canvas.clamp(canvas.zoom * factor, 0.5, 4);
        var k = next / canvas.zoom;
        var cx = canvas.width / 2 + canvas.pan.x, cy = canvas.height / 2 + canvas.pan.y;
        canvas.pan = Qt.point(canvas.pan.x + (cx - at.x) * (k - 1), canvas.pan.y + (cy - at.y) * (k - 1));
        canvas.zoom = next;
    }

    focus: true
    clip: true

    Keys.onPressed: event => {
        var ctrl = event.modifiers & Qt.ControlModifier, shift = event.modifiers & Qt.ShiftModifier;
        var step = shift ? 10 : 1;
        if (event.key === Qt.Key_Space && !canvas.pinned)
            canvas.playing = !canvas.playing;
        else if (!canvas.project)
            return;
        else if (event.key === Qt.Key_Left)
            canvas.nudge(-step, 0);
        else if (event.key === Qt.Key_Right)
            canvas.nudge(step, 0);
        else if (event.key === Qt.Key_Up)
            canvas.nudge(0, -step);
        else if (event.key === Qt.Key_Down)
            canvas.nudge(0, step);
        else if (event.key === Qt.Key_Delete || event.key === Qt.Key_Backspace)
            canvas.project.remove(canvas.selected);
        else if (event.key === Qt.Key_Escape)
            canvas.project.select([]);
        else if (ctrl && event.key === Qt.Key_D)
            canvas.project.duplicate(canvas.selected);
        else if (ctrl && event.key === Qt.Key_Z)
            shift ? canvas.project.redo() : canvas.project.undo();
        else if (ctrl && event.key === Qt.Key_Y)
            canvas.project.redo();
        else if (ctrl && event.key === Qt.Key_G)
            shift ? canvas.project.ungroup(canvas.selected) : canvas.project.group(canvas.selected);
        else
            return;
        event.accepted = true;
    }

    FrameAnimation {
        running: canvas.playing && !canvas.pinned && canvas.visible && canvas.loop > 0
        onTriggered: canvas.time = (canvas.time + frameTime) % canvas.loop
    }

    // the planes at their baked size. Unseen here, they reach the screen through the card's
    // textures, and the Baker grabs them directly
    Item {
        opacity: 0
        Repeater {
            id: planes
            model: Studio.planes
            delegate: PlaneView {
                required property string modelData
                name: modelData
                project: canvas.project
                library: canvas.library
                time: canvas.time
            }
        }
        Item {
            id: emblemArt
            width: 1120
            height: 780
            ShaderEffectSource {
                anchors.centerIn: parent
                width: 512
                height: 512
                sourceItem: canvas.liveDesign ? canvas.liveDesign.emblem : null
            }
        }
    }

    Item {
        id: stage
        readonly property var size: canvas.focusPlane ? Studio.planeSize(canvas.focusPlane) : Studio.CARD
        readonly property real fitScale: Math.min(canvas.width / stage.size.width, canvas.height / stage.size.height) * 0.92
        width: stage.size.width
        height: stage.size.height
        transformOrigin: Item.TopLeft
        scale: stage.fitScale * canvas.zoom
        x: (canvas.width - stage.width * stage.scale) / 2 + canvas.pan.x
        y: (canvas.height - stage.height * stage.scale) / 2 + canvas.pan.y

        TradingCard {
            id: card
            opacity: canvas.focusPlane ? 0 : 1
            liveDesign: canvas.liveDesign
            captureAt: canvas.time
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
        acceptedButtons: Qt.LeftButton | Qt.MiddleButton
        preventStealing: true
        onPressed: mouse => canvas.press(Qt.point(mouse.x, mouse.y), mouse.button, mouse.modifiers)
        onPositionChanged: mouse => canvas.drag(Qt.point(mouse.x, mouse.y), mouse.modifiers)
        onReleased: canvas.release()
        onCanceled: canvas.release()
        onWheel: wheel => {
            if (wheel.modifiers & Qt.ControlModifier)
                canvas.zoomAt(Math.pow(1.1, wheel.angleDelta.y / 120), Qt.point(wheel.x, wheel.y));
            else if (wheel.modifiers & Qt.ShiftModifier)
                canvas.pan = Qt.point(canvas.pan.x + wheel.angleDelta.y / 2, canvas.pan.y);
            else
                canvas.pan = Qt.point(canvas.pan.x + wheel.angleDelta.x / 2, canvas.pan.y + wheel.angleDelta.y / 2);
        }
    }

    Guides {
        anchors.fill: parent
        lines: canvas.guides
    }

    TransformHandles {
        anchors.fill: parent
        outlines: canvas.marks.outlines
        corners: canvas.marks.single ? canvas.marks.single.corners : []
        rotateAt: canvas.marks.single ? canvas.marks.single.rotate : Qt.point(0, 0)
        skewAt: canvas.marks.single ? canvas.marks.single.skew : Qt.point(0, 0)
        onGrab: (kind, at) => canvas.grabHandle(kind, at)
        onDrag: (at, modifiers) => canvas.dragHandle(at, modifiers)
        onDrop: canvas.release()
    }
}
