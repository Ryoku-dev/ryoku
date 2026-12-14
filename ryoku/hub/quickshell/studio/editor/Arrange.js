.pragma library

// lining layers up on Card Studio's canvas: rectangles and shifts in view pixels, so layers on
// different planes line up as they are seen. Pure, checked by Arrange.test.mjs

function bounds(rects) {
    var left = Infinity, top = Infinity, right = -Infinity, bottom = -Infinity;
    rects.forEach(function (r) {
        left = Math.min(left, r.x);
        top = Math.min(top, r.y);
        right = Math.max(right, r.x + r.width);
        bottom = Math.max(bottom, r.y + r.height);
    });
    return { x: left, y: top, width: right - left, height: bottom - top };
}

function ofPoints(points) {
    return bounds(points.map(function (p) { return { x: p.x, y: p.y, width: 0, height: 0 }; }));
}

function overlaps(a, b) {
    return a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
}

// how far each rectangle moves to line up inside `within`: left, centre, right, top, middle, bottom
function align(rects, how, within) {
    return rects.map(function (r) {
        switch (how) {
        case "left": return { dx: within.x - r.x, dy: 0 };
        case "centre": return { dx: within.x + within.width / 2 - r.x - r.width / 2, dy: 0 };
        case "right": return { dx: within.x + within.width - r.x - r.width, dy: 0 };
        case "top": return { dx: 0, dy: within.y - r.y };
        case "middle": return { dx: 0, dy: within.y + within.height / 2 - r.y - r.height / 2 };
        case "bottom": return { dx: 0, dy: within.y + within.height - r.y - r.height };
        }
        return { dx: 0, dy: 0 };
    });
}

// equal gaps between three or more, the outer two staying: "across" or "down"
function spread(rects, way) {
    var at = way === "across" ? "x" : "y", size = way === "across" ? "width" : "height";
    var order = rects.map(function (r, i) { return i; }).sort(function (a, b) { return rects[a][at] - rects[b][at]; });
    var out = rects.map(function () { return { dx: 0, dy: 0 }; });
    if (rects.length < 3)
        return out;
    var all = bounds(rects);
    var taken = rects.reduce(function (n, r) { return n + r[size]; }, 0);
    var gap = (all[size] - taken) / (rects.length - 1);
    var next = all[at];
    order.forEach(function (i) {
        out[i][way === "across" ? "dx" : "dy"] = next - rects[i][at];
        next += rects[i][size] + gap;
    });
    return out;
}

// the nearest of `lines` ({at, by}) to a centre within reach, or null: {d, at}
function nearest(centre, lines, reach) {
    var best = null;
    lines.forEach(function (line) {
        var d = line.at - (centre + line.by);
        if (Math.abs(d) <= reach && (!best || Math.abs(d) < Math.abs(best.d)))
            best = { d: d, at: line.at };
    });
    return best;
}

// a layer's new size and centre while one of its handles is dragged. pose is LayerItem's, sx and
// sy the handle's side (-1, 0 or 1), point the pointer on the plane. The far side stays put,
// unless centred; keep holds the proportions
function resize(pose, sx, sy, point, keep, centred) {
    var det = pose.a11 * pose.a22 - pose.a12 * pose.a21;
    if (Math.abs(det) < 1e-9)
        return null;
    var dx = point.x - pose.cx, dy = point.y - pose.cy;
    var qx = (pose.a22 * dx - pose.a12 * dy) / det, qy = (-pose.a21 * dx + pose.a11 * dy) / det;
    var w = sx === 0 ? pose.w : Math.max(2, centred ? 2 * sx * qx : sx * qx + pose.w / 2);
    var h = sy === 0 ? pose.h : Math.max(2, centred ? 2 * sy * qy : sy * qy + pose.h / 2);
    if (keep && sx !== 0 && sy !== 0) {
        var k = Math.max(w / pose.w, h / pose.h);
        w = pose.w * k;
        h = pose.h * k;
    }
    var mx = centred ? 0 : sx * (w - pose.w) / 2, my = centred ? 0 : sy * (h - pose.h) / 2;
    return { w: w, h: h, dx: pose.a11 * mx + pose.a12 * my, dy: pose.a21 * mx + pose.a22 * my };
}
