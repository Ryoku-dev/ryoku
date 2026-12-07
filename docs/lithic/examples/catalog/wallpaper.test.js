import assert from 'node:assert/strict';
import test from 'node:test';
import {extractSeed} from './wallpaper.js';

const pixels = (...groups) => Uint8ClampedArray.from(groups.flatMap(([count, ...rgba]) => Array(count).fill(rgba).flat()));

test('broad yellow paper wins over a saturated blue detail', () => {
  assert.equal(extractSeed(pixels([90, 181, 154, 62, 255], [10, 0, 50, 255, 255])), '#b59a3e');
});

test('blue survives dark and transparent distractors', () => {
  assert.equal(extractSeed(pixels([10, 60, 93, 164, 255], [30, 5, 4, 4, 255], [60, 230, 100, 50, 0])), '#3c5da4');
});

test('neutral image with a tiny vivid detail has no reliable hue', () => {
  assert.equal(extractSeed(pixels([99, 128, 128, 128, 255], [1, 230, 100, 50, 255])), null);
  assert.equal(extractSeed(pixels([100, 230, 100, 50, 0])), null);
});
