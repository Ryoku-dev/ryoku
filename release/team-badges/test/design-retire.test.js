import test from 'node:test';
import assert from 'node:assert/strict';
import { base64, concat, unhex, verifyCode } from '../src/codec.js';
import { call, code, keys, now, setup, sign } from './helpers.js';

const JSON_TYPE = { 'Content-Type': 'application/json' };
const LOGIN = 'aethctl';
const SHA = 'ab'.repeat(32);
const time = value => concat(new Uint8Array(4), new Uint8Array([value >>> 24 & 255, value >>> 16 & 255, value >>> 8 & 255, value & 255]));

// the holder's own proof: their badge's device key over the design hash, the moment and which way
async function retire(state, device, sha, undo, at = now()) {
  const badge = await code('RYB', state.owner, { device, login: LOGIN });
  return { sha, at, undo, badge, sig: base64(await sign(device, 'ryoku-design-retire-v1', concat(unhex(sha), time(at), new Uint8Array([undo ? 1 : 0])))) };
}
// the owner ships a design for the login, on the device's badge
async function held(state, device = state.device, sha = SHA, approvedAt = 1794697200) {
  const badge = await code('RYB', state.owner, { device, login: LOGIN });
  assert.equal((await call(state.env, 'POST', '/v1/badges', badge)).status, 200);
  await state.env.BUCKET.put(`packs/${sha}.zip`, new Uint8Array([80, 75]));
  assert.equal((await call(state.env, 'POST', '/v1/designs', await code('RYD', state.owner, { sha, login: LOGIN, approvedAt }))).status, 200);
  return (await verifyCode('RYB', badge, state.env)).id;
}
const listed = async state => (await (await call(state.env, 'GET', '/v1/list')).json()).designs;
const pulled = async state => (await (await call(state.env, 'POST', '/v1/cards/batch', JSON.stringify({ cards: { [state.id]: 0 } }), JSON_TYPE)).json()).designs;
const post = (state, value) => call(state.env, 'POST', '/v1/designs/retire', JSON.stringify(value), JSON_TYPE);
const status = async response => [response.status, (await response.json()).error];

test('a holder retires their approved design, everyone stops seeing it, and undo brings it back', async () => {
  const state = await setup();
  await held(state);
  assert.equal((await listed(state)).length, 1);
  assert.equal((await pulled(state)).length, 1);
  assert.deepEqual(await status(await post(state, await retire(state, state.device, SHA, false))), [200, undefined]);
  assert.deepEqual(await listed(state), []);
  assert.deepEqual(await pulled(state), []);
  // the approval stands: undoing the retirement puts the same design back on
  assert.deepEqual(await status(await post(state, await retire(state, state.device, SHA, true))), [200, undefined]);
  assert.equal((await listed(state)).length, 1);
  assert.equal((await pulled(state)).length, 1);
});

test('retiring is idempotent and a newer approval wears again by itself', async () => {
  const state = await setup();
  await held(state);
  const proof = await retire(state, state.device, SHA, false);
  assert.equal((await post(state, proof)).status, 200);
  assert.equal((await post(state, proof)).status, 200);
  assert.deepEqual(await listed(state), []);
  // the owner approves a newer generation of the same design: the retirement names the older one
  assert.equal((await call(state.env, 'POST', '/v1/designs', await code('RYD', state.owner, { sha: SHA, login: LOGIN, approvedAt: proof.at + 1 }))).status, 200);
  assert.equal((await listed(state)).length, 1);
});

test('only the badge of the login that holds the design retires it, and only that design', async () => {
  const state = await setup(), other = await keys();
  await held(state);
  // another holder's badge says nothing about this login's design, even signed well
  const stranger = await code('RYB', state.owner, { device: other, login: 'mallory' });
  assert.equal((await call(state.env, 'POST', '/v1/badges', stranger)).status, 200);
  const forged = { sha: SHA, at: now(), undo: false, badge: stranger, sig: base64(await sign(other, 'ryoku-design-retire-v1', concat(unhex(SHA), time(now()), new Uint8Array(1)))) };
  assert.deepEqual(await status(await post(state, forged)), [404, 'No such approved design']);
  // the holder's own badge, over a design nobody approved for them
  assert.deepEqual(await status(await post(state, await retire(state, state.device, 'cd'.repeat(32), false))), [404, 'No such approved design']);
  // a signature from another card domain is never a retirement
  const crossed = { ...await retire(state, state.device, SHA, false), sig: base64(await sign(state.device, 'ryoku-card-delete-v1', concat(unhex(SHA), time(now())))) };
  assert.deepEqual(await status(await post(state, crossed)), [400, 'Invalid design retirement signature']);
  // a stale moment, an unknown field and a dishonest hash are refused before anything is written
  assert.deepEqual(await status(await post(state, { ...await retire(state, state.device, SHA, false), at: now() - 3600 })), [400, 'Invalid design hash or timestamp']);
  assert.deepEqual(await status(await post(state, { ...await retire(state, state.device, SHA, false), extra: 1 })), [400, 'Invalid design retirement']);
  assert.deepEqual(await status(await post(state, { ...await retire(state, state.device, SHA, false), undo: 'yes' })), [400, 'Invalid design retirement']);
  assert.equal((await listed(state)).length, 1);
});

test('a revoked badge retires nothing, and a retired design leaves the card itself alone', async () => {
  const state = await setup();
  const badgeId = await held(state);
  assert.equal((await post(state, await retire(state, state.device, SHA, false))).status, 200);
  assert.equal((await call(state.env, 'POST', '/v1/revoke', await code('RYX', state.owner, { id: badgeId }))).status, 200);
  // the design stays retired, and the holder may put it back only with a badge that is active again
  assert.deepEqual(await status(await post(state, await retire(state, state.device, SHA, true))), [403, 'A card design needs an active team badge on this machine']);
  assert.deepEqual(await listed(state), []);
});
