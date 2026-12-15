// Where the shell's own clickable parts sit on an output, for "show numbers".
// Qt on Wayland puts every layer window at 0,0, so a window's place is worked
// out from its anchors, margins and the exclusive zones of the others.
// Plain objects in, plain numbers out, so node can test it.

// The edge a window reserves space on: wlr-layer-shell honours a zone only
// for a window anchored to one edge, alone or with both of its neighbours.
function zoneEdge(a) {
    if (a.top !== a.bottom)
        return a.left === a.right ? (a.top ? "top" : "bottom") : "";
    if (a.left !== a.right)
        return a.top === a.bottom ? (a.left ? "left" : "right") : "";
    return "";
}

// The output minus the space other windows reserve: what a window with no
// zone of its own is laid out in. ponytail: zones add up per edge in any
// order; the compositor stacks them in map order, which only matters when two
// windows reserve the same edge and differ in their perpendicular anchors.
function usableArea(w, h, zones) {
    var area = { x: 0, y: 0, w: w, h: h };
    for (var i = 0; i < zones.length; i++) {
        var z = zones[i];
        if (!(z.size > 0))
            continue;
        if (z.edge === "top") { area.y += z.size; area.h -= z.size; }
        else if (z.edge === "bottom") area.h -= z.size;
        else if (z.edge === "left") { area.x += z.size; area.w -= z.size; }
        else if (z.edge === "right") area.w -= z.size;
    }
    return area;
}

// A window's top left corner in its area: pinned to an anchored edge, or
// centred on an axis with neither or both edges anchored.
function place(win, area) {
    function axis(start, end, m0, m1, from, room, size) {
        if (start && !end)
            return from + m0;
        if (end && !start)
            return from + room - size - m1;
        if (start && end)
            return from + m0 + (room - m0 - m1 - size) / 2;
        return from + (room - size) / 2;
    }
    var a = win.anchors, m = win.margins;
    return {
        x: axis(a.left, a.right, m.left, m.right, area.x, area.w, win.w),
        y: axis(a.top, a.bottom, m.top, m.bottom, area.y, area.h, win.h)
    };
}

function covers(outer, inner) {
    return outer.x <= inner.x && outer.y <= inner.y
        && outer.x + outer.w >= inner.x + inner.w && outer.y + outer.h >= inner.y + inner.h;
}

function overlap(a, b) {
    var w = Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x);
    var h = Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y);
    return w > 0 && h > 0 ? w * h : 0;
}

// The marks worth saying: on the output, big enough to hit, not a screen-wide
// click catcher, not the same control found twice (a button and the mouse
// area filling it), not a backdrop holding several others; then in reading
// order. Returns [x, y, w, h] in whole pixels.
function tidy(rects, w, h) {
    var kept = [];
    for (var i = 0; i < rects.length; i++) {
        var r = rects[i];
        var x0 = Math.max(0, r.x), y0 = Math.max(0, r.y);
        var c = { x: x0, y: y0, w: Math.min(w, r.x + r.w) - x0, h: Math.min(h, r.y + r.h) - y0 };
        if (c.w < 4 || c.h < 4 || c.w * c.h > w * h / 4)
            continue;
        var twin = kept.some(function (k) {
            var o = overlap(k, c);
            return o >= 0.8 * Math.min(k.w * k.h, c.w * c.h) && o >= 0.6 * Math.max(k.w * k.h, c.w * c.h);
        });
        if (!twin)
            kept.push(c);
    }
    kept = kept.filter(function (k) {
        return kept.filter(function (o) { return o !== k && covers(k, o); }).length < 2;
    });
    kept.sort(function (a, b) { return Math.round(a.y / 8) - Math.round(b.y / 8) || a.x - b.x; });
    return kept.map(function (k) { return [Math.round(k.x), Math.round(k.y), Math.round(k.w), Math.round(k.h)]; });
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { zoneEdge, usableArea, place, tidy };
