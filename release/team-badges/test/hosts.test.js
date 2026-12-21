import test from 'node:test';
import assert from 'node:assert/strict';
import worker from '../src/index.js';
import { code, setup } from './helpers.js';

function send(env, origin, method, path, body) {
  const bytes = body === undefined ? undefined : new TextEncoder().encode(body);
  return worker.fetch(new Request(`${origin}${path}`, { method, ...(bytes ? { body: bytes, headers: { 'Content-Type': 'text/plain', 'Content-Length': String(bytes.length) } } : {}) }), env);
}

test('team.ryoku.dev serves the badge routes and cards.ryoku.dev serves nothing', async () => {
  const state = await setup(), badge = await code('RYB', state.owner, { device: state.device });
  assert.equal((await send(state.env, 'https://team.ryoku.dev', 'POST', '/v1/badges', badge)).status, 200);
  assert.equal((await send(state.env, 'https://team.ryoku.dev', 'GET', '/v1/list')).status, 200);
  for (const [method, path, body] of [['GET', '/v1/list'], ['POST', '/v1/badges', badge], ['POST', '/v1/revoke', badge], ['GET', `/v1/cards/${'ab'.repeat(8)}`], ['POST', '/v1/cards/batch', '{}'], ['POST', '/v1/submissions', '{}']]) {
    assert.equal((await send(state.env, 'https://cards.ryoku.dev', method, path, body)).status, 404, `${method} ${path}`);
  }
});

test('loopback hosts serve the badge list and unknown hosts serve nothing', async () => {
  const state = await setup();
  for (const origin of ['https://127.0.0.1:8787', 'https://localhost:8787', 'https://[::1]:8787']) assert.equal((await send(state.env, origin, 'GET', '/v1/list')).status, 200);
  for (const origin of ['https://ryoku.dev', 'https://cards.ryoku.dev.example', 'https://team.ryoku.dev.example']) assert.equal((await send(state.env, origin, 'GET', '/v1/list')).status, 404);
});
