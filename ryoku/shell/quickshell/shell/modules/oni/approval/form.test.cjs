const test = require('node:test');
const assert = require('node:assert/strict');
const { of, place, looks } = require('./form.js');

test('stands each design in its own place and falls back to the Lithic form', () => {
    assert.equal(place("lithic", "Right"), "bottom");
    assert.equal(place("material", "Right"), "top");
    assert.equal(place("adwaita", "Left"), "top");
    assert.equal(place("fluent", "Right"), "bottom-right");
    assert.equal(of("unknown"), looks.lithic);
});

test('never stands where the notification stack already is', () => {
    assert.equal(place("material", "Center"), "top-right");
    assert.equal(place("adwaita", "Center"), "top-right");
    assert.equal(place("fluent", "BottomRight"), "top-right");
    for (const design of Object.keys(looks))
        for (const [position, spot] of [["Left", "top-left"], ["Center", "top"], ["Right", "top-right"], ["BottomRight", "bottom-right"]])
            assert.notEqual(place(design, position), spot, design + " over " + position);
});
