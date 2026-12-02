import test from 'node:test';
import assert from 'node:assert/strict';
import worker from '../src/index.js';
import { base64, verifyCode } from '../src/codec.js';
import { call, code, keys, setup } from './helpers.js';

const PATH = '/internal/badges/holder';
const TOKEN = 'a'.repeat(40), AUDIENCE = 'ryoku-card-gate-v1';
const BRIDGE = { Authorization: `Bearer ${TOKEN}`, 'X-Ryoku-Audience': AUDIENCE };
async function bridged() {
  const state = await setup();
  Object.assign(state.env, { CARD_GATE_TOKEN: TOKEN, CARD_GATE_AUDIENCE: AUDIENCE, INSPECTOR_WORKER_TOKEN: 'w'.repeat(40) });
  return state;
}
function ask(env, body, headers = BRIDGE, origin = 'https://cards.ryoku.dev') {
  const bytes = new TextEncoder().encode(typeof body === 'string' ? body : JSON.stringify(body));
  return worker.fetch(new Request(`${origin}${PATH}`, { method: 'POST', body: bytes, headers: { 'Content-Type': 'application/json', 'Content-Length': String(bytes.length), ...headers } }), env);
}
async function publish(state, fields) {
  const badge = await code('RYB', state.owner, fields);
  assert.equal((await call(state.env, 'POST', '/v1/badges', badge)).status, 200);
  return (await verifyCode('RYB', badge, state.env)).id;
}

test('a published active badge names its device, its role and its login', async () => {
  const state = await bridged();
  await publish(state, { device: state.device, role: 1, login: 'tester-one' });
  const response = await ask(state.env, { device: base64(state.device.raw) });
  assert.equal(response.status, 200);
  assert.equal(response.headers.get('Cache-Control'), 'no-store');
  assert.deepEqual(await response.json(), { active: true, role: 'tester', login: 'tester-one' });
  // a device no badge names is not a holder
  assert.deepEqual(await (await ask(state.env, { device: base64((await keys()).raw) })).json(), { active: false });
});

test('a revoked badge stops answering at once', async () => {
  const state = await bridged(), id = await publish(state, { device: state.device, role: 5 });
  assert.deepEqual(await (await ask(state.env, { device: base64(state.device.raw) })).json(), { active: true, role: 'founder', login: 'neur0map' });
  assert.equal((await call(state.env, 'POST', '/v1/revoke', await code('RYX', state.owner, { id }))).status, 200);
  assert.deepEqual(await (await ask(state.env, { device: base64(state.device.raw) })).json(), { active: false });
});

test('the lookup needs the Accounts bridge token and audience', async () => {
  const state = await bridged();
  await publish(state, { device: state.device });
  const body = { device: base64(state.device.raw) };
  for (const headers of [{}, { 'X-Ryoku-Audience': AUDIENCE }, { Authorization: `Bearer ${TOKEN}` }, { ...BRIDGE, Authorization: `Bearer ${'b'.repeat(40)}` }, { ...BRIDGE, Authorization: `Bearer ${TOKEN}x` }, { ...BRIDGE, 'X-Ryoku-Audience': 'ryoku-card-gate-v2' }, { ...BRIDGE, Authorization: `Bearer ${'w'.repeat(40)}` }]) {
    const response = await ask(state.env, body, headers);
    assert.equal(response.status, 401, JSON.stringify(headers));
    assert.equal(JSON.stringify(await response.json()).includes('neur0map'), false);
  }
  // without the bridge configured nobody is answered
  delete state.env.CARD_GATE_AUDIENCE;
  assert.equal((await ask(state.env, body)).status, 503);
});

test('the lookup is served on the cards host and loopback, never on the team host', async () => {
  const state = await bridged();
  await publish(state, { device: state.device });
  const body = { device: base64(state.device.raw) };
  assert.equal((await ask(state.env, body, BRIDGE, 'https://team.ryoku.dev')).status, 404);
  assert.equal((await ask(state.env, body, BRIDGE, 'https://ryoku.dev')).status, 404);
  for (const origin of ['https://127.0.0.1:8787', 'https://localhost:8787']) {
    assert.deepEqual(await (await ask(state.env, body, BRIDGE, origin)).json(), { active: true, role: 'core', login: 'neur0map' });
  }
});

test('the lookup takes exactly one standard base64 32-byte device key', async () => {
  const state = await bridged(), device = base64(state.device.raw);
  const short = base64(state.device.raw.slice(0, 31));
  const url = device.replaceAll('+', '-').replaceAll('/', '_');
  for (const body of [{}, { device, extra: 1 }, { key: device }, { device: state.device.raw.length }, { device: short }, { device: device.replace(/=+$/, '') }, { device: `${device} ` }, ...(url === device ? [] : [{ device: url }]), [device], 'null', 'not json']) {
    const response = await ask(state.env, body);
    assert.equal(response.status, 400, JSON.stringify(body));
  }
});
