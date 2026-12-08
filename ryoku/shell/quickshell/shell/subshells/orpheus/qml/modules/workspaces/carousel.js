// Chase window for the workspace strip. The first and last workspace stay
// put. The ones between them share a window that only moves when the active
// workspace reaches either end of it.

function fitSlots(maxWidth, pitch) {
    if (!(pitch > 0) || !(maxWidth > 0))
        return 0;
    return Math.max(3, Math.floor(maxWidth / pitch));
}

function carouselOn(enabled, count, maxWidth, pitch) {
    if (!enabled || count < 3 || !(maxWidth > 0) || !(pitch > 0))
        return false;
    return count > fitSlots(maxWidth, pitch);
}

function middleSlots(enabled, count, maxWidth, pitch) {
    if (!carouselOn(enabled, count, maxWidth, pitch))
        return 0;
    return fitSlots(maxWidth, pitch) - 2;
}

// start is how many middle workspaces are hidden to the left. The first
// workspace pulls the window to the start, the last pulls it to the end,
// and any other workspace pulls it only until that workspace is inside.
function chase(start, activeIndex, count, slots) {
    const middles = Math.max(0, count - 2);
    const cap = Math.max(0, Math.min(slots, middles));
    const maxStart = Math.max(0, middles - cap);
    let next = Number(start) || 0;
    if (cap === 0 || !(count > 2))
        return 0;
    const index = Number(activeIndex);
    if (!(index >= 0))
        return Math.max(0, Math.min(maxStart, next));
    if (index <= 0)
        next = 0;
    else if (index >= count - 1)
        next = maxStart;
    else {
        const mid = index - 1;
        if (mid < next)
            next = mid;
        else if (mid > next + cap - 1)
            next = mid - (cap - 1);
    }
    if (next < 0)
        next = 0;
    if (next > maxStart)
        next = maxStart;
    return next;
}

// Left edge of a workspace slot, in strip coordinates. index may be fractional
// while the active mark stretches between two workspaces. endPad is extra room
// on the inner side of each fixed end so that mark can keep the same gap as
// the middles. The feather of an end mark is not eaten by a neighbour the way
// the marks inside the window are.
function slotOrigin(index, count, shift, pitch, on, slots, endPad) {
    const pad = Number(endPad) || 0;
    if (!on)
        return index * pitch;
    if (index <= 0)
        return 0;
    const lead = pitch + pad;
    if (index >= count - 1)
        return lead + slots * pitch + pad;
    return lead + (index - 1 - shift) * pitch;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        fitSlots: fitSlots,
        carouselOn: carouselOn,
        middleSlots: middleSlots,
        chase: chase,
        slotOrigin: slotOrigin
    };
}
