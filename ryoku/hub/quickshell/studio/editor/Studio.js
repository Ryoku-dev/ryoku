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
    amountMax: 2,
    text: 160,
    stroke: 400,
    spacingMin: -0.2,
    spacingMax: 1,
    offset: 0.5
};

// Whether a design may keep this installed font: names the Hub's own check accepts when it saves.
// That check allows any letter; Qt's engine has no \p{L}, so the scripts font names use are listed.
function fontName(name) {
    return /^[0-9A-Za-z\u00c0-\u00d6\u00d8-\u00f6\u00f8-\u02c1\u0391-\u03a1\u03a3-\u03ce\u0400-\u0481\u048a-\u052f\u05d0-\u05ea\u0620-\u064a\u0904-\u0939\u0e01-\u0e30\u3041-\u3096\u30a1-\u30fa\u30fc-\u30fe\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7a3 ._+&'()-]{1,64}$/.test(name);
}

// a name none of `taken` has yet: "My card", then "My card 2". ryoku-hub takes 24 characters
function freshName(wanted, taken) {
    var cut = (text, most) => [...text].slice(0, most).join("").trim();
    var base = cut(wanted, LIMITS.name);
    var name = base;
    for (var n = 2; taken.indexOf(name) >= 0; n++)
        name = cut(base, LIMITS.name - 1 - String(n).length) + " " + n;
    return name;
}

// what a part of a layer starts as when the reader turns it on; `accent` is the card's own.
// studioedit.go has the same values
var PARTS = {
    fill: { kind: "linear", color: "accent", angle: 90 },
    shadow: { color: "#000000", x: 0, y: 0.04, blur: 0.5, strength: 0.6 },
    adjust: { brightness: 0, contrast: 0, saturation: 0, blur: 0 }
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

// Fractions of the target plane, preserving the source aspect even at the
// maximum allowed magnification. A later Fit recovers every cropped edge.
function framePicture(plane, source, cover) {
    const size = planeSize(plane);
    if (!size || !(source?.width > 0 && source?.height > 0))
        return {};
    const aspect = source.width * size.height / (source.height * size.width);
    const h = Math.min(cover ? Math.max(1, 1 / aspect) : Math.min(1, 1 / aspect),
                       LIMITS.sizeMax, LIMITS.sizeMax / aspect);
    return { x: .5, y: .5, w: h * aspect, h: h };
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

// Fit imported pixel art to whole pixels of the exported plane. Keep the
// nearest top-left pixel when the source has an odd number of texels.
function pixelFit(layer, asset, size, factor) {
    if (!asset || !size || !layer || factor < 1 || factor !== Math.round(factor))
        return null;
    var w = asset.width * factor, h = asset.height * factor;
    var x = Math.round(layer.x * size.width - w / 2), y = Math.round(layer.y * size.height - h / 2);
    if (w / size.width < LIMITS.sizeMin || h / size.height < LIMITS.sizeMin
        || w / size.width > LIMITS.sizeMax || h / size.height > LIMITS.sizeMax)
        return null;
    return { w: w / size.width, h: h / size.height, x: (x + w / 2) / size.width, y: (y + h / 2) / size.height };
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
        amount: clamp(m.amount === undefined ? 1 : m.amount, 0, m.preset === "morph" ? 1 : LIMITS.amountMax),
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
    var out = Object.assign({}, layer);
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
    // A mixed selection can copy a path's motions onto non-path layers.
    if (out.kind !== "path")
        delete out.pathTo;
    out.motion = motion.filter(m => m.preset !== "morph" || !!out.pathTo).map(clampMotion);
    clampStyle(out, layer);
    return out;
}

// the parts a layer may wear; one that is off is left out of the project
function clampStyle(out, layer) {
    ["fill", "shadow", "adjust"].forEach(function (part) {
        if (!layer[part])
            delete out[part];
    });
    if (out.fill)
        out.fill = { kind: out.fill.kind === "radial" ? "radial" : "linear", color: String(out.fill.color || "#000000"), angle: clamp(out.fill.angle || 0, -360, 360) };
    if (out.shadow)
        out.shadow = {
            color: String(out.shadow.color || "#000000"),
            x: clamp(out.shadow.x || 0, -LIMITS.offset, LIMITS.offset), y: clamp(out.shadow.y || 0, -LIMITS.offset, LIMITS.offset),
            blur: clamp(out.shadow.blur || 0, 0, 1), strength: clamp(num(out.shadow.strength, 0.6), 0, 1)
        };
    if (out.adjust)
        out.adjust = {
            brightness: clamp(out.adjust.brightness || 0, -1, 1), contrast: clamp(out.adjust.contrast || 0, -1, 1),
            saturation: clamp(out.adjust.saturation || 0, -1, 1), blur: clamp(out.adjust.blur || 0, 0, 1)
        };
    if (out.kind === "text") {
        out.text = String(out.text || "").slice(0, LIMITS.text);
        out.spacing = clamp(out.spacing || 0, LIMITS.spacingMin, LIMITS.spacingMax);
    }
    if (out.kind === "path")
        out.stroke = clamp(out.stroke || 0, 0, LIMITS.stroke);
}

// where a layer's picture or QML is on disk, "" for the kinds drawn from the library
function sourceUrl(project, layer) {
    if (!project || !project.dir || !layer || !layer.src)
        return "";
    if (layer.kind === "image")
        return "file://" + project.dir + "/assets/" + layer.src;
    return layer.kind === "qml" ? qmlUrl(project, layer.src) : "";
}
// Qt keeps what it loaded and which files a folder held, both by the spelling of the path, so a
// file brought in while the studio is open is "missing" under the old one. Each set of QML files
// spells the same folder its own way: the bits of a hash as "/" and "/."
function qmlUrl(project, name) {
    if (!project || !project.dir || !project.data || !/^[A-Za-z][A-Za-z0-9_-]{0,40}\.qml$/.test(name || ""))
        return "";
    var hash = 5381;
    JSON.stringify(project.data.qml || {}).split("").forEach(function (c) { hash = (Math.imul(hash, 33) ^ c.charCodeAt(0)) >>> 0; });
    var way = hash.toString(2).replace(/0/g, "/").replace(/1/g, "/.");
    return "file://" + project.dir + way + "/qml/" + name;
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
        // the reader's QML may move on its own, so its plane always bakes as frames
        if (l.kind === "qml" || l.kind === "image" && assetMoves(project, l.src))
            return true;
    }
    return false;
}

// the planes a bake draws, bottom first, each with its frame count and baked size
function bakePlan(project) {
    var out = [];
    var scene = project && project.card && project.card.scene;
    for (var i = 0; i < planes.length; i++) {
        var name = planes[i];
        var drawn = planeLayers(project, name).length > 0;
        var world = !drawn && name === "background" && scene && scene.preset && scene.preset !== "print"
            && project.card.sticker && project.card.sticker.enabled && !project.face;
        if (!world && !drawn)
            continue;
        var moving = planeAnimated(project, name);
        var size = bakedSize(name, moving);
        var step = {
            name: name,
            frames: moving ? framesFor(project.loop) : 1,
            width: size.width,
            height: size.height
        };
        if (world)
            step.world = true;
        out.push(step);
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

// one plane's layers, bottom first, with the ones in `ids` moved: "front", "back", "forward" or
// "backward". Chosen layers side by side move as one
function reorder(layers, ids, how) {
    var chosen = function (l) { return ids.indexOf(l.id) >= 0; };
    var rest = layers.filter(function (l) { return !chosen(l); });
    var picked = layers.filter(chosen);
    if (how === "front")
        return rest.concat(picked);
    if (how === "back")
        return picked.concat(rest);
    var out = layers.slice();
    var up = how === "forward";
    for (var n = 0; n < out.length; n++) {
        var i = up ? out.length - 1 - n : n, next = up ? i + 1 : i - 1;
        if (chosen(out[i]) && next >= 0 && next < out.length && !chosen(out[next])) {
            var l = out[i];
            out[i] = out[next];
            out[next] = l;
        }
    }
    return out;
}

// A parent must be on the same plane and outside this part's subtree.
function rigParents(layers, chosen) {
    if (!chosen)
        return [];
    var parts = {};
    layers.forEach(l => parts[l.id] = l);
    return layers.filter(l => {
        if (l.plane !== chosen.plane)
            return false;
        for (var i = 0; l && i < layers.length; i++) {
            if (l.id === chosen.id)
                return false;
            l = parts[l.parentPart];
        }
        return !l;
    });
}

function releaseParts(layers) {
    var planes = {};
    layers.forEach(l => planes[l.id] = l.plane);
    return layers.map(l => l.parentPart && planes[l.parentPart] !== l.plane
        ? Object.assign({}, l, { parentPart: "" }) : l);
}
