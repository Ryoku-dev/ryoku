.pragma library

// Both contours are measured once by Qt's SVG parser in the same 1000-square
// view box. A freehand cubic can become a star without matching its commands.
var count = 192;

function sample(path, closed) {
    var points = [];
    for (var i = 0; i < count; i++) {
        var p = path.pointAtPercent(i / (closed ? count : count - 1));
        points.push({ x: p.x, y: p.y });
    }
    return points;
}

// Match winding and starting vertex. Comparing a subset of the points keeps
// this cheap when the artist changes target. Open strokes keep both ends.
function pair(from, to, closed) {
    var n = from.length;
    if (!n || n !== to.length)
        return null;
    var best = Infinity, first = 0, step = 1;
    for (var d = 1; d >= -1; d -= 2) {
        for (var j = 0; j < (closed ? n : 1); j++) {
            var start = !closed && d < 0 ? n - 1 : j;
            var score = 0;
            for (var i = 0; i < n; i += Math.max(1, Math.floor(n / 24))) {
                var p = from[i], q = to[(start + d * i + n) % n];
                score += (p.x - q.x) * (p.x - q.x) + (p.y - q.y) * (p.y - q.y);
            }
            if (score < best) {
                first = start;
                step = d;
                best = score;
            }
        }
    }
    var points = [];
    for (var k = 0; k < n; k++) {
        var a = from[k], b = to[(first + step * k + n) % n];
        points.push({ x: a.x, y: a.y, dx: b.x - a.x, dy: b.y - a.y });
    }
    return { points: points, closed: closed };
}

function frame(pair, progress, width, height) {
    var out = "";
    for (var i = 0; i < pair.points.length; i++) {
        var p = pair.points[i];
        var x = Math.round((p.x + progress * p.dx) * width / 10) / 100;
        var y = Math.round((p.y + progress * p.dy) * height / 10) / 100;
        out += (i ? "L" : "M") + x + " " + y;
    }
    return pair.closed ? out + "Z" : out;
}

function closed(data) {
    return /[zZ]\s*$/.test(data);
}

function single(data) {
    return /^[mM][^mMzZ]+[zZ]?\s*$/.test(data);
}
