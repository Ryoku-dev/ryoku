// Holds the hand-written parts of the styles against the generated ones. Run: node check.mjs
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {DESIGNS, ROLE_KEYS, rolesFromPalette} from './palette.js';
import {springAt} from './spring.js';

const read = file => readFileSync(new URL(file, import.meta.url), 'utf8');
const kebab = name => name.replace(/[A-Z]/g, letter => `-${letter.toLowerCase()}`);
const values = read('styles.css');
for (const design of DESIGNS) {
  for (const mode of ['dark', 'light']) {
    const roles = rolesFromPalette({}, {mode, design});
    for (const role of ROLE_KEYS) assert.match(roles[role], /^rgb/, `${design} ${mode}: ${role}`);
  }
}

// a role is what a paint may name, so each one has to be published
const roles = new Set(ROLE_KEYS.map(role => `--lithic-${kebab(role)}`));
for (const [, paint] of values.matchAll(/--lithic-paint-[\w-]+: ([^;]+);/g)) {
  for (const [name] of paint.matchAll(/--lithic-[\w-]+/g)) assert.ok(roles.has(name), `a paint names ${name}, which palette.js does not write`);
}

assert.deepEqual(springAt(0, 0, 1, 0.6, 800, 0), [0, 0]);
assert.ok(Math.max(...Array.from({length: 60}, (_, i) => springAt(0, 0, 1, 0.6, 800, i / 100)[0])) > 1.05, 'a loose spring passes its place');
for (const damping of [0.6, 1]) assert.ok(Math.abs(springAt(0, 5, 1, damping, 800, 2)[0] - 1) < 1e-6, 'a spring rests at its target');
console.log(`ok   web styles: ${DESIGNS.join(', ')}`);
