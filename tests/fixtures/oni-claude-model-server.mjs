import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import {askCommand, askAnswer, askResult, checkAskPrompt} from './oni-ask-proof.mjs';
import './oni-shell-broker.mjs';

const dir = process.argv[2];
if (!dir) throw new Error('fixture directory required');
const guidance = 'This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at ';
const skillPath = path.join(dir, 'claude', 'skills', 'ryoku-oni', 'SKILL.md');
const connected = [
  ['cat "$CLAUDE_CONFIG_DIR/skills/ryoku-oni/SKILL.md"', s => s.includes('ryoku-oni context') && s.includes('ryoku-oni tool') && s.includes('apps close <name-or-desktop-id>')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context', s => s.includes('"classification_status":"not_requested"') && s.includes('"architecture":') && s.includes('"kernel":') && s.includes('"guidance":')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni classify', s => s.includes('"area":"applications"') && s.includes('"intent":"query"')],
  ['ryoku-oni tool apps find "Oni Fixture"', s => s.includes('oni-fixture.desktop') && s.includes('Oni Fixture App')],
  ['ryoku-oni tool apps open oni-fixture.desktop', s => s.includes('"launch_started":"oni-fixture.desktop"')],
  ['ryoku-oni tool browser open https://example.invalid/oni-proof', s => s.includes('"launch_started":"https://example.invalid/oni-proof"')],
];
const ask = [[askCommand, askResult]];
const disabled = [['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context 2>&1 || true', s => /disabled/i.test(s)]];
const state = new Map();
function fail(res, message) {
  fs.appendFileSync(path.join(dir, 'fixture-errors.log'), message + '\n');
  res.writeHead(400, {'content-type': 'application/json'});
  res.end(JSON.stringify({type: 'error', error: {type: 'invalid_request_error', message}}));
}
function text(value) {
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return value.map(text).join('\n');
  if (value && typeof value === 'object') return Object.values(value).map(text).join('\n');
  return '';
}
function event(res, type, value) {
  res.write(`event: ${type}\ndata: ${JSON.stringify({type, ...value})}\n\n`);
}
const server = http.createServer(async (req, res) => {
  if (req.method !== 'POST' || new URL(req.url, 'http://localhost').pathname !== '/v1/messages') return fail(res, `unexpected endpoint ${req.method} ${req.url}`);
  let body = '';
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 2_000_000) return fail(res, 'request too large');
  }
  try {
    const request = JSON.parse(body);
    const scenario = fs.readFileSync(path.join(dir, 'scenario'), 'utf8');
    if (!['connected', 'disabled', 'disconnected', 'ask'].includes(scenario) || !Array.isArray(request.messages)) return fail(res, 'invalid scenario or messages');
    const step = state.get(scenario) ?? 0;
    const steps = scenario === 'connected' ? connected : scenario === 'disabled' ? disabled : scenario === 'ask' ? ask : [];
    if (step === 0) {
      const initial = text([request.system, request.messages]);
      if (scenario === 'ask') {
        if (!checkAskPrompt(initial)) return fail(res, 'Oni omitted actual machine context or user request');
      } else if (scenario === 'connected') {
        if (!initial.includes(guidance) || !initial.includes(skillPath)) return fail(res, 'Claude did not receive the UserPromptSubmit guidance and skill path');
      } else if (initial.includes(guidance) || (scenario === 'disconnected' && initial.includes(skillPath))) {
        return fail(res, `${scenario} Claude received Oni hook guidance`);
      }
    } else {
      const results = request.messages.flatMap(m => Array.isArray(m.content) ? m.content.filter(c => c.type === 'tool_result') : []);
      const last = results.at(-1);
      if (!last || last.tool_use_id !== `call_${scenario}_${step - 1}` || !steps[step - 1][1](text(last.content))) return fail(res, `unexpected ${scenario} tool result at step ${step}: ${text(last?.content).slice(0, 1000)}`);
    }
    let content, reason;
    if (step < steps.length) {
      const tool = request.tools?.find(t => t.name === 'Bash');
      if (!tool || !tool.input_schema?.properties?.command) return fail(res, 'Claude did not expose its Bash tool');
      content = {type: 'tool_use', id: `call_${scenario}_${step}`, name: tool.name, input: {command: steps[step][0]}};
      reason = 'tool_use';
      state.set(scenario, step + 1);
    } else {
      fs.writeFileSync(path.join(dir, `${scenario}.ok`), 'observed\n');
      content = {type: 'text', text: scenario === 'ask' ? askAnswer : 'Fixture observations received.'};
      reason = 'end_turn';
    }
    const message = {id: `msg_${scenario}_${step}`, type: 'message', role: 'assistant', model: request.model, content: [content], stop_reason: reason, stop_sequence: null, usage: {input_tokens: 10, output_tokens: 10}};
    if (!request.stream) {
      res.writeHead(200, {'content-type': 'application/json'});
      return res.end(JSON.stringify(message));
    }
    res.writeHead(200, {'content-type': 'text/event-stream', 'cache-control': 'no-cache'});
    event(res, 'message_start', {message: {...message, content: [], stop_reason: null, usage: {input_tokens: 10, output_tokens: 0}}});
    if (content.type === 'tool_use') {
      event(res, 'content_block_start', {index: 0, content_block: {...content, input: {}}});
      event(res, 'content_block_delta', {index: 0, delta: {type: 'input_json_delta', partial_json: JSON.stringify(content.input)}});
    } else {
      event(res, 'content_block_start', {index: 0, content_block: {type: 'text', text: ''}});
      event(res, 'content_block_delta', {index: 0, delta: {type: 'text_delta', text: content.text}});
    }
    event(res, 'content_block_stop', {index: 0});
    event(res, 'message_delta', {delta: {stop_reason: reason, stop_sequence: null}, usage: {output_tokens: 10}});
    event(res, 'message_stop', {});
    res.end();
  } catch (error) {
    if (!res.headersSent) fail(res, String(error));
    else res.destroy();
  }
});
server.listen(0, '127.0.0.1', () => fs.writeFileSync(path.join(dir, 'port'), String(server.address().port)));
