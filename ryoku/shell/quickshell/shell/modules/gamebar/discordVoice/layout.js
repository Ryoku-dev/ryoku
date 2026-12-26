// The pinned Voice overlay geometry. The compact panel and the card that draws
// it must agree on the same numbers, so both read them here.

var PAD = 12;
var HEADER = 40;
var GAP = 10;
var SPACE = 9;
var NAME = 16;
var NAME_SIDE = 56;
var NAME_CHAR = 6;
var NAME_MAX = 210;
var NAME_GAP = 1;
var FLOOR = 344;
var CAP = 1100;
var AVATAR_MIN = 32;
var AVATAR_MAX = 72;
var CELL_MIN = 76;
var LAYOUTS = ["grid", "pills", "strip", "spotlight", "roster"];

function normalizeLayout(value) {
    return LAYOUTS.indexOf(value) >= 0 ? value : "grid";
}

function layoutUsesVertical(layout) {
    var mode = normalizeLayout(layout);
    return mode === "grid" || mode === "pills";
}

function layoutUsesAlign(layout, vertical) {
    return layoutUsesVertical(layout) && vertical === true;
}

function pillAvatar(avatarSize) {
    return Math.max(24, Math.min(44, Math.round(avatar(avatarSize) * 0.66)));
}

function pillHeight(avatarSize) {
    return pillAvatar(avatarSize) + 12;
}

function pillWidth(avatarSize, names, nameChars) {
    var av = pillAvatar(avatarSize);
    if (!names)
        return av + 28;
    return Math.max(132, av + nameWidth(nameChars) + 46);
}

function pillColumns(width, count, avatarSize, names, vertical, nameChars) {
    if (count <= 0 || vertical)
        return 1;
    var pw = pillWidth(avatarSize, names, nameChars);
    var fit = Math.floor((width - PAD * 2 + 6) / (pw + 6));
    return Math.max(1, Math.min(4, count, fit));
}

function rosterRowHeight(avatarSize) {
    return Math.max(38, Math.min(54, Math.round(avatar(avatarSize) * 0.72) + 10));
}

function stripAvatar(avatarSize) {
    return Math.max(26, Math.min(46, Math.round(avatar(avatarSize) * 0.7)));
}

function sizeForLayout(layout, fullWidth, count, avatarSize, names, vertical, namePosition, gap, nameChars, showControls) {
    var mode = normalizeLayout(layout);
    var shown = Math.max(0, Math.min(8, count));
    var av = avatar(avatarSize);
    var safeFull = Math.max(240, fullWidth);

    if (mode === "grid")
        return size(safeFull, shown, av, names, vertical, namePosition, gap, nameChars);

    if (mode === "pills") {
        var pw = pillWidth(av, names, nameChars);
        var ph = pillHeight(av);
        var cols = pillColumns(safeFull, shown, av, names, vertical, nameChars);
        var rows = shown > 0 ? Math.ceil(shown / cols) : 0;
        var gridW = cols * pw + Math.max(0, cols - 1) * 6;
        var w = Math.min(safeFull, Math.max(vertical ? 210 : 280, gridW + PAD * 2));
        var h = PAD * 2 + HEADER + (rows > 0 ? GAP + rows * ph + (rows - 1) * 6 : 0);
        return { w: w, h: h };
    }

    if (mode === "strip") {
        var sav = stripAvatar(av);
        var controlsW = showControls !== false ? 60 : 0;
        var speakerW = names && shown > 0 ? Math.min(148, nameWidth(nameChars) + 22) : 0;
        var avatarsW = shown > 0 ? shown * (sav + 6) - 6 : 96;
        var innerW = 34 + 10 + avatarsW + (speakerW > 0 ? 10 + speakerW : 0) + (controlsW > 0 ? 10 + controlsW : 0);
        return {
            w: Math.max(240, Math.min(CAP, innerW + PAD * 2)),
            h: PAD * 2 + Math.max(38, sav + 10)
        };
    }

    if (mode === "spotlight") {
        var heroAv = Math.min(72, Math.round(av * 1.12));
        var heroH = Math.max(66, heroAv + 18);
        var railAv = Math.max(26, Math.min(40, Math.round(av * 0.62)));
        var railCell = names ? Math.max(railAv, 48) : railAv;
        var railItemH = railAv + (names ? 18 : 6);
        var wSpot = Math.min(safeFull, Math.max(280, Math.min(420, heroAv + nameWidth(nameChars) + 152)));
        var quietCount = Math.max(0, shown - 1);
        var innerSpotW = Math.max(railCell, wSpot - PAD * 2);
        var perRow = Math.max(1, Math.floor((innerSpotW + 6) / (railCell + 6)));
        var railRows = quietCount > 0 ? Math.ceil(quietCount / perRow) : 0;
        var railH = railRows > 0 ? railRows * railItemH + (railRows - 1) * 6 : 0;
        var hSpot = PAD * 2 + HEADER;
        if (shown > 0)
            hSpot += GAP + heroH + (railH > 0 ? 8 + railH : 0);
        return { w: wSpot, h: hSpot };
    }

    // "roster": clean vertical comms manifest
    var rowH = rosterRowHeight(av);
    var wRoster = Math.min(safeFull, Math.max(270, Math.min(390, Math.round(av * 0.72) + nameWidth(nameChars) + 150)));
    var hRoster = PAD * 2 + HEADER + (shown > 0 ? GAP + shown * rowH + (shown - 1) * 5 : 0);
    return { w: wRoster, h: hRoster };
}

function avatar(value) {
    var size = typeof value === "number" ? value : 52;
    return Math.max(AVATAR_MIN, Math.min(AVATAR_MAX, size));
}

function beside(namePosition) {
    return namePosition === "left" || namePosition === "right";
}

function nameWidth(nameChars) {
    if (typeof nameChars !== "number")
        return NAME_SIDE;
    return Math.max(NAME_SIDE, Math.min(NAME_MAX, nameChars * NAME_CHAR));
}

function cell(avatarSize, names, namePosition, gap, nameChars) {
    var space = typeof gap === "number" ? gap : 0;
    if (!names)
        return avatarSize + 8;
    var text = nameWidth(nameChars);
    // A left-side name narrows to make the gap, so only a right-side name
    // needs extra width. The avatar stays put either way.
    var extra = namePosition === "right" ? space : 0;
    return beside(namePosition)
        ? Math.max(avatarSize + text + extra, CELL_MIN)
        : Math.max(avatarSize, text, CELL_MIN);
}

function rowHeight(avatarSize, names, namePosition, gap) {
    var space = typeof gap === "number" ? gap : 0;
    return avatarSize + (names && !beside(namePosition) ? NAME + space : 0);
}

// How many rows fit in a surface's available height: chrome + rows*rowHeight
// + (rows-1)*spacing must stay under available.
function maxRows(chrome, rowH, spacing, available) {
    var budget = available - chrome + spacing;
    if (budget < rowH)
        return 1;
    return Math.max(1, Math.floor(budget / (rowH + spacing)));
}

function columns(width, count, avatarSize, names, vertical, namePosition, gap, nameChars) {
    if (count <= 0 || vertical)
        return 1;
    var size = cell(avatarSize, names, namePosition, gap, nameChars);
    var design = Math.floor((CAP + SPACE) / (size + SPACE));
    var frame = Math.floor((width - PAD * 2 + SPACE) / (size + SPACE));
    return Math.max(1, Math.min(8, count, design, frame));
}

function size(fullWidth, count, avatarSize, names, vertical, namePosition, gap, nameChars) {
    var shown = Math.max(0, Math.min(8, count));
    var cols = columns(fullWidth, shown, avatarSize, names, vertical, namePosition, gap, nameChars);
    var rows = shown > 0 ? Math.ceil(shown / cols) : 0;
    var grid = cols * cell(avatarSize, names, namePosition, gap, nameChars) + (cols - 1) * SPACE;
    var height = PAD * 2 + HEADER;
    if (rows > 0)
        height += GAP + rows * rowHeight(avatarSize, names, namePosition, gap) + (rows - 1) * SPACE;
    return {
        w: Math.min(fullWidth, Math.max(FLOOR, grid + PAD * 2)),
        h: height
    };
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {
        PAD, HEADER, GAP, SPACE, NAME, NAME_SIDE, NAME_CHAR, NAME_MAX, NAME_GAP, LAYOUTS,
        avatar, beside, nameWidth, cell, rowHeight, maxRows, columns, size,
        normalizeLayout, layoutUsesVertical, layoutUsesAlign, pillAvatar, pillHeight, pillWidth,
        pillColumns, rosterRowHeight, stripAvatar, sizeForLayout
    };
