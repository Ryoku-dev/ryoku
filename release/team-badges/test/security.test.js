import test from 'node:test';
import assert from 'node:assert/strict';
import { verifyCode } from '../src/codec.js';
import { call, code, setup } from './helpers.js';

async function publish(state, fields = {}) {
  const text = await code('RYB', state.owner, { device: state.device, ...fields });
  const response = await call(state.env, 'POST', '/v1/badges', text);
  assert.equal(response.status, 200);
  return { text, ...await response.json() };
}

test('eight active badges per case-insensitive login is a race-safe limit; revocation frees a slot', async () => {
  const state = await setup(), badges = [];
  for (let day = 1; day <= 7; day++) badges.push(await publish(state, { day }));
  const candidates = await Promise.all([8, 9, 10].map(day => code('RYB', state.owner, { device: state.device, day, login: 'Neur0map' })));
  const responses = await Promise.all(candidates.map(text => call(state.env, 'POST', '/v1/badges', text)));
  assert.deepEqual(responses.map(response => response.status).sort(), [200, 409, 409]);
  assert.equal((await call(state.env, 'POST', '/v1/badges', badges[0].text)).status, 200);
  const list = await (await call(state.env, 'GET', '/v1/list')).json();
  assert.equal(list.badges.length, 8);
  const revocation = await code('RYX', state.owner, { id: badges[0].id });
  assert.equal((await call(state.env, 'POST', '/v1/revoke', revocation)).status, 200);
  const replacement = await code('RYB', state.owner, { device: state.device, day: 11 });
  assert.equal((await call(state.env, 'POST', '/v1/badges', replacement)).status, 200);
  const refreshed = await (await call(state.env, 'GET', '/v1/list')).json();
  const revoked = new Set(await Promise.all(refreshed.revoked.map(async text => (await verifyCode('RYX', text, state.env)).id)));
  const active = await Promise.all(refreshed.badges.map(text => verifyCode('RYB', text, state.env)));
  assert.equal(active.filter(badge => !revoked.has(badge.id)).length, 8);
});
