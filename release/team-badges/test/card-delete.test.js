import test from 'node:test';
import assert from 'node:assert/strict';
import { InspectionQueue } from '../src/inspection-queue.js';
import { base64, cardId } from '../src/codec.js';
import { call, deviceRecord, keys, setup } from './helpers.js';

const TOKEN = 'a'.repeat(40), AUDIENCE = 'ryoku-card-gate-v1';
class Storage {
  data = new Map();
  async get(key) { return structuredClone(this.data.get(key)); }
  async put(key, value) { this.data.set(key, structuredClone(value)); }
  async delete(key) { return this.data.delete(key); }
  async transaction(callback) {
    const saved = structuredClone(this.data);
    try { return await callback(this); } catch (error) { this.data = saved; throw error; }
  }
}
async function fixture(state) {
  Object.assign(state.env, { CARD_GATE_TOKEN: TOKEN, CARD_GATE_AUDIENCE: AUDIENCE });
  const queue = new InspectionQueue({ storage: new Storage() }, state.env);
  const send = async (value, token = TOKEN, audience = AUDIENCE) => queue.fetch(new Request('https://cards.ryoku.dev/internal/inspection/cards/delete', {
    method: 'POST', body: new TextEncoder().encode(JSON.stringify(value)),
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json', 'Content-Length': String(JSON.stringify(value).length), ...(audience ? { 'X-Ryoku-Audience': audience } : {}) },
  }));
  return { queue, send };
}

test('the card service erases a card whose device key it names, and binders are told', async () => {
  const state = await setup(), { send } = await fixture(state);
  const stored = await deviceRecord(state.device);
  assert.equal((await call(state.env, 'PUT', `/v1/cards/${state.id}`, JSON.stringify({ record: stored }), { 'Content-Type': 'application/json' })).status, 200);
  const response = await send({ cardId: state.id, publicKey: base64(state.device.raw) });
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { cardId: state.id, erased: true });
  // the record is a bare tombstone that keeps no card data
  const tombstone = JSON.parse(new TextDecoder().decode(state.env.BUCKET.data.get(`cards/${state.id}.json`)));
  assert.deepEqual(Object.keys(tombstone).sort(), ['at', 'deleted', 'erased', 'id', 'updated']);
  assert.equal(tombstone.erased, true);
  assert.equal([...state.env.BUCKET.data.keys()].some(key => key.endsWith('.jpg')), false);
  const pull = await (await call(state.env, 'POST', '/v1/cards/batch', JSON.stringify({ cards: { [state.id]: 0 } }), { 'Content-Type': 'application/json' })).json();
  assert.deepEqual(pull.erased, [state.id]);
  assert.deepEqual(pull.records, []);
  // a second delete answers the same way
  assert.equal((await send({ cardId: state.id, publicKey: base64(state.device.raw) })).status, 200);
});

test('a delete names its own card: another key, a wrong id, no credential or a wrong audience all fail', async () => {
  const state = await setup(), stranger = await keys(), { send } = await fixture(state);
  const stored = await deviceRecord(state.device);
  assert.equal((await call(state.env, 'PUT', `/v1/cards/${state.id}`, JSON.stringify({ record: stored }), { 'Content-Type': 'application/json' })).status, 200);
  const other = await cardId(stranger.raw);
  assert.equal((await send({ cardId: other, publicKey: base64(state.device.raw) })).status, 403);
  assert.equal((await send({ cardId: state.id, publicKey: base64(stranger.raw) })).status, 403);
  assert.equal((await send({ cardId: state.id })).status, 400);
  assert.equal((await send({ cardId: state.id, publicKey: 'nope' })).status, 403);
  assert.equal((await send({ cardId: state.id, publicKey: '!!!!' })).status, 400);
  assert.equal((await send({ cardId: state.id, publicKey: base64(state.device.raw) }, 'b'.repeat(40))).status, 401);
  assert.equal((await send({ cardId: state.id, publicKey: base64(state.device.raw) }, TOKEN, 'other')).status, 403);
  const kept = JSON.parse(new TextDecoder().decode(state.env.BUCKET.data.get(`cards/${state.id}.json`)));
  assert.equal(kept.v, stored.v, 'the card is untouched');
});
