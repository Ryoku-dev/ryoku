// How each design stands the approval pop-up, in logical px at a UI scale of
// 1: where on the screen, how wide, how far from that edge, the inset of its
// content, the room kept round it for its shadow, how far it travels from its
// edge, and the one move it arrives with and leaves by. Each sits where its
// own platform puts a question that needs an answer: Lithic rises at the foot
// like a Settings notice, Material and Adwaita hang a heads-up banner under
// the top edge, Fluent slides a toast in at the lower right. Material and
// Adwaita land on a spring that passes its mark a little; Lithic and Fluent
// are damped to land without one.

var looks = {
    "lithic": { place: "bottom", width: 420, gap: 20, pad: 16, bleed: 28, travel: 28,
        inMs: 240, outMs: 160, inCurve: [0.2, 0, 0, 1, 1, 1], outCurve: [0.4, 0, 1, 1, 1, 1],
        shadows: [{ y: 8, blur: 24, spread: -2, dark: 0.85, light: 0.32 }] },
    "material": { place: "top", width: 424, gap: 14, pad: 18, bleed: 26, travel: 40,
        inMs: 420, outMs: 180, inCurve: [0.38, 1.21, 0.22, 1, 1, 1], outCurve: [0.3, 0, 0.8, 0.15, 1, 1],
        shadows: [{ y: 2, blur: 10, spread: 2, dark: 0.3, light: 0.15 }, { y: 1, blur: 3, spread: 0, dark: 0.4, light: 0.22 }] },
    "adwaita": { place: "top", width: 420, gap: 14, pad: 16, bleed: 30, travel: 22,
        inMs: 300, outMs: 150, inCurve: [0.3, 1.14, 0.5, 1, 1, 1], outCurve: [0.55, 0.085, 0.68, 0.53, 1, 1],
        shadows: [{ y: 4, blur: 22, spread: 2, dark: 0.5, light: 0.1 }, { y: 1, blur: 3, spread: 1, dark: 0.3, light: 0.07 }] },
    "fluent": { place: "bottom-right", width: 416, gap: 12, pad: 16, bleed: 30, travel: 48,
        inMs: 300, outMs: 200, inCurve: [0, 0, 0, 1, 1, 1], outCurve: [0.7, 0, 1, 0.5, 1, 1],
        shadows: [{ y: 8, blur: 28, spread: 0, dark: 0.6, light: 0.18 }] }
};

// the place the reader's notification stack already stands in
var taken = { "Left": "top-left", "Center": "top", "Right": "top-right", "BottomRight": "bottom-right" };

function of(design) {
    return looks[design] || looks.lithic;
}

// Where the pop-up stands: the design's own place, or the upper right when
// the reader's notifications stack in that place, since they then leave the
// upper right free.
function place(design, notifications) {
    var own = of(design).place;
    return taken[notifications] === own ? "top-right" : own;
}

if (typeof module !== 'undefined')
    module.exports = { of, place, looks };
