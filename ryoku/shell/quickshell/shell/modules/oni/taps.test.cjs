const test = require('node:test');
const assert = require('node:assert/strict');
const { tap } = require('./taps.js');

test('opens on three quick taps and resets for the next gesture', () => {
    let times = [];
    for (const now of [1000, 1200]) {
        const next = tap(times, now);
        assert.equal(next.open, false);
        times = next.times;
    }
    const third = tap(times, 1400);
    assert.equal(third.open, true);
    assert.deepEqual(third.times, []);
    assert.equal(tap(third.times, 1500).open, false);
});

test('discards slow or out-of-order taps', () => {
    assert.equal(tap([1000, 1200], 2200).open, false);
    assert.equal(tap([1000, 1200], 900).open, false);
});
