.pragma library

// Move and resize maths shared by every placeable thing on the desktop:
// built-in widget slots, plugin tiles and visualizer looks.

var MIN_SCALE = 0.5;
var MAX_SCALE = 2.5;
// Travel (px, either axis) before a press becomes a move.
var DEAD_ZONE = 6;
// Half-width of the soft catch around 100%.
var DETENT = 0.02;

// `limit`, when given, lowers the ceiling (never under MIN_SCALE).
function clampScale(s, limit) {
    var top = limit === undefined ? MAX_SCALE
        : Math.max(MIN_SCALE, Math.min(MAX_SCALE, limit));
    return Math.max(MIN_SCALE, Math.min(top, s));
}

// Continuous scale with a soft catch at 100%; `fine` (Shift) skips the catch.
// The catch never lifts the scale past `limit`.
function quantiseScale(s, fine, limit) {
    var bounded = clampScale(s, limit);
    return !fine && Math.abs(bounded - 1) < DETENT ? clampScale(1, limit) : bounded;
}

// The largest scale at which the box from its fixed corner `anchor` to the
// grown corner `corner` (both taken at `startScale`) still fits inside
// `bounds` (0,0 to width,height): the grown corner stops at the screen edge.
// Never under `startScale`, so a box already past an edge holds its size
// instead of jumping smaller.
function maxScaleFor(startScale, anchor, corner, bounds) {
    var w = bounds ? bounds.width : 0;
    var h = bounds ? bounds.height : 0;
    if (!(w > 0) || !(h > 0))
        return MAX_SCALE;
    var dx = corner.x - anchor.x;
    var dy = corner.y - anchor.y;
    var fit = Infinity;
    if (dx !== 0)
        fit = Math.min(fit, (dx > 0 ? w - anchor.x : anchor.x) / Math.abs(dx));
    if (dy !== 0)
        fit = Math.min(fit, (dy > 0 ? h - anchor.y : anchor.y) / Math.abs(dy));
    return Math.max(startScale, startScale * fit);
}

function pastDeadZone(dx, dy) {
    return Math.abs(dx) >= DEAD_ZONE || Math.abs(dy) >= DEAD_ZONE;
}

// The box diagonal from the fixed corner to the grabbed one, normalised so the
// press point projects to exactly 1: the first move never jumps.
function startDiagonal(anchor, corner, press) {
    var dx = corner.x - anchor.x;
    var dy = corner.y - anchor.y;
    var reach = Math.max(1, (press.x - anchor.x) * dx + (press.y - anchor.y) * dy);
    return { x: dx / reach, y: dy / reach };
}

// The pointer projected onto the start diagonal from the fixed opposite
// corner, so the grabbed corner rides the cursor rather than its distance.
function projectedScale(startScale, startDiag, anchor, pointer) {
    var t = (pointer.x - anchor.x) * startDiag.x + (pointer.y - anchor.y) * startDiag.y;
    return startScale * Math.max(0.01, t);
}
