.pragma library

// Card Studio's fixed geometry and limits, shared by the editor, the canvas and the baker.
// Card coordinates are the TradingCard's own 630 x 880.

var FPS = 12;
var MAX_FRAMES = 72;
var CARD = { width: 630, height: 880 };
var LIMITS = {
    layers: 64,
    motions: 3,
    effects: 6,
    undo: 200,
    name: 24,
    loopMin: 1,
    loopMax: 6,
    sizeMin: 0.01,
    sizeMax: 4,
    skew: 60,
    outline: 0.2,
    speedMin: 1,
    speedMax: 4,
    amountMax: 2
};

var WHOLE = { x: 0, y: 0, width: 630, height: 880 };
var ART = { x: 35, y: 112, width: 560, height: 390 };

// Stills bake at twice the card's scale and moving planes at the card's own: the pack's
// decoded-pixel budget counts every frame, and the card cover-fits design images, so a moving
// plane only looks softer. The moving frame and emblem are the smallest the design checks take.
var TABLE = {
    background: { name: "background", rect: WHOLE, baked: { width: 1260, height: 1760 }, moving: { width: 630, height: 880 }, field: "card.background" },
    art0: { name: "art0", rect: ART, baked: { width: 1120, height: 780 }, moving: { width: 560, height: 390 }, field: "card.art" },
    art1: { name: "art1", rect: ART, baked: { width: 1120, height: 780 }, moving: { width: 560, height: 390 }, field: "card.art" },
    art2: { name: "art2", rect: ART, baked: { width: 1120, height: 780 }, moving: { width: 560, height: 390 }, field: "card.art" },
    art3: { name: "art3", rect: ART, baked: { width: 1120, height: 780 }, moving: { width: 560, height: 390 }, field: "card.art" },
    frame: { name: "frame", rect: WHOLE, baked: { width: 1260, height: 1760 }, moving: { width: 630, height: 880 }, field: "card.frame" },
    // where TradingCard seals the badge
    emblem: { name: "emblem", rect: { x: 502, y: 78, width: 104, height: 104 }, baked: { width: 512, height: 512 }, moving: { width: 256, height: 256 }, field: "badge.emblem" }
};

// design.go's designPixelLimit: every frame of every image in a pack, decoded
var PIXEL_LIMIT = 64000000;
// what a bake adds besides the planes: the drawn emblem, the blank art plane, the glow mask
var EMBLEM_STILL = 512 * 512;
var ART_BLANK = 1120 * 780;
var GLOW = 560 * 390;
// the effects DesignEffects draws through the glow mask
var GLOW_EFFECTS = { hexgrid: true, circuit: true, scan: true, embers: true, aurora: true };

// bottom to top, the order the card draws them in
var planes = ["background", "art0", "art1", "art2", "art3", "frame", "emblem"];

function plane(name) {
    return TABLE[name] || null;
}

// the plane's drawing size, which is also what a still bakes at
function planeSize(name) {
    var p = TABLE[name];
    return p ? { width: p.baked.width, height: p.baked.height } : null;
}

function bakedSize(name, moving) {
    var p = TABLE[name];
    var s = p ? (moving ? p.moving : p.baked) : null;
    return s ? { width: s.width, height: s.height } : null;
}

function planeRect(name) {
    var p = TABLE[name];
    return p ? { x: p.rect.x, y: p.rect.y, width: p.rect.width, height: p.rect.height } : null;
}

function clamp(v, lo, hi) {
    var n = Number(v);
    if (!isFinite(n))
        return lo;
    return n < lo ? lo : (n > hi ? hi : n);
}

function framesFor(loop) {
    return Math.round(clamp(loop, LIMITS.loopMin, LIMITS.loopMax) * FPS);
}

// a loop is a whole number of frames, so the last frame flows into the first
function snapLoop(seconds) {
    return framesFor(seconds) / FPS;
}

function hex(n) {
    var s = "";
    for (var i = 0; i < n; i++)
        s += Math.floor(Math.random() * 16).toString(16);
    return s;
}

// a short id with the given prefix that none of `taken` already uses
function newId(taken, prefix) {
    var used = {};
    var list = taken || [];
    for (var i = 0; i < list.length; i++)
        used[list[i]] = true;
    var head = prefix === undefined ? "l" : prefix;
    var id = head + hex(4);
    while (used[id])
        id = head + hex(4);
    return id;
}

function clampMotion(m) {
    return {
        preset: String(m.preset || ""),
        amount: clamp(m.amount === undefined ? 1 : m.amount, 0, LIMITS.amountMax),
        speed: Math.round(clamp(m.speed === undefined ? 1 : m.speed, LIMITS.speedMin, LIMITS.speedMax)),
        phase: clamp(m.phase || 0, 0, 1)
    };
}

function num(v, fallback) {
    var n = Number(v);
    return v === undefined || v === null || v === "" || !isFinite(n) ? fallback : n;
}

// a copy of the layer with every number inside the limits project.json allows
function clampLayer(layer) {
    var out = {};
    for (var k in layer)
        out[k] = layer[k];
    out.x = clamp(num(layer.x, 0.5), -4, 5);
    out.y = clamp(num(layer.y, 0.5), -4, 5);
    out.w = clamp(num(layer.w, 0.4), LIMITS.sizeMin, LIMITS.sizeMax);
    out.h = clamp(num(layer.h, 0.4), LIMITS.sizeMin, LIMITS.sizeMax);
    out.rotation = clamp(num(layer.rotation, 0), -3600, 3600);
    out.skewX = clamp(num(layer.skewX, 0), -LIMITS.skew, LIMITS.skew);
    out.opacity = clamp(num(layer.opacity, 1), 0, 1);
    out.name = String(layer.name || "").slice(0, LIMITS.name);
    var o = layer.outline || {};
    out.outline = { width: clamp(o.width || 0, 0, LIMITS.outline), color: String(o.color || "#000000") };
    var motion = Array.isArray(layer.motion) ? layer.motion.slice(0, LIMITS.motions) : [];
    out.motion = motion.map(clampMotion);
    return out;
}

function planeLayers(project, name) {
    var layers = project && Array.isArray(project.layers) ? project.layers : [];
    return layers.filter(function (l) { return l.plane === name && l.visible !== false; });
}

function assetMoves(project, src) {
    var info = project && project.assets ? project.assets[src] : null;
    return !!info && info.frames > 1;
}

function planeAnimated(project, name) {
    var layers = planeLayers(project, name);
    for (var i = 0; i < layers.length; i++) {
        var l = layers[i];
        if (Array.isArray(l.motion) && l.motion.length > 0)
            return true;
        if (l.kind === "image" && assetMoves(project, l.src))
            return true;
    }
    return false;
}

// the planes a bake draws, bottom first, each with its frame count and baked size
function bakePlan(project) {
    var out = [];
    for (var i = 0; i < planes.length; i++) {
        var name = planes[i];
        if (planeLayers(project, name).length === 0)
            continue;
        var moving = planeAnimated(project, name);
        var size = bakedSize(name, moving);
        out.push({
            name: name,
            frames: moving ? framesFor(project.loop) : 1,
            width: size.width,
            height: size.height
        });
    }
    return out;
}

// the decoded pixels a bake of the project would hold against the pack's limit, the way
// `ryoku-hub studio bake` counts them before it encodes anything; heaviest is the plane that
// holds the most, "" when nothing is drawn
function budget(project) {
    var plan = bakePlan(project);
    var pixels = 0, heaviest = "", most = 0, heaviestMoves = false;
    var hasEmblem = false, hasArt = false;
    for (var i = 0; i < plan.length; i++) {
        var p = plan[i];
        var n = p.width * p.height * p.frames;
        pixels += n;
        if (n > most || (n === most && heaviest !== "" && p.name < heaviest)) {
            heaviest = p.name;
            most = n;
            heaviestMoves = p.frames > 1;
        }
        hasEmblem = hasEmblem || p.name === "emblem";
        hasArt = hasArt || p.name.indexOf("art") === 0;
    }
    if (!hasEmblem)
        pixels += EMBLEM_STILL;
    if (!hasArt)
        pixels += ART_BLANK;
    var effects = project && project.card && Array.isArray(project.card.effects) ? project.card.effects : [];
    if (hasArt && effects.some(function (e) { return !!e && GLOW_EFFECTS[e.id] === true; }))
        pixels += GLOW;
    return {
        pixels: pixels,
        limit: PIXEL_LIMIT,
        fraction: pixels / PIXEL_LIMIT,
        heaviest: heaviest,
        heaviestMoves: heaviestMoves
    };
}
