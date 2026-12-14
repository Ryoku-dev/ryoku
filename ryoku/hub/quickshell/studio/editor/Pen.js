.pragma library

// drawing paths for Card Studio: a path layer keeps SVG path data in a box of 1000 by 1000, and
// these turn pointer points into that data and that data into the size a layer is drawn at.
// Pure, checked by Pen.test.mjs

var BOX = 1000;

function round(n) {
    return Math.round(n * 10) / 10;
}

// path data scaled to a width and height. Curves keep their shape; the numbers of each command
// are x and y in turn, but for H, V and the arc's flags
function scaled(data, w, h) {
    var sx = w / BOX, sy = h / BOX;
    var out = "";
    var parts = String(data || "").match(/[a-zA-Z][^a-zA-Z]*/g) || [];
    for (var i = 0; i < parts.length; i++) {
        var cmd = parts[i].charAt(0);
        var upper = cmd.toUpperCase();
        var nums = numbers(parts[i].slice(1), upper === "A");
        out += cmd;
        for (var k = 0; k < nums.length; k++) {
            var n = nums[k], by;
            if (upper === "H")
                by = sx;
            else if (upper === "V")
                by = sy;
            else if (upper === "A")
                by = [sx, sy, 1, 1, 1, sx, sy][k % 7];
            else
                by = k % 2 ? sy : sx;
            out += (k ? " " : "") + (by === 1 ? n : Math.round(n * by * 100) / 100);
        }
    }
    return out;
}

// an arc's two flags may be written with nothing between them, as in "0 01-5"
function numbers(text, arc) {
    if (!arc)
        return (text.match(/[-+]?(\d+\.?\d*|\.\d+)(e[-+]?\d+)?/gi) || []).map(Number);
    var out = [];
    var rest = text;
    while (true) {
        rest = rest.replace(/^[\s,]+/, "");
        var m = out.length % 7 === 3 || out.length % 7 === 4 ? /^[01]/.exec(rest) : /^[-+]?(\d+\.?\d*|\.\d+)(e[-+]?\d+)?/i.exec(rest);
        if (!m)
            return out;
        out.push(Number(m[0]));
        rest = rest.slice(m[0].length);
    }
}

// the points a hand drew, with the ones that say nothing taken out (Douglas and Peucker)
function simplify(points, tolerance) {
    if (points.length < 3)
        return points.slice();
    var a = points[0], b = points[points.length - 1];
    var dx = b.x - a.x, dy = b.y - a.y, length = Math.hypot(dx, dy);
    var far = 0, at = 0;
    for (var i = 1; i < points.length - 1; i++) {
        var p = points[i];
        var d = length < 1e-6 ? Math.hypot(p.x - a.x, p.y - a.y) : Math.abs((p.x - a.x) * dy - (p.y - a.y) * dx) / length;
        if (d > far) {
            far = d;
            at = i;
        }
    }
    if (far <= tolerance)
        return [a, b];
    return simplify(points.slice(0, at + 1), tolerance).slice(0, -1).concat(simplify(points.slice(at), tolerance));
}

// a layer from points on a plane of size: {x, y, w, h, path}. smooth runs a curve through them;
// otherwise they are joined with straight lines
function layerFrom(points, size, closed, smooth) {
    var xs = points.map(function (p) { return p.x; }), ys = points.map(function (p) { return p.y; });
    var left = Math.min.apply(null, xs), top = Math.min.apply(null, ys);
    // a dead straight line still needs a box to be scaled in
    var w = Math.max(4, Math.max.apply(null, xs) - left), h = Math.max(4, Math.max.apply(null, ys) - top);
    var p = points.map(function (q) { return { x: (q.x - left) / w * BOX, y: (q.y - top) / h * BOX }; });
    var n = p.length;
    function at(i) {
        return closed ? p[(i + n) % n] : p[Math.max(0, Math.min(n - 1, i))];
    }
    var data = "M" + round(p[0].x) + " " + round(p[0].y);
    for (var i = 0; i < (closed ? n : n - 1); i++) {
        var a = at(i - 1), b = at(i), c = at(i + 1), d = at(i + 2);
        if (smooth)
            data += "C" + [b.x + (c.x - a.x) / 6, b.y + (c.y - a.y) / 6, c.x - (d.x - b.x) / 6, c.y - (d.y - b.y) / 6, c.x, c.y].map(round).join(" ");
        else
            data += "L" + round(c.x) + " " + round(c.y);
    }
    return {
        x: (left + w / 2) / size.width, y: (top + h / 2) / size.height,
        w: w / size.width, h: h / size.height, path: data + (closed ? "Z" : "")
    };
}
