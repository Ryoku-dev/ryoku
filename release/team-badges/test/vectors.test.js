import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { verifyCode } from '../src/codec.js';
import './helpers.js';

const input = JSON.parse(await readFile(new URL('./vectors.json', import.meta.url), 'utf8'));
// The hub still writes card, design and upload vectors here; the gate verifies only badge codes.
const CODES = { request: 'RYQ', badge: 'RYB', revoke: 'RYX' };
const vectors = (Array.isArray(input) ? input : input.vectors).filter(vector => CODES[vector.kind]);
assert.ok(Array.isArray(vectors) && vectors.length > 0, 'vectors.json must contain a nonempty array');

test('cross-language Go vectors', async t => {
  for (const [index, vector] of vectors.entries()) {
    await t.test(`${index}: ${vector.name || vector.kind}`, async () => {
      assert.equal(typeof vector.valid, 'boolean', 'Vector must explicitly state valid');
      const env = {
        ...(vector.OWNER_KEY || vector.ownerKey ? { OWNER_KEY: vector.OWNER_KEY || vector.ownerKey } : {}),
        ...(vector.MIKA_KEY || vector.mikaKey ? { MIKA_KEY: vector.MIKA_KEY || vector.mikaKey } : {}),
      };
      let result, valid = false;
      try { result = await verifyCode(CODES[vector.kind], vector.text, env); valid = true; } catch { valid = false; }
      assert.equal(valid, vector.valid);
      if (valid && result) for (const field of ['id', 'cardId', 'role', 'login', 'issuer', 'day']) if (vector[field] !== undefined) assert.equal(result[field], vector[field], `Mismatched ${field}`);
      // a badge names a program only when its v3 bytes carry one
      if (valid && vector.kind === 'badge') assert.equal(result.program, vector.program, 'Mismatched program');
    });
  }
});
