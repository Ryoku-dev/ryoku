// Where the voice typing card goes: under the field the words land in, kept
// on the output, and over the field when it sits too low for the card. The
// card's plate is drawn `inset` inside its window, so the window starts that
// far up and left of where the plate should be.
function cardPlace(caret, screenW, screenH, w, h, inset, gap) {
    var left = Math.max(0, Math.min(caret.x - inset, screenW - w));
    var below = caret.y + caret.h + gap - inset;
    var top = below + h <= screenH ? below : Math.max(0, caret.y - gap - h + inset);
    return { left: left, top: top };
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { cardPlace };
