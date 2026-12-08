// Where each Oni Helper surface goes, in output-local logical px
// (MOCK-SPEC.md §4). Every surface keeps `margin` from the output's edges.

var margin = 12;
var gap = 8;          // the pill and the window from the selection
var menuGap = 6;      // a menu from its trigger

function clamp(v, lo, hi) { return Math.max(lo, Math.min(v, hi)); }
function clampX(x, w, W, m) { return clamp(x, m, Math.max(m, W - w - m)); }
function clampY(y, h, H, m) { return clamp(y, m, Math.max(m, H - h - m)); }

// The selection's lines: the rectangle when known, else a 20 px line under
// the pointer
function lines(anchor) {
    if (anchor && anchor.rect && anchor.rect.w > 0 && anchor.rect.h > 0)
        return { top: anchor.rect.y, bottom: anchor.rect.y + anchor.rect.h, left: anchor.rect.x, right: anchor.rect.x + anchor.rect.w };
    var x = anchor ? anchor.x : 0, y = anchor ? anchor.y : 0;
    return { top: y - 10, bottom: y + 10, left: x, right: x };
}

// The pill: centred on the pointer-up x, under the last line; above the first
// line when there is no room below or the drag went up and to the left
function pill(anchor, w, h, W, H, s) {
    var m = margin * s, g = gap * s;
    var l = lines(anchor);
    var x = clampX(anchor.x - w / 2, w, W, m);
    var below = l.bottom + g;
    var above = l.top - g - h;
    var fitsBelow = below + h + m <= H;
    var y = (!fitsBelow || (anchor.up && above >= m)) ? above : below;
    return { x: x, y: clampY(y, h, H, m), above: y === above };
}

// A menu from its trigger's edge: below if it fits, else above, else on the
// side with more room, capped to it (the menu then scrolls). Its left edge
// lines up with `left` unless `right` is given (the × menu lines up its right).
function menu(trigger, left, right, w, h, W, H, s) {
    var m = margin * s, g = menuGap * s;
    var x = right !== undefined && right !== null ? right - w : left;
    x = clampX(x, w, W, m);
    var roomBelow = H - m - (trigger.y + trigger.height + g);
    var roomAbove = trigger.y - g - m;
    if (h <= roomBelow) return { x: x, y: trigger.y + trigger.height + g, h: h, edge: "bottom" };
    if (h <= roomAbove) return { x: x, y: trigger.y - g - h, h: h, edge: "top" };
    if (roomBelow >= roomAbove) return { x: x, y: trigger.y + trigger.height + g, h: Math.max(0, roomBelow), edge: "bottom" };
    var capped = Math.max(0, roomAbove);
    return { x: x, y: trigger.y - g - capped, h: capped, edge: "top" };
}

// A list beside a menu row: to the right, else to the left; top-aligned with
// the row less the menu's padding, then kept inside the output
function side(row, menuBox, w, h, W, H, s) {
    var m = margin * s, g = menuGap * s, pad = 6 * s;
    var right = menuBox.x + menuBox.width + g;
    var onRight = right + w + m <= W;
    var x = onRight ? right : menuBox.x - g - w;
    var cap = Math.min(h, H - 2 * m);
    return { x: clampX(x, w, W, m), y: clampY(row.y - pad, cap, H, m), h: cap, edge: onRight ? "right" : "left" };
}

// A surface that grows from another keeps its top-left, then goes below the
// selection if it fits, else above it, else on the roomier side with the
// height capped to that room (the answer scrolls), else clamped over it.
function grow(left, top, w, h, W, H, anchor, s, minH) {
    var m = margin * s, g = gap * s;
    var l = lines(anchor);
    var x = clampX(left, w, W, m);
    var below = H - m - top;
    var aboveRoom = l.top - g - m;
    if (top >= l.bottom && h <= below) return { x: x, y: top, h: h };
    var belowSel = H - m - (l.bottom + g);
    if (h <= belowSel) return { x: x, y: Math.max(top, l.bottom + g), h: h };
    if (h <= aboveRoom) return { x: x, y: l.top - g - h, h: h };
    var room = Math.max(belowSel, aboveRoom);
    if (room >= (minH || 300) * s) {
        if (room === belowSel) return { x: x, y: l.bottom + g, h: room };
        return { x: x, y: m, h: room };
    }
    var capped = Math.min(h, H - 2 * m);
    return { x: x, y: clampY(top, capped, H, m), h: capped };
}

// The composer from the Right Alt gesture with nothing selected: centred on
// the pointer, its top 16 below it. Over a cut region (a rect with no
// selection) it sits centred under the region, else above it, else clamped
// over it.
function atPointer(anchor, w, h, W, H, s) {
    var m = margin * s;
    var x = clampX(anchor.x - w / 2, w, W, m);
    if (anchor.rect && anchor.rect.w > 0 && anchor.rect.h > 0) {
        var below = anchor.rect.y + anchor.rect.h + gap * s;
        var above = anchor.rect.y - gap * s - h;
        var fits = below + h + m <= H;
        return { x: x, y: clampY(fits || above < m ? below : above, h, H, m) };
    }
    return { x: x, y: clampY(anchor.y + 16 * s, h, H, m) };
}

// A height change while it writes moves the bottom edge; when the bottom
// would cross the margin the whole surface moves up instead
function keepInside(y, h, H, s) {
    var m = margin * s;
    if (y + h <= H - m) return y;
    return Math.max(m, H - m - h);
}

// A dragged surface that ends past a margin comes back inside
function settle(x, y, w, h, W, H, s) {
    var m = margin * s;
    return { x: clampX(x, w, W, m), y: clampY(y, h, H, m) };
}

if (typeof module !== "undefined")
    module.exports = { margin: margin, lines: lines, pill: pill, menu: menu, side: side, grow: grow, atPointer: atPointer, keepInside: keepInside, settle: settle };
