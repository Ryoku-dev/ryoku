import test from 'node:test';
import assert from 'node:assert/strict';
import { cardId, crc16, decodeCode, digest, encodeCode, verifyCode } from '../src/codec.js';
import { code, keys, requestCode, setup } from './helpers.js';

test('Crockford aliases, whitespace, request CRC and canonical padding', async () => {
  const { device } = await setup();
  const text = requestCode(device);
  const parsed = await verifyCode('RYQ', text.toLowerCase().replace(/0/g, 'o').replace(/1/g, 'l').replace(/-/g, ' \n-'));
  assert.equal(parsed.cardId, await cardId(device.raw));
  assert.deepEqual(parsed.device, device.raw);
  assert.equal(crc16(new TextEncoder().encode('123456789')), 0x29b1);
  const bytes = decodeCode('RYQ', text); bytes[2] ^= 1;
  await assert.rejects(verifyCode('RYQ', encodeCode('RYQ', bytes)));
  for (const bad of [text + '!', 'RYQ-U', 'RYQ-0', 'x'.repeat(601), text + '0']) await assert.rejects(verifyCode('RYQ', bad));
  const legacy = decodeCode('RYQ', text); legacy[0] = 1;
  const legacyCRC = crc16(legacy.subarray(0, 33));
  legacy[33] = legacyCRC >> 8; legacy[34] = legacyCRC & 255;
  await assert.rejects(verifyCode('RYQ', encodeCode('RYQ', legacy)), /Unsupported code version/);
});

test('every signed code verifies, rejects forgery, tampering, malformed fields and wrong domain', async () => {
  const { owner, mika, device, env } = await setup(), attacker = await keys();
  const badge = await code('RYB', owner, { device });
  const id = (await verifyCode('RYB', badge, env)).id;
  for (const kind of ['RYB', 'RYX']) {
    const fields = { device, id, sha: 'ab'.repeat(32) };
    const text = await code(kind, owner, fields);
    assert.equal((await verifyCode(kind, text, env)).kind, kind);
    await assert.rejects(verifyCode(kind, await code(kind, attacker, fields), env));
    const bytes = decodeCode(kind, text); bytes[3] ^= 1;
    await assert.rejects(verifyCode(kind, encodeCode(kind, bytes), env));
    bytes[0] = 1;
    await assert.rejects(verifyCode(kind, encodeCode(kind, bytes), env), /Unsupported code version/);
    await assert.rejects(verifyCode(kind, encodeCode(kind, decodeCode(kind, text).slice(0, -1)), env));
  }
  assert.equal((await verifyCode('RYB', await code('RYB', mika, { device, issuer: 2, role: 2 }), env)).role, 2);
  await assert.rejects(verifyCode('RYB', await code('RYB', mika, { device, issuer: 2, role: 4 }), env), /Issuer cannot grant role/);
  await assert.rejects(verifyCode('RYB', await code('RYB', owner, { device, issuer: 3 }), env));
  await assert.rejects(verifyCode('RYB', await code('RYB', owner, { device, login: '-bad' }), env));
  const bytes = decodeCode('RYB', badge);
  assert.equal(id, (await digest(bytes)).slice(0, 16));
  await assert.rejects(verifyCode('RYD', encodeCode('RYD', bytes), env), /Invalid code kind or length/);
});

test('a v3 badge carries its signed program; v2 still verifies and other versions do not', async () => {
  const { owner, mika, device, env } = await setup();
  const longest = 'Ryoku v3.0+ '.repeat(3) + 'Edge';
  for (const program of ['Ryoku v2 Hyperion', 'a', longest]) {
    const text = await code('RYB', mika, { device, issuer: 2, role: 1, login: 'tester', program });
    const badge = await verifyCode('RYB', text, env);
    assert.equal(badge.program, program);
    assert.equal(badge.login, 'tester');
    assert.equal(badge.id, (await digest(decodeCode('RYB', text))).slice(0, 16));
    const tampered = decodeCode('RYB', text); tampered[tampered.length - 65] ^= 1;
    await assert.rejects(verifyCode('RYB', encodeCode('RYB', tampered), env), /Invalid program|Invalid signature/);
  }
  const v2 = await verifyCode('RYB', await code('RYB', mika, { device, issuer: 2, role: 1, login: 'tester' }), env);
  assert.equal(v2.program, undefined);
  assert.equal(v2.login, 'tester');
  for (const program of [' Ryoku', 'Ryoku ', 'Ryoku  v2', 'Ryoku_v2', '-Ryoku', 'Ryoku.', 'Ryokú', 'a'.repeat(41)]) {
    await assert.rejects(verifyCode('RYB', await code('RYB', mika, { device, issuer: 2, role: 1, program }), env), /Invalid program/, program);
  }
  // the version picks the domain, so neither layout verifies under the other's signature
  await assert.rejects(verifyCode('RYB', await code('RYB', owner, { device, program: 'Ryoku v2 Hyperion', domain: 'ryoku-badge-v2' }), env), /Invalid signature/);
  await assert.rejects(verifyCode('RYB', await code('RYB', owner, { device, domain: 'ryoku-badge-v3' }), env), /Invalid signature/);
  const v4 = decodeCode('RYB', await code('RYB', owner, { device, program: 'Ryoku v2 Hyperion' })); v4[0] = 4;
  await assert.rejects(verifyCode('RYB', encodeCode('RYB', v4), env), /Unsupported code version/);
  // the codes that stay v2 never take version 3
  for (const kind of ['RYX']) {
    const bytes = decodeCode(kind, await code(kind, owner, { id: v2.id })); bytes[0] = 3;
    await assert.rejects(verifyCode(kind, encodeCode(kind, bytes), env), /Unsupported code version/);
  }
  const request = decodeCode('RYQ', requestCode(device)); request[0] = 3;
  await assert.rejects(verifyCode('RYQ', encodeCode('RYQ', request)), /Unsupported code version/);
});
