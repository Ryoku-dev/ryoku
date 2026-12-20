.pragma library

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
