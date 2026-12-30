// Pure helpers for the GPU night-sky visualizer (`stars` look). Kept
// framework-free and module-exported like the sibling lib files so
// tests/shell-unit-tests.sh exercises the same logic Starfield.qml runs.

var MAX_NODES = 13;
var MAX_LINES = 12;
var MAX_METEORS = 5;

// Real zodiac asterisms plus the Ryoku 力 mark, in a unit box. Every sign fits
// within MAX_NODES and MAX_LINES so stars.frag renders it in one pass.
var SIGNS = [
    { name: "Aries", nodes: [
        [0.50,0.68,1.4],[0.42,0.52],[0.30,0.42],[0.18,0.30],[0.10,0.14,1.2],
        [0.58,0.52],[0.70,0.42],[0.82,0.30],[0.90,0.14,1.2]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[0,5],[5,6],[6,7],[7,8]] },
    { name: "Taurus", nodes: [
        [0.08,0.12,1.2],[0.28,0.34],[0.50,0.28,1.5],[0.72,0.34],[0.92,0.12,1.2],
        [0.50,0.52],[0.38,0.62],[0.62,0.62],[0.50,0.78,1.3],
        [0.82,0.76],[0.90,0.84],[0.76,0.86]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[2,5],[5,6],[5,7],[6,8],[7,8],[9,10],[10,11],[11,9]] },
    { name: "Gemini", nodes: [
        [0.30,0.12,1.4],[0.70,0.12,1.4],[0.28,0.30],[0.72,0.30],
        [0.18,0.52],[0.82,0.52],[0.34,0.52],[0.66,0.52],
        [0.22,0.86],[0.42,0.88],[0.58,0.88],[0.78,0.86]
      ], lines: [[0,2],[2,4],[2,6],[6,8],[6,9],[1,3],[3,5],[3,7],[7,10],[7,11],[2,3]] },
    { name: "Cancer", nodes: [
        [0.50,0.42,1.5],[0.50,0.72],[0.34,0.32],[0.16,0.20,1.2],[0.10,0.34],
        [0.66,0.32],[0.84,0.20,1.2],[0.90,0.34],[0.30,0.68],[0.70,0.68]
      ], lines: [[0,1],[0,2],[2,3],[2,4],[0,5],[5,6],[5,7],[1,8],[1,9]] },
    { name: "Leo", nodes: [
        [0.44,0.16,1.5],[0.32,0.22],[0.24,0.34],[0.28,0.46],[0.40,0.52,1.4],
        [0.56,0.54],[0.74,0.48,1.3],[0.86,0.56],[0.90,0.74],[0.64,0.80],[0.46,0.80]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[6,7],[7,8],[6,9],[5,10],[0,5]] },
    { name: "Virgo", nodes: [
        [0.34,0.14,1.3],[0.46,0.32],[0.62,0.22],[0.74,0.34],[0.66,0.48],
        [0.46,0.52,1.5],[0.30,0.62],[0.46,0.74],[0.28,0.90],[0.64,0.88]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[1,5],[5,6],[5,7],[7,8],[7,9]] },
    { name: "Libra", nodes: [
        [0.50,0.12,1.4],[0.50,0.34,1.3],[0.16,0.30],[0.84,0.30],
        [0.16,0.58],[0.06,0.72],[0.28,0.72],[0.84,0.58],[0.72,0.72],[0.94,0.72]
      ], lines: [[0,1],[1,2],[1,3],[2,4],[4,5],[4,6],[5,6],[3,7],[7,8],[7,9],[8,9]] },
    { name: "Scorpius", nodes: [
        [0.16,0.14,1.2],[0.32,0.24],[0.22,0.34],[0.48,0.34,1.4],
        [0.68,0.24],[0.84,0.14,1.2],[0.78,0.34],[0.50,0.48,1.5],
        [0.46,0.62],[0.52,0.76],[0.68,0.84],[0.84,0.78],[0.88,0.66]
      ], lines: [[0,1],[2,1],[1,3],[3,4],[4,5],[4,6],[3,7],[7,8],[8,9],[9,10],[10,11],[11,12]] },
    { name: "Sagittarius", nodes: [
        [0.22,0.22],[0.12,0.52],[0.22,0.82],[0.62,0.52,1.4],
        [0.90,0.26,1.5],[0.44,0.40],[0.44,0.64],[0.60,0.80],[0.30,0.78]
      ], lines: [[0,1],[1,2],[0,4],[2,4],[5,6],[5,3],[6,3],[6,7],[6,8]] },
    { name: "Capricornus", nodes: [
        [0.12,0.20,1.2],[0.34,0.24],[0.52,0.42,1.4],[0.84,0.22],[0.90,0.60],
        [0.66,0.78],[0.44,0.82],[0.30,0.58]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[6,7],[7,1],[2,7]] },
    { name: "Aquarius", nodes: [
        [0.26,0.14,1.3],[0.32,0.34],[0.14,0.46],[0.52,0.32],
        [0.64,0.46],[0.58,0.62],[0.74,0.74],[0.86,0.86],
        [0.30,0.62],[0.20,0.86],[0.44,0.86]
      ], lines: [[0,1],[1,2],[1,3],[1,8],[3,4],[4,5],[5,6],[6,7],[8,9],[8,10]] },
    { name: "Pisces", nodes: [
        [0.14,0.18,1.3],[0.34,0.30],[0.44,0.48],[0.28,0.62],[0.14,0.72],
        [0.86,0.28,1.3],[0.66,0.42],[0.58,0.60],[0.72,0.76],[0.86,0.86],
        [0.50,0.50,1.4]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[5,6],[6,7],[7,8],[8,9],[2,10],[10,7]] },
    { name: "Ryoku", nodes: [
        [0.16,0.20,1.2],[0.44,0.18,1.5],[0.72,0.20,1.2],[0.58,0.44],
        [0.42,0.68,1.4],[0.22,0.90],[0.46,0.38],[0.68,0.54],[0.86,0.70],[0.82,0.88]
      ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[6,7],[7,8],[8,9]] }
];

function clamp(v, lo, hi) {
    return Math.max(lo, Math.min(hi, v));
}

// Exponential shooting-star target: 0 at rate=0, up to 5 concurrent at rate=1.
function shootingTarget(rate) {
    var r = clamp(Number(rate) || 0, 0, 1);
    return Math.round(MAX_METEORS * (Math.exp(2.2 * r) - 1) / (Math.exp(2.2) - 1));
}

// Brightness scales the whole sky together; at rest the stars remain faintly
// visible and lift toward full brightness as music fades in.
function skyVeil(fade, brightness) {
    return (0.35 + 0.65 * clamp(Number(fade) || 0, 0, 1)) * Math.max(0, Number(brightness) || 0);
}

// Whether the animation timer should tick at all. Stops immediately when
// hidden, inactive, dark (locked/displays off), frozen (idle/saver/gaming), or
// under reduced motion. Rests on silence once in-flight transients settle.
function shouldAnimate(visible, active, dark, frozen, reduceMotion, demo, musicActive, hasTransient) {
    if (!visible || !active || dark || reduceMotion)
        return false;
    if (demo)
        return true;
    if (frozen)
        return false;
    return musicActive || hasTransient;
}

// Place a sign inside [0.02, 0.98] on any aspect ratio (landscape, portrait,
// or square) and return its tight padded bounding box for shader early-out.
function placeSign(sign, w, h, rx, ry) {
    var sw = Math.max(1, Number(w) || 1);
    var sh = Math.max(1, Number(h) || 1);
    var scale = Math.min(sw * 0.72, sh * 0.72);
    var ox = clamp(Number(rx) || 0, 0, 1) * Math.max(0, sw - scale);
    var oy = clamp(Number(ry) || 0, 0, 1) * Math.max(0, sh - scale);
    var nodes = [];
    var minX = 1, minY = 1, maxX = 0, maxY = 0;
    for (var i = 0; i < sign.nodes.length && i < MAX_NODES; i++) {
        var nx = clamp((ox + sign.nodes[i][0] * scale) / sw, 0.02, 0.98);
        var ny = clamp((oy + sign.nodes[i][1] * scale) / sh, 0.02, 0.98);
        var nr = 1.2 + (sign.nodes[i][2] || 0) * 0.6;
        nodes.push({ x: nx, y: ny, r: nr });
        if (nx < minX) minX = nx;
        if (ny < minY) minY = ny;
        if (nx > maxX) maxX = nx;
        if (ny > maxY) maxY = ny;
    }
    var padX = Math.max(0.03, 28 / sw);
    var padY = Math.max(0.03, 28 / sh);
    return {
        name: sign.name,
        nodes: nodes,
        lines: sign.lines.slice(0, MAX_LINES),
        box: {
            minX: clamp(minX - padX, 0, 1),
            minY: clamp(minY - padY, 0, 1),
            maxX: clamp(maxX + padX, 0, 1),
            maxY: clamp(maxY + padY, 0, 1)
        }
    };
}

// Compute a bounding box around arbitrary normalized constellation nodes.
function computeBox(nodes, w, h) {
    if (!nodes || nodes.length === 0)
        return { minX: 0, minY: 0, maxX: 0, maxY: 0 };
    var sw = Math.max(1, Number(w) || 1);
    var sh = Math.max(1, Number(h) || 1);
    var minX = 1, minY = 1, maxX = 0, maxY = 0;
    for (var i = 0; i < nodes.length; i++) {
        if (nodes[i].x < minX) minX = nodes[i].x;
        if (nodes[i].y < minY) minY = nodes[i].y;
        if (nodes[i].x > maxX) maxX = nodes[i].x;
        if (nodes[i].y > maxY) maxY = nodes[i].y;
    }
    var padX = Math.max(0.03, 28 / sw);
    var padY = Math.max(0.03, 28 / sh);
    return {
        minX: clamp(minX - padX, 0, 1),
        minY: clamp(minY - padY, 0, 1),
        maxX: clamp(maxX + padX, 0, 1),
        maxY: clamp(maxY + padY, 0, 1)
    };
}

// Build a random connected chain of 3..5 points inside the sky.
function randomChain(count, nextRand) {
    var n = Math.max(3, Math.min(5, Math.round(count)));
    var nodes = [];
    var x = 0.14 + nextRand() * 0.72;
    var y = 0.14 + nextRand() * 0.72;
    nodes.push({ x: x, y: y, r: 1.1 + nextRand() * 0.9 });
    for (var i = 1; i < n; i++) {
        var angle = nextRand() * Math.PI * 2;
        var dist = 0.06 + nextRand() * 0.12;
        x = clamp(x + Math.cos(angle) * dist, 0.05, 0.95);
        y = clamp(y + Math.sin(angle) * dist, 0.05, 0.95);
        nodes.push({ x: x, y: y, r: 1.0 + nextRand() * 1.1 });
    }
    var lines = [];
    for (var j = 0; j < nodes.length - 1; j++)
        lines.push([j, j + 1]);
    return { nodes: nodes, lines: lines };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        MAX_NODES, MAX_LINES, MAX_METEORS, SIGNS,
        shootingTarget, skyVeil, shouldAnimate, placeSign, computeBox, randomChain
    };
}
