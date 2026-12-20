.pragma library

// Keep accents, emoji modifiers and joiner sequences attached to the glyph
// they modify. No line breaks on a single baseline.
function clusters(text) {
    var units = Array.from(String(text || "").replace(/\r?\n/g, " "));
    var out = [];
    for (var i = 0; i < units.length; i++) {
        var c = units[i];
        if (i && (units[i - 1] === "\u200d" || /[\p{M}\u200d\u{1f3fb}-\u{1f3ff}]/u.test(c)))
            out[out.length - 1] += c;
        else
            out.push(c);
    }
    return out;
}

// The path stretches with the box, leaving room above and below the curve
// for ascenders and descenders. Sample by distance, not Bézier parameter.
function track(samples, w, h, size) {
    var points = [], length = 0;
    var pad = size * .67;
    for (var i = 0; i < samples.length; i++) {
        var x = pad + (w - 2 * pad) * samples[i].x / 1000;
        var y = pad + (h - 2 * pad) * samples[i].y / 1000;
        if (i)
            length += Math.hypot(x - points[i - 1].x, y - points[i - 1].y);
        points.push({ x: x, y: y, at: length });
    }
    return { points: points, length: length };
}

function layout(samples, text, w, h, spacing, align, advance) {
    var glyphs = clusters(text);
    if (!glyphs.length || samples.length < 2 || w < 1 || h < 1)
        return [];
    var widths = glyphs.map(c => Math.max(.08, advance(c) / 100));
    var gaps = widths.map(v => Math.max(.04, v + (spacing || 0)) - v);
    gaps[gaps.length - 1] = 0;
    var total = widths.reduce((n, v, i) => n + v + gaps[i], 0);
    var low = 0, high = Math.min(w, h) * .59;
    for (var j = 0; j < 10; j++) {
        var mid = (low + high) / 2;
        if (track(samples, w, h, mid).length < mid * total)
            high = mid;
        else
            low = mid;
    }
    var size = Math.max(1, Math.floor(low));
    var curve = track(samples, w, h, size);
    var rest = Math.max(0, curve.length - total * size);
    var at = align === "left" ? 0 : align === "right" ? rest : rest / 2;
    var index = 1;
    return glyphs.map(function (letter, i) {
        var centre = at + widths[i] * size / 2;
        at += (widths[i] + gaps[i]) * size;
        while (index < curve.points.length - 1 && curve.points[index].at < centre)
            index++;
        var a = curve.points[index - 1], b = curve.points[index];
        var f = Math.min(1, (centre - a.at) / Math.max(.001, b.at - a.at));
        return { letter: letter, x: a.x + f * (b.x - a.x), y: a.y + f * (b.y - a.y),
            rotation: Math.atan2(b.y - a.y, b.x - a.x) * 180 / Math.PI, size: size };
    });
}
