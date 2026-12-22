// Whether the agent's own pointer is under its status pill, which sits centred
// at the top of the output below the bar. Filming a demo, the agent clicked
// Calc's menu through the pill and hit Stop: the pill steps aside instead.
// ponytail: the bar's height is not known here, so the band below the pill
// window is a fixed 64 px; measure the bar if a tall one still overlaps.
function underPill(at, screenWidth, pillWidth, pillHeight, s) {
    if (!at)
        return false;
    return Math.abs(at.x - screenWidth / 2) < pillWidth / 2 + 16 * s && at.y < pillHeight + 64 * s;
}

// The same for the whole of a thing the owner is to press, not only its middle.
function covers(at, screenWidth, pillWidth, pillHeight, s) {
    const box = at?.box;
    return underPill(box ? { x: Math.max(box[0], Math.min(screenWidth / 2, box[0] + box[2])), y: box[1] } : at, screenWidth, pillWidth, pillHeight, s);
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { underPill, covers };
