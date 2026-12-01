import test from 'node:test';
import assert from 'node:assert/strict';
import worker from '../src/index.js';
import { base64, digest } from '../src/codec.js';
import { code, deleteRequest, deviceRecord, eraseRequest, jpeg, setup } from './helpers.js';

const JSON_TYPE = { 'Content-Type': 'application/json' };
function send(env, origin, method, path, body, headers = {}) {
  const bytes = body === undefined ? undefined : new TextEncoder().encode(body);
  return worker.fetch(new Request(`${origin}${path}`, { method, ...(bytes ? { body: bytes } : {}), headers: { ...(bytes ? { 'Content-Type': 'text/plain', 'Content-Length': String(bytes.length) } : {}), ...headers } }), env);
}
const CARDS = 'https://cards.ryoku.dev', TEAM = 'https://team.ryoku.dev';
async function shareCard(state, origin = CARDS, fields = {}) {
  const value = await deviceRecord(state.device, fields);
  assert.equal((await send(state.env, origin, 'PUT', `/v1/cards/${state.id}`, JSON.stringify({ record: value }), JSON_TYPE)).status, 200);
  return value;
}

test('badge routes are not served on the cards host', async () => {
  const state = await setup(), badge = await code('RYB', state.owner, { device: state.device });
  const sha = 'ab'.repeat(32);
  await state.env.BUCKET.put(`packs/${sha}.zip`, new Uint8Array([80, 75]));
  assert.equal((await send(state.env, CARDS, 'GET', '/v1/list')).status, 404);
  assert.equal((await send(state.env, CARDS, 'POST', '/v1/badges', badge)).status, 404);
  assert.equal(state.env.BUCKET.data.has(`badges/${(await (await send(state.env, TEAM, 'POST', '/v1/badges', badge)).json()).id}.txt`), true);
  assert.equal((await send(state.env, CARDS, 'GET', `/v1/packs/${sha}.zip`)).status, 404);
  assert.equal((await send(state.env, TEAM, 'GET', `/v1/packs/${sha}.zip`)).status, 200);
  assert.equal((await send(state.env, TEAM, 'GET', '/v1/list')).status, 200);
});

test('the team host keeps the legacy live-card routes released clients use', async () => {
  const state = await setup(), image = jpeg(30, 40), sha = await digest(image);
  const value = await deviceRecord(state.device, { picture: sha });
  assert.equal((await send(state.env, TEAM, 'PUT', `/v1/cards/${state.id}`, JSON.stringify({ record: value, picture: base64(image) }), JSON_TYPE)).status, 200);
  assert.deepEqual(await (await send(state.env, TEAM, 'GET', `/v1/cards/${state.id}`)).json(), value);
  assert.deepEqual(new Uint8Array(await (await send(state.env, TEAM, 'GET', `/v1/cards/${state.id}/${sha}.jpg`)).arrayBuffer()), image);
  assert.deepEqual((await (await send(state.env, TEAM, 'POST', '/v1/cards/batch', JSON.stringify({ cards: { [state.id]: 0 } }), JSON_TYPE)).json()).records, [value]);
  // the same record is the one cards.ryoku.dev serves
  assert.deepEqual(await (await send(state.env, CARDS, 'GET', `/v1/cards/${state.id}`)).json(), value);
  assert.equal((await send(state.env, TEAM, 'DELETE', `/v1/cards/${state.id}`, JSON.stringify(await deleteRequest(state.device, state.id)), JSON_TYPE)).status, 200);
  assert.equal(state.env.BUCKET.data.has(`cards/${state.id}.json`), false);
});

test('card routes newer than the legacy set are not served on the team host', async () => {
  const state = await setup(), value = await shareCard(state);
  assert.equal((await send(state.env, TEAM, 'POST', `/v1/cards/${state.id}/erase`, JSON.stringify(await eraseRequest(state.device, state.id)), JSON_TYPE)).status, 404);
  assert.deepEqual(await (await send(state.env, CARDS, 'GET', `/v1/cards/${state.id}`)).json(), value);
  assert.equal((await send(state.env, TEAM, 'GET', `/v1/cards/${state.id}/${'cd'.repeat(32)}.png`)).status, 404);
  // without the host rule these reach the inspection queue, which this env lacks, and answer 503
  for (const [method, path] of [['POST', '/v1/submissions'], ['GET', `/v1/published-designs/${'ef'.repeat(16)}`], ['POST', '/v1/card-reports'], ['GET', '/v1/card-safety'], ['GET', '/v1/review/submissions'], ['POST', '/v1/design-revocations'], ['POST', '/internal/inspection/claim']]) {
    assert.equal((await send(state.env, TEAM, method, path, method === 'POST' ? '{}' : undefined, method === 'POST' ? JSON_TYPE : {})).status, 404, path);
    assert.equal((await send(state.env, CARDS, method, path, method === 'POST' ? '{}' : undefined, method === 'POST' ? JSON_TYPE : {})).status, 503, path);
  }
});

test('loopback hosts serve both route sets and unknown hosts serve neither', async () => {
  const state = await setup(), first = (await deviceRecord(state.device)).updated;
  for (const [step, origin] of ['https://127.0.0.1:8787', 'https://localhost:8787', 'https://[::1]:8787'].entries()) {
    await shareCard(state, origin, { updated: first + step });
    assert.equal((await send(state.env, origin, 'GET', '/v1/list')).status, 200);
    assert.equal((await send(state.env, origin, 'GET', `/v1/cards/${state.id}`)).status, 200);
  }
  for (const origin of ['https://ryoku.dev', 'https://cards.ryoku.dev.example', 'https://team.ryoku.dev.example']) {
    assert.equal((await send(state.env, origin, 'GET', '/v1/list')).status, 404);
    assert.equal((await send(state.env, origin, 'GET', `/v1/cards/${state.id}`)).status, 404);
  }
});

test('a cards host batch pull carries the verified badges published on the team host', async () => {
  const state = await setup(), badge = await code('RYB', state.owner, { device: state.device });
  assert.equal((await send(state.env, TEAM, 'POST', '/v1/badges', badge)).status, 200);
  const value = await shareCard(state);
  const pulled = await (await send(state.env, CARDS, 'POST', '/v1/cards/batch', JSON.stringify({ cards: { [state.id]: 0 } }), JSON_TYPE)).json();
  assert.deepEqual(pulled.records, [value]);
  assert.deepEqual(pulled.badges, [badge]);
});
