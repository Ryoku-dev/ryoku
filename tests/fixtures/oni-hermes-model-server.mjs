import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import {askCommand, askAnswer, askResult, checkAskPrompt} from './oni-ask-proof.mjs';
import './oni-shell-broker.mjs';

const dir = process.argv[2];
if (!dir) throw new Error('fixture directory required');
const guidance = 'For Ryoku desktop, system, browser or application requests, load the ryoku-oni:ryoku-oni skill with skill_view';
const connected = [
  {name: 'skill_view', args: {name: 'ryoku-oni:ryoku-oni'}, accepts: s => s.includes('ryoku-oni context') && s.includes('ryoku-oni tool') && s.includes('apps close <name-or-desktop-id>')},
  {name: 'terminal', args: {command: `printf '%s\\n' '{"text":"Inspect fixture applications"}' | ryoku-oni context`}, accepts: s => s.includes('"classification_status":"not_requested"') && s.includes('"architecture":') && s.includes('"kernel":') && s.includes('"guidance":')},
  {name: 'terminal', args: {command: `printf '%s\\n' '{"text":"Inspect fixture applications"}' | ryoku-oni classify`}, accepts: s => s.includes('"area":"applications"') && s.includes('"intent":"query"')},
  {name: 'terminal', args: {command: 'ryoku-oni tool apps find "Oni Fixture"'}, accepts: s => s.includes('oni-fixture.desktop') && s.includes('Oni Fixture App')},
  {name: 'terminal', args: {command: 'ryoku-oni tool apps open oni-fixture.desktop'}, accepts: s => s.includes('oni-fixture.desktop') && s.includes('launch_started')},
];
const ask = [{name: 'terminal', args: {command: askCommand}, accepts: askResult}];
const disabled = [
  {name: 'terminal', args: {command: `printf '%s\\n' '{"text":"Inspect fixture applications"}' | ryoku-oni context 2>&1 || true`}, accepts: s => /disabled/i.test(s)},
];
const state = new Map();
function text(value) {
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return value.map(text).join('\n');
  if (value && typeof value === 'object') return Object.values(value).map(text).join('\n');
  return '';
}
function fail(res, message) {
  fs.appendFileSync(path.join(dir, 'fixture-errors.log'), `${message}\n`);
  res.writeHead(400, {'content-type': 'application/json'});
  res.end(JSON.stringify({error: {message, type: 'fixture_error'}}));
}
const server = http.createServer(async (req, res) => {
  if (req.method === 'GET' && req.url === '/v1/models') {
    res.writeHead(200, {'content-type': 'application/json'});
    return res.end(JSON.stringify({object: 'list', data: [{id: 'fixture', object: 'model', created: 1, owned_by: 'fixture'}]}));
  }
  // Hermes probes other local-server APIs when identifying a custom endpoint.
  // They are absent here; a 404 is not a fixture protocol failure.
  if (req.method === 'GET' && ['/api/v1/models', '/api/tags', '/v1/props', '/props', '/version'].includes(req.url)) {
    res.writeHead(404, {'content-type': 'application/json'});
    return res.end(JSON.stringify({error: {message: 'not found'}}));
  }
  if (req.method !== 'POST' || req.url !== '/v1/chat/completions') return fail(res, `unexpected endpoint ${req.method} ${req.url}`);
  let body = '';
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 2_000_000) return fail(res, 'request too large');
  }
  try {
    const request = JSON.parse(body);
    const scenario = fs.readFileSync(path.join(dir, 'scenario'), 'utf8');
    if (!['connected', 'disabled', 'disconnected', 'ask'].includes(scenario)) return fail(res, 'unknown scenario');
    if (!Array.isArray(request.messages)) return fail(res, 'missing chat messages');
    const system = text(request.messages.find(m => m.role === 'system')?.content);
    if (!request.tools?.length && system.startsWith('You name chat sessions.')) {
      res.writeHead(200, {'content-type': 'application/json'});
      return res.end(JSON.stringify({
        id: 'chatcmpl-title', object: 'chat.completion', created: 1, model: 'fixture',
        choices: [{index: 0, message: {role: 'assistant', content: 'Find Oni fixture app'}, finish_reason: 'stop'}],
        usage: {prompt_tokens: 1, completion_tokens: 1, total_tokens: 2},
      }));
    }
    const step = state.get(scenario) ?? 0;
    const steps = scenario === 'connected' ? connected : scenario === 'disabled' ? disabled : scenario === 'ask' ? ask : [];
    if (step === 0) {
      // Only user-turn text proves hook injection; a skill index or tool schema is not evidence.
      const user = request.messages.filter(m => m.role === 'user').map(m => text(m.content)).join('\n');
      if (scenario === 'ask' && !checkAskPrompt(user)) return fail(res, 'Oni omitted actual machine context or user request');
      if (scenario === 'connected' && !user.includes(guidance)) return fail(res, 'Hermes did not inject connected plugin guidance into the user turn (pre_llm_call hook unsupported or not loaded)');
      if (scenario !== 'connected' && scenario !== 'ask' && user.includes(guidance)) return fail(res, `${scenario} Hermes received Oni hook guidance`);
    } else {
      const result = request.messages.filter(m => m.role === 'tool' && m.tool_call_id === `call_${scenario}_${step - 1}`).at(-1);
      let content = text(result?.content);
      try {
        const parsed = JSON.parse(content);
        if (typeof parsed.exit_code === 'number' && parsed.exit_code !== 0) return fail(res, `terminal exited ${parsed.exit_code}: ${content.slice(0, 1000)}`);
        if (typeof parsed.output === 'string') content = parsed.output;
      } catch {}
      if (!result || !steps[step - 1].accepts(content)) {
        const toolIDs = request.messages.filter(m => m.role === 'tool').map(m => String(m.tool_call_id));
        return fail(res, `unexpected ${scenario} tool result at step ${step}: ${content.slice(0, 1000)}; tool IDs=${toolIDs.join(',')}; roles=${request.messages.map(m => m.role).join(',')}; tools=${request.tools?.length ?? 0}; stream=${request.stream}; system=${text(request.messages.find(m => m.role === 'system')?.content).slice(0, 250)}`);
      }
    }
    let message, finish;
    if (step < steps.length) {
      const action = steps[step];
      if (!request.tools?.some(t => t.type === 'function' && t.function?.name === action.name)) return fail(res, `Hermes did not expose ${action.name}`);
      message = {role: 'assistant', content: null, tool_calls: [{id: `call_${scenario}_${step}`, type: 'function', function: {name: action.name, arguments: JSON.stringify(action.args)}}]};
      finish = 'tool_calls';
      state.set(scenario, step + 1);
    } else {
      fs.writeFileSync(path.join(dir, `${scenario}.ok`), 'observed\n');
      message = {role: 'assistant', content: scenario === 'ask' ? askAnswer : 'Fixture observations received.'};
      finish = 'stop';
    }
    const base = {id: `chatcmpl_${scenario}_${step}`, created: 1, model: 'fixture'};
    if (!request.stream) {
      res.writeHead(200, {'content-type': 'application/json'});
      return res.end(JSON.stringify({...base, object: 'chat.completion', choices: [{index: 0, message, finish_reason: finish}], usage: {prompt_tokens: 1, completion_tokens: 1, total_tokens: 2}}));
    }
    res.writeHead(200, {'content-type': 'text/event-stream', 'cache-control': 'no-cache'});
    const delta = message.tool_calls ? {role: 'assistant', tool_calls: message.tool_calls.map(call => ({index: 0, ...call}))} : {role: 'assistant', content: message.content};
    res.write(`data: ${JSON.stringify({...base, object: 'chat.completion.chunk', choices: [{index: 0, delta, finish_reason: null}]})}\n\n`);
    res.write(`data: ${JSON.stringify({...base, object: 'chat.completion.chunk', choices: [{index: 0, delta: {}, finish_reason: finish}]})}\n\n`);
    res.end('data: [DONE]\n\n');
  } catch (error) {
    if (!res.headersSent) fail(res, String(error));
    else res.destroy();
  }
});
server.listen(0, '127.0.0.1', () => fs.writeFileSync(path.join(dir, 'port'), String(server.address().port)));
