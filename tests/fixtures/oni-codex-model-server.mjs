import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import {askCommand, askAnswer, askResult, checkAskPrompt} from './oni-ask-proof.mjs';
import './oni-shell-broker.mjs';

const dir = process.argv[2];
if (!dir) throw new Error('fixture directory required');
const guidance = 'This is Ryoku Linux. For desktop and system requests, use the Ryoku Oni skill at ';
const skillPath = path.join(dir, 'codex', 'ryoku-oni', 'skill', 'SKILL.md');
const connected = [
  ['cat "$CODEX_HOME/ryoku-oni/skill/SKILL.md"', s => s.includes('ryoku-oni context') && s.includes('ryoku-oni tool') && s.includes('apps close <name-or-desktop-id>')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context', s => s.includes('"classification_status":"not_requested"') && s.includes('"architecture":') && s.includes('"kernel":') && s.includes('"guidance":')],
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni classify', s => s.includes('"area":"applications"') && s.includes('"intent":"query"')],
  ['ryoku-oni tool apps find "Oni Fixture"', s => s.includes('oni-fixture.desktop') && s.includes('Oni Fixture App')],
  ['ryoku-oni tool apps open oni-fixture.desktop', s => s.includes('"launch_started":"oni-fixture.desktop"')],
];
const ask = [[askCommand, askResult]];
const disabled = [
  ['printf \'%s\\n\' \'{"text":"Inspect fixture applications"}\' | ryoku-oni context 2>&1 || true', s => /disabled/i.test(s)],
];
const state = new Map();
function fail(res, message) {
  fs.appendFileSync(path.join(dir, 'fixture-errors.log'), message + '\n');
  res.writeHead(400, {'content-type': 'application/json'});
  res.end(JSON.stringify({error: {message}}));
}
function text(value) {
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return value.map(text).join('\n');
  if (value && typeof value === 'object') return Object.values(value).map(text).join('\n');
  return '';
}
function event(res, type, fields) {
  res.write(`event: ${type}\ndata: ${JSON.stringify({type, ...fields})}\n\n`);
}
const server = http.createServer(async (req, res) => {
  if (req.method !== 'POST' || req.url !== '/v1/responses') return fail(res, 'unexpected endpoint');
  let body = '';
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 2_000_000) return fail(res, 'request too large');
  }
  try {
    const request = JSON.parse(body);
    const scenario = fs.readFileSync(path.join(dir, 'scenario'), 'utf8');
    if (!['connected', 'disabled', 'disconnected', 'ask'].includes(scenario)) return fail(res, 'unknown scenario');
    if (!Array.isArray(request.input)) return fail(res, 'missing Responses input');
    const step = state.get(scenario) ?? 0;
    const steps = scenario === 'connected' ? connected : scenario === 'disabled' ? disabled : scenario === 'ask' ? ask : [];
    if (step === 0) {
      const initial = text(request.input);
      if (scenario === 'ask') {
        if (!checkAskPrompt(initial)) return fail(res, 'Oni omitted actual machine context or user request');
      } else if (scenario === 'connected') {
        if (!initial.includes(guidance) || !initial.includes(skillPath)) return fail(res, 'Codex did not receive the connected hook guidance and private skill path');
      } else if (initial.includes(guidance) || initial.includes(skillPath)) {
        return fail(res, `${scenario} Codex received Oni guidance`);
      }
    } else {
      const results = request.input.filter(item => item.type === 'function_call_output');
      const last = results.at(-1);
      if (!last || !steps[step - 1][1](text(last.output))) return fail(res, `unexpected ${scenario} tool result at step ${step}: ${text(last?.output).slice(0, 1000)}`);
    }
    const id = `resp_${scenario}_${step}`;
    let item;
    if (step < steps.length) {
      const tool = request.tools?.find(t => t.type === 'function' && ['shell_command', 'exec_command', 'shell'].includes(t.name));
      if (!tool) return fail(res, `Codex did not expose a supported shell tool: ${text(request.tools?.map(t => t.name))}`);
      const properties = tool.parameters?.properties ?? {};
      const key = properties.command ? 'command' : properties.cmd ? 'cmd' : null;
      if (!key) return fail(res, `unsupported ${tool.name} tool schema`);
      const args = {[key]: steps[step][0]};
      item = {id: `fc_${scenario}_${step}`, type: 'function_call', status: 'completed', call_id: `call_${scenario}_${step}`, name: tool.name, arguments: JSON.stringify(args)};
      state.set(scenario, step + 1);
    } else {
      fs.writeFileSync(path.join(dir, `${scenario}.ok`), 'observed\n');
      item = {id: `msg_${scenario}`, type: 'message', status: 'completed', role: 'assistant', content: [{type: 'output_text', text: scenario === 'ask' ? askAnswer : 'Fixture observations received.', annotations: []}]};
    }
    const response = {id, object: 'response', created_at: 1, status: 'completed', model: 'fixture', output: [item], parallel_tool_calls: false, usage: {input_tokens: 1, output_tokens: 1, total_tokens: 2, input_tokens_details: {cached_tokens: 0}, output_tokens_details: {reasoning_tokens: 0}}};
    res.writeHead(200, {'content-type': 'text/event-stream', 'cache-control': 'no-cache'});
    event(res, 'response.created', {response: {...response, status: 'in_progress', output: []}});
    event(res, 'response.output_item.added', {output_index: 0, item});
    if (item.type === 'function_call') {
      event(res, 'response.function_call_arguments.done', {item_id: item.id, output_index: 0, arguments: item.arguments});
    } else {
      event(res, 'response.output_text.delta', {item_id: item.id, output_index: 0, content_index: 0, delta: item.content[0].text});
      event(res, 'response.output_text.done', {item_id: item.id, output_index: 0, content_index: 0, text: item.content[0].text});
    }
    event(res, 'response.output_item.done', {output_index: 0, item});
    event(res, 'response.completed', {response});
    res.end();
  } catch (error) {
    if (!res.headersSent) fail(res, String(error));
    else res.destroy();
  }
});
server.listen(0, '127.0.0.1', () => fs.writeFileSync(path.join(dir, 'port'), String(server.address().port)));
