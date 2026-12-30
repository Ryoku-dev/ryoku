.pragma library

// Finds words that overlap, spill or leave their shape in a drawn QML tree, whatever style
// drew it. It reads what is on screen: text by its ink, shapes by their own corners.

function rectOf(item, root) {
    const a = item.mapToItem(root, 0, 0), b = item.mapToItem(root, item.width, item.height);
    return { x: Math.min(a.x, b.x), y: Math.min(a.y, b.y), w: Math.abs(b.x - a.x), h: Math.abs(b.y - a.y) };
}

function turned(item, root) {
    return Math.abs(item.mapToItem(root, 0, 0).y - item.mapToItem(root, item.width, 0).y) > 1;
}

function overlap(a, b) {
    const x = Math.max(a.x, b.x), y = Math.max(a.y, b.y);
    const w = Math.min(a.x + a.w, b.x + b.w) - x, h = Math.min(a.y + a.h, b.y + b.h) - y;
    return w > 0 && h > 0 ? { x: x, y: y, w: w, h: h } : null;
}

// the ink of a text, without the empty lead above and below its letters
function inkOf(item, root) {
    const r = rectOf(item, root), scale = r.w / item.width;
    const width = Math.min(item.contentWidth, item.width) * scale;
    const line = item.contentHeight / Math.max(1, item.lineCount);
    const trim = Math.max(0, (line - item.font.pixelSize * 0.72) / 2);
    const across = item.effectiveHorizontalAlignment || item.horizontalAlignment;
    const spare = item.height - item.contentHeight;
    const down = item.verticalAlignment === 128 ? spare / 2 : item.verticalAlignment === 64 ? spare : 0;
    return {
        x: r.x + (across === 4 ? (r.w - width) / 2 : across === 2 ? r.w - width : 0),
        y: r.y + (down + trim) * scale,
        w: width,
        h: (item.contentHeight - 2 * trim) * scale
    };
}

function collect(root) {
    const found = { texts: [], squeezed: [], shapes: [], buttons: [] };
    function visit(item, opacity, clip, path) {
        if (!item || !item.visible)
            return;
        opacity *= item.opacity;
        if (opacity < 0.05)
            return;
        if (item.clip) {
            const own = rectOf(item, root);
            clip = clip ? overlap(clip, own) : own;
            if (!clip)
                return;
        }
        path = path.concat([String(item).replace(/_QML.*|\(.*/, "")]);
        const where = path.slice(-6).join(">");
        if (item.truncated !== undefined && item.contentWidth !== undefined && typeof item.text === "string"
                && item.text.trim() && item.width > 0 && item.color.a > 0.05 && !turned(item, root)) {
            const ink = inkOf(item, root), shown = clip ? overlap(ink, clip) : ink;
            // a line half under a scroll edge is not a fault
            if (shown && shown.h > ink.h * 0.6 && shown.w > ink.w * 0.6)
                found.texts.push({ r: ink, words: item.text.slice(0, 48).replace(/\n/g, " "), where: where,
                    icon: /Symbols/i.test(item.font.family), spills: item.contentWidth > item.width + 1.5 && item.elide === 3, cut: item.truncated });
        }
        // a name with no room left is lost, or lies on its neighbour: no width in a parent that
        // has some, or less than none, which crossed anchors give
        if (item.contentWidth !== undefined && typeof item.text === "string" && item.text.trim()
                && item.width <= 0 && item.color.a > 0.05 && !turned(item, root) && !/Symbols/i.test(item.font.family)
                && (item.width < 0 || item.parent && item.parent.width > 0 && item.parent.height > 0)) {
            const a = item.mapToItem(root, 0, 0), middle = a.y + item.height / 2;
            if (!clip || (middle >= clip.y && middle <= clip.y + clip.h))
                found.squeezed.push({ r: { x: a.x, y: a.y, w: 0, h: 0 },
                    words: item.text.slice(0, 48).replace(/\n/g, " "), where: where });
        }
        if (item.cutTopLeft !== undefined && item.fill !== undefined && item._radius
                && (item.fill.a * opacity > 0.04 || (item.strokeWidth > 0 && item.strokeColor.a * opacity > 0.04))) {
            const corner = value => item.rounded ? item._radius(value)
                : Math.max(0, Math.min(value * (item._scale || 1), Math.min(item.width, item.height) / 2));
            // only the part its list still shows is under anything on screen
            const r = rectOf(item, root), shown = clip ? overlap(r, clip) : r;
            if (shown)
                found.shapes.push({ r: r, shown: shown, round: item.rounded,
                    corners: [item.cutTopLeft, item.cutTopRight, item.cutBottomRight, item.cutBottomLeft].map(corner) });
        }
        if (item.down !== undefined && item.hovered !== undefined && item.autoRepeat !== undefined && item.enabled) {
            const r = rectOf(item, root), lead = item.lithicRow ? item.topPadding : 0;
            const shown = overlap({ x: r.x, y: r.y + lead, w: r.w, h: r.h - lead }, clip || r);
            if (shown)
                found.buttons.push({ r: shown, words: (item.text || item.accessibleName || "").slice(0, 30), where: where });
        }
        for (let at = 0; at < item.children.length; ++at)
            visit(item.children[at], opacity, clip, path);
    }
    visit(root, 1, null, []);
    return found;
}

// how far a point stands inside a shape, its corners counted; below zero it is outside
function depth(x, y, shape) {
    const r = shape.r, right = r.x + r.w - x, left = x - r.x, top = y - r.y, foot = r.y + r.h - y;
    const sides = [[left, top], [right, top], [right, foot], [left, foot]];
    return sides.reduce((least, side, at) => {
        const k = shape.corners[at];
        least = Math.min(least, side[0], side[1]);
        if (!shape.round)
            return Math.min(least, (side[0] + side[1] - k) / Math.SQRT2);
        return side[0] < k && side[1] < k ? Math.min(least, k - Math.hypot(k - side[0], k - side[1])) : least;
    }, 1e9);
}

// words on screen that the pseudo catalogue never touched: nothing translates them
function untranslated(root) {
    return collect(root).texts.filter(text => !text.icon && !text.words.includes("\u27e6")
        && /[A-Za-z]{3}/.test(text.words)).map(text => text.words);
}

function faults(root) {
    const found = collect(root), out = [];
    const add = (kind, words, r, where) => out.push({ kind: kind, words: words, at: [Math.round(r.x), Math.round(r.y)], where: where });
    found.squeezed.forEach(text => add("has no room", text.words, text.r, text.where));
    found.texts.forEach(text => {
        const r = text.r, cx = r.x + r.w / 2, cy = r.y + r.h / 2;
        if (text.spills)
            add("spills", text.words, r, text.where);
        if (text.cut)
            add("is cut off", text.words, r, text.where);
        if (text.icon)
            return;
        let under = null;
        found.shapes.forEach(shape => {
            const s = shape.shown, size = shape.r;
            if (size.w > 8 && size.h > 8 && cx > s.x && cx < s.x + s.w && cy > s.y && cy < s.y + s.h
                    && (!under || size.w * size.h < under.r.w * under.r.h))
                under = shape;
        });
        if (!under)
            return;
        const room = Math.min(depth(r.x, r.y, under), depth(r.x + r.w, r.y, under),
            depth(r.x + r.w, r.y + r.h, under), depth(r.x, r.y + r.h, under));
        if (room < 2)
            add(room < 0 ? "leaves its shape" : "touches its shape's edge", text.words, r, text.where);
    });
    // a button standing over words hides them, unless the words are its own or its row's
    found.texts.filter(text => !text.icon).forEach(text => found.buttons.forEach(button => {
        const both = overlap(text.r, button.r);
        if (both && both.w > 3 && both.h > 3 && both.w * both.h < 0.9 * text.r.w * text.r.h && both.w < text.r.w - 1)
            add("button over words", text.words + " / " + button.words, both, text.where + " || " + button.where);
    }));
    const pairs = (list, least, kind) => list.forEach((a, i) => list.slice(i + 1).forEach(b => {
        const both = overlap(a.r, b.r);
        if (!both || both.w <= least || both.h <= least || a.words === b.words)
            return;
        // a control standing inside a row is meant to; one half over another is not
        if (kind === "buttons overlap" && both.w * both.h >= 0.95 * Math.min(a.r.w * a.r.h, b.r.w * b.r.h))
            return;
        add(kind, a.words + " / " + b.words, both, a.where + " || " + b.where);
    }));
    pairs(found.texts, 2, "words overlap");
    pairs(found.buttons, 3, "buttons overlap");
    return { texts: found.texts.length, shapes: found.shapes.length, faults: out };
}
