.pragma library

// Where a widget added with one click goes: its own spot when that is clear,
// else the nearest clear one. Boxes are {x, y, width, height} in screen pixels.
// Null means leave it: already clear, or no room anywhere.
function freeSpot(box, others, screen, margin, step) {
    const gap = 12;
    const hits = (x, y) => others.some(o =>
        x < o.x + o.width + gap && x + box.width + gap > o.x
        && y < o.y + o.height + gap && y + box.height + gap > o.y);
    if (!hits(box.x, box.y))
        return null;
    let best = null;
    let bestDistance = Infinity;
    for (let y = margin; y + box.height <= screen.height - margin; y += step) {
        for (let x = margin; x + box.width <= screen.width - margin; x += step) {
            const distance = Math.hypot(x - box.x, y - box.y);
            if (distance < bestDistance && !hits(x, y)) {
                best = { x: Math.round(x), y: Math.round(y) };
                bestDistance = distance;
            }
        }
    }
    return best;
}
