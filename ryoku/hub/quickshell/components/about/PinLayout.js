.pragma library

// A linked poster can have a baked-in front sticker even when the live
// scene keeps it on the back. Reserve its full footprint without drawing it.
function posterCode(sticker, width, height) {
    var unit = sticker.large ? 4 : 3;
    var w = sticker.finish === "orbit" ? 49 * unit : 37 * unit + 12;
    var h = w + (sticker.details ? 43 : 0);
    var forced = sticker.back || sticker.hidden;
    return { x: Math.round((width - w) * (forced ? .965 : sticker.x || 0)),
             y: Math.round((height - h) * (forced ? .975 : sticker.y || 0)), width: w, height: h };
}

// The code owns every pixel in its box. If its size, position or side
// changes, move the pin to the nearest free edge without losing its anchor.
function position(sticker, size, width, height, code) {
    var maxX = width - size, maxY = height - size;
    var x = Math.round((sticker.pinMoved ? sticker.pinX || 0 : .95) * maxX);
    var y = Math.round((sticker.pinMoved ? sticker.pinY || 0 : .04) * maxY);
    if (!code)
        return { x: x, y: y };
    var left = code.x - size - 6, right = code.x + code.width + 6;
    var top = code.y - size - 6, bottom = code.y + code.height + 6;
    if (x <= left || x >= right || y <= top || y >= bottom)
        return { x: x, y: y };
    var candidates = [{ x: left, y: y }, { x: right, y: y }, { x: x, y: top }, { x: x, y: bottom }];
    var best = null, distance = Infinity;
    for (var i = 0; i < candidates.length; ++i) {
        var p = candidates[i];
        if (p.x < 0 || p.x > maxX || p.y < 0 || p.y > maxY)
            continue;
        var d = Math.abs(p.x - x) + Math.abs(p.y - y);
        if (d < distance) {
            distance = d;
            best = p;
        }
    }
    return best || { x: x, y: y };
}
