const test = require('node:test');
const assert = require('node:assert/strict');
const { place } = require('./placement.js');

test('places the popup beside the pointer and keeps it inside the output', () => {
    assert.deepEqual(place(300, 200, 250, 100, 1000, 800), { x: 312, y: 212 });
    assert.deepEqual(place(980, 780, 250, 100, 1000, 800), { x: 718, y: 668 });
    assert.deepEqual(place(0, 0, 250, 100, 1000, 800), { x: 12, y: 12 });
    assert.deepEqual(place(5, 5, 1200, 900, 1000, 800), { x: 0, y: 0 });
});
