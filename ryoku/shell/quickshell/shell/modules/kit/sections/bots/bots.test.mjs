import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
const load = name => { const api = vm.createContext({ Math }); vm.runInContext(fs.readFileSync(new URL(name, import.meta.url), 'utf8'), api); return api; };
const same = (a, b) => assert.equal(JSON.stringify(a), JSON.stringify(b));
const bots = load('./bots.js'), markdown = load('./markdown.js');

const task = (id, botId, status, extra) => ({ id, botId, status, title: id, ...extra });
const workspace = {
    bots: [{ id: 'controller', name: 'Controller' }, { id: 'a', name: 'A', character: 'cat' }, { id: 'b', name: 'B', paused: true }, { id: 'c', name: 'C' }],
    threads: [{ id: 'ta', botId: 'a', messages: [{ id: 'r1', role: 'bot', text: '**Done** `x`', at: 5 }] }, { id: 'tb', botId: 'b', messages: [] }],
    tasks: [task('ready', 'a', 'review'), task('broke', 'b', 'planned'), task('old', 'b', 'planned'), task('team', 'a', 'review', { assignment: {} }), task('shut', 'a', 'done')],
    runs: [{ id: 'r1', botId: 'a', taskId: 'ready', threadId: 'ta', at: 5 }, { id: 'r0', botId: 'b', taskId: 'broke', threadId: 'tb', at: 2 },
        { id: 'r2', botId: 'b', taskId: 'broke', threadId: 'tb', at: 4, failed: true }, { id: 'r3', botId: 'b', taskId: 'old', threadId: 'tb', at: 9, failed: true, seen: true }],
    routines: [{ id: 'q', botId: 'c', taskId: 'x', nextAt: 50 }, { id: 'p', botId: 'a', taskId: 'x', nextAt: 5, paused: true }],
    goals: [{ id: 'g', status: 'paused', reason: 'Out of turns' }, { id: 'h', status: 'paused', reason: 'Paused by owner' }]
};
const approvals = [{ id: 'ap', action: 'tool', origin: { id: 'ta', kind: 'bot', title: 'A' } }, { id: 'pr', action: 'tool', origin: { id: 'zz', kind: 'project', title: 'P' } }];

const waiting = bots.needs(workspace, approvals);
same(waiting.map(item => [item.kind, item.id, item.botId]),
    [['approval', 'ap', 'a'], ['approval', 'pr', ''], ['failed', 'r2', 'b'], ['goal', 'g', ''], ['review', 'ready', 'a']]);
same(bots.needs({ tasks: [task('q', 'a', 'review', { threadId: 'ta', flow: { stage: 'ask', question: 'Which one?', log: [{ at: 3 }] } })] }).map(item => [item.kind, item.threadId, item.at]), [['question', 'ta', 3]]);
const next = bots.upcoming(workspace);
const states = (needs, active) => bots.fleet(workspace, needs, bots.running(workspace, active), next).map(row => row.state);
same(states(waiting, ['ta']), ['ready', 'needs', 'needs', 'scheduled']);
same(states(bots.needs(workspace), ['ta', 'tb']), ['ready', 'working', 'working', 'scheduled']);
same(states([], []), ['ready', 'ready', 'paused', 'scheduled']);
same(bots.tasks(workspace, 'a').map(row => row.id), ['ready', 'team', 'shut']);
same(bots.tasks(workspace, 'b').map(row => [row.id, row.failed]), [['old', false], ['broke', true]]);
assert.equal(bots.lastRun(workspace, 'a').text, 'Done x');
assert.equal(bots.lastRun(workspace, 'c'), null);

// an engine from before any of this still answers with a workspace
same([bots.needs(null), bots.needs({ bots: [] }), bots.running({ threads: [] }), bots.upcoming({}), bots.fleet(null, [], [], [])], [[], [], [], [], []]);
assert.equal(bots.portrait({ id: 'controller' }), 'crown');
assert.equal(bots.portrait({ id: 'a', character: 'cat' }), 'cat');
assert.ok(bots.CHARACTERS.includes(bots.portrait({ id: 'x-1', character: 'new one' })));
for (const name of bots.CHARACTERS)
    assert.ok(fs.existsSync(new URL(`./portraits/${name}.webp`, import.meta.url)), name);

const chats = bots.chats([{ id: '1', title: ' Old', cwd: '/code/x', updated: 1 }, { id: '2', title: 'New', cwd: '/code/y', updated: 2 }, { id: '3', title: 'Hid', cwd: '/z', updated: 3 }], { 2: { attention: true } }, ['/z']);
same(chats.map(chat => [chat.title, chat.project, chat.state]), [['New', 'y', 'needs'], ['Old', 'x', '']]);

const reply = markdown.blocks('# Title\nSee ![pic](http://x/y.png) <img src=z> `a<b`\n\n```ts\nconst a = "<b>";\n```\nend\n```\nopen');
same(reply.map(block => [block.code, block.text]), [[false, '**Title**\nSee [pic](http://x/y.png) &lt;img src=z> `a<\u2060b`'], [true, 'const a = "<b>";'], [false, 'end'], [true, 'open']]);
same(markdown.blocks(''), []);
