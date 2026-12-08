.pragma library

// orthogonal leaders from anchors on a piece of art to a label column beside it: labels
// keep their anchors' order top to bottom and stand at least `gap` apart; a leader runs
// horizontal from its anchor, vertical in the gutter between art and column, horizontal
// into its label, with square corners. Elbows are staggered so no two leaders cross: a
// leader moving down takes an elbow nearer the art the lower it sits, one moving up the
// higher it sits

// label rows for anchor heights `ys`, in the same order, inside [top, bottom]
function spread(ys, gap, top, bottom) {
    const n = ys.length;
    const order = [];
    for (let i = 0; i < n; i++)
        order.push(i);
    order.sort((a, b) => ys[a] - ys[b]);
    const out = new Array(n);
    let prev = -1e9;
    for (let k = 0; k < n; k++) {
        const i = order[k];
        out[i] = Math.max(ys[i], prev + gap);
        prev = out[i];
    }
    // back inside the bottom, then inside the top, keeping the gaps
    let limit = bottom;
    for (let k = n - 1; k >= 0; k--) {
        const i = order[k];
        if (out[i] > limit)
            out[i] = limit;
        limit = out[i] - gap;
    }
    let floor = top;
    for (let k = 0; k < n; k++) {
        const i = order[k];
        if (out[i] < floor)
            out[i] = floor;
        floor = out[i] + gap;
    }
    return out;
}

// each leader's elbow rank: 0 stands nearest the art
function ranks(ys, rows) {
    const n = ys.length;
    const order = [];
    for (let i = 0; i < n; i++)
        order.push(i);
    order.sort((a, b) => ys[a] - ys[b]);
    const out = new Array(n);
    let down = 0;
    for (let k = n - 1; k >= 0; k--) {
        const i = order[k];
        if (rows[i] >= ys[i] - 0.5)
            out[i] = down++;
    }
    let up = 0;
    for (let k = 0; k < n; k++) {
        const i = order[k];
        if (rows[i] < ys[i] - 0.5)
            out[i] = up++;
    }
    return out;
}

// a hairline coordinate: the middle of a whole pixel
function crisp(v) {
    return Math.round(v) + 0.5;
}

// the corners of one leader, from the anchor (x0, y0) to the label edge (x1, y1) with its
// vertical at ex
function corners(x0, y0, ex, x1, y1) {
    const a = crisp(y0), b = crisp(y1);
    if (Math.abs(b - a) < 1)
        return [{ x: crisp(x0), y: a }, { x: crisp(x1), y: a }];
    return [{ x: crisp(x0), y: a }, { x: crisp(ex), y: a }, { x: crisp(ex), y: b }, { x: crisp(x1), y: b }];
}

// the first `t` (0..1) of a polyline's length
function partial(points, t) {
    if (points.length < 2 || t <= 0)
        return [];
    let total = 0;
    for (let i = 1; i < points.length; i++)
        total += Math.abs(points[i].x - points[i - 1].x) + Math.abs(points[i].y - points[i - 1].y);
    let left = total * Math.min(1, t);
    const out = [points[0]];
    for (let i = 1; i < points.length && left > 0; i++) {
        const p = points[i - 1], q = points[i];
        const len = Math.abs(q.x - p.x) + Math.abs(q.y - p.y);
        if (len <= left) {
            out.push(q);
            left -= len;
        } else {
            const f = len > 0 ? left / len : 0;
            out.push({ x: p.x + (q.x - p.x) * f, y: p.y + (q.y - p.y) * f });
            left = 0;
        }
    }
    return out;
}
