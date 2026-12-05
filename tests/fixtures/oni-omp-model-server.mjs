import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import {askCommand, askAnswer, askResult, checkAskPrompt} from './oni-ask-proof.mjs';
import './oni-shell-broker.mjs';

const dir = process.argv[2];
if (!dir) throw new Error('fixture directory required');
const hook = 'For Ryoku desktop, system, browser or application requests, use the ryoku-oni skill';
const skillDescription = 'Use for Ryoku desktop, system, browser and application questions or actions with Oni.';
const commands = [
  ['cat "$PI_CODING_AGENT_DIR/skills/ryoku-oni/SKILL.md"', text => text.includes('ryoku-oni context') && text.includes('ryoku-oni tool') && text.includes('apps close <name-or-desktop-id>')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context', text => text.includes('"classification_status":"not_requested"') && text.includes('"architecture":') && text.includes('"kernel":') && text.includes('"guidance":')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni classify', text => text.includes('"area":"applications"') && text.includes('"intent":"query"')],
  ['ryoku-oni tool apps find "Oni Fixture"', text => text.includes('oni-fixture.desktop') && text.includes('Oni Fixture App')],
  ['ryoku-oni tool apps open oni-fixture.desktop', text => text.includes('"launch_started":"oni-fixture.desktop"')],
  ['ryoku-oni tool browser open https://example.invalid/oni-proof', text => text.includes('"launch_started":"https://example.invalid/oni-proof"')],
  ['ryoku-oni tool system memory', text => text.includes('"total_bytes":8388608000') && text.includes('"available_bytes":4194304000')],
];
const ask = [[askCommand, askResult]];
const disabled = [['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context', text => /disabled/i.test(text)]];
const state = new Map();
function error(res, message) {
  fs.appendFileSync(path.join(dir, 'fixture-errors.log'), message + '\n');
  res.writeHead(400, {'content-type': 'application/json'});
  res.end(JSON.stringify({error: {message}}));
}
function textOf(value) {
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return value.map(textOf).join('\n');
  if (value && typeof value === 'object') return typeof value.text === 'string' ? value.text : Object.values(value).map(textOf).join('\n');
  return '';
}
const server = http.createServer(async (req, res) => {
  if (req.method === 'GET' && req.url === '/v1/models') {
    res.writeHead(200, {'content-type': 'application/json'});
    res.end(JSON.stringify({object: 'list', data: [{id: 'fixture', object: 'model', owned_by: 'oni-proof'}]}));
    return;
  }
  if (req.method === 'GET' && ['/', '/.well-known/serviceinfo', '/live', '/v1/cluster/auth', '/v1/system/info', '/version'].includes(req.url)) {
    res.writeHead(404);
    res.end();
    return;
  }
  if (req.method !== 'POST' || req.url !== '/v1/chat/completions') return error(res, `unexpected endpoint: ${req.method} ${req.url}`);
  let body = '';
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 2_000_000) return error(res, 'request too large');
  }
  try {
    const request = JSON.parse(body);
    const scenario = fs.readFileSync(path.join(dir, 'scenario'), 'utf8');
    if (!['connected', 'disabled', 'disconnected', 'ask'].includes(scenario)) return error(res, 'unknown scenario');
    const messages = request.messages;
    if (!Array.isArray(messages)) return error(res, 'missing messages');
    const initial = textOf(messages);
    if (scenario === 'ask') {
      if ((state.get(scenario) ?? 0) === 0 && !checkAskPrompt(initial)) return error(res, 'Oni omitted actual machine context or user request');
    } else if (scenario === 'disconnected') {
      if (initial.includes(hook) || initial.includes(skillDescription)) return error(res, 'disconnected harness retained Oni integration');
    } else if (scenario === 'disabled') {
      if (initial.includes(hook)) return error(res, 'disabled harness received Oni hook guidance');
    } else if (!initial.includes(hook) || !initial.includes(skillDescription)) {
      return error(res, 'connected harness did not supply Oni hook and skill discovery');
    }
    const steps = scenario === 'connected' ? commands : scenario === 'disabled' ? disabled : scenario === 'ask' ? ask : [];
    const step = state.get(scenario) ?? 0;
    if (step > 0) {
      const results = messages.filter(m => m.role === 'tool');
      if (results.length !== step || !steps[step - 1][1](textOf(results.at(-1).content))) {
        return error(res, `unexpected ${scenario} tool result at step ${step}`);
      }
    }
    let delta, finish;
    if (step < steps.length) {
      const tool = request.tools?.find(t => t.type === 'function' && t.function?.name === 'bash');
      if (!tool) return error(res, 'omp did not expose its real bash tool');
      delta = {tool_calls: [{index: 0, id: `call_${scenario}_${step}`, type: 'function', function: {name: 'bash', arguments: JSON.stringify({command: steps[step][0]})}}]};
      finish = 'tool_calls';
      state.set(scenario, step + 1);
    } else {
      fs.writeFileSync(path.join(dir, `${scenario}.ok`), 'observed\n');
      delta = {content: scenario === 'ask' ? askAnswer : 'Fixture observations received.'};
      finish = 'stop';
    }
    const chunk = d => ({id: 'chatcmpl-oni-omp-proof', object: 'chat.completion.chunk', created: 1, model: 'fixture', choices: [{index: 0, delta: d, finish_reason: null}]});
    res.writeHead(200, {'content-type': 'text/event-stream', 'cache-control': 'no-cache'});
    res.write(`data: ${JSON.stringify(chunk({role: 'assistant'}))}\n\n`);
    res.write(`data: ${JSON.stringify(chunk(delta))}\n\n`);
    const final = chunk({});
    final.choices[0].finish_reason = finish;
    res.write(`data: ${JSON.stringify(final)}\n\n`);
    res.end('data: [DONE]\n\n');
  } catch (e) {
    if (!res.headersSent) error(res, String(e));
    else res.destroy();
  }
});
server.listen(0, '127.0.0.1', () => fs.writeFileSync(path.join(dir, 'port'), String(server.address().port)));
