const test = require('node:test');
const assert = require('node:assert/strict');
const Thread = require('./thread.js');

const page = (turn, prompt, text, extra) => Object.assign({ turn, prompt, title: prompt || "Explain", action: prompt ? "ask" : "explain", text, state: "done" }, extra || {});

test('pages of one turn are answers to the same question', () => {
    const pages = [page(0, "", "a"), page(1, "Why?", "b1"), page(1, "Why?", "b2", { modelName: "Qwen 2.5 7B", providerName: "FreeAI", model: "freeai/qwen7b" })];
    const t = Thread.turns(pages, 2, null);
    assert.deepEqual(t.map(r => [r.turn, r.page, r.alt, r.alts, r.last]), [[0, 0, 0, 1, false], [1, 2, 1, 2, true]]);
    assert.equal(t[1].model, "Qwen 2.5 7B");
    assert.equal(t[1].provider, "FreeAI");
    // the pager picks another answer of the last turn
    assert.equal(Thread.turns(pages, 1, null)[1].text, "b1");
    // an earlier turn always shows the answer the thread went on from
    const more = pages.concat([page(2, "And?", "c")]);
    assert.equal(Thread.turns(more, 1, null)[1].text, "b2");
});

test('a model id stands in only when the daemon has no name', () => {
    assert.equal(Thread.turns([page(0, "", "a", { model: "freeai/qwen7b" })], 0, null)[0].model, "freeai/qwen7b");
});

test('what was just asked shows at once, before the frame has it', () => {
    const pages = [page(0, "How?", "a"), page(1, "Why?", "b")];
    const follow = Thread.turns(pages, 1, { kind: "follow", prompt: "And then?" });
    assert.deepEqual(follow.map(r => [r.turn, r.prompt, r.state, r.last]), [[0, "How?", "done", false], [1, "Why?", "done", false], [2, "And then?", "writing", true]]);
    const edit = Thread.turns(pages, 1, { kind: "edit", prompt: "Why not?" });
    assert.deepEqual(edit.map(r => [r.turn, r.prompt, r.state, r.alt, r.alts]), [[0, "How?", "done", 0, 1], [1, "Why not?", "writing", 1, 2]]);
    const regen = Thread.turns(pages, 1, { kind: "regen" });
    assert.deepEqual([regen[1].prompt, regen[1].state, regen[1].alts], ["Why?", "writing", 2]);
    const run = Thread.turns(pages, 1, { kind: "run", prompt: "", title: "Summarize" });
    assert.deepEqual(run.map(r => [r.title, r.state, r.last]), [["Summarize", "writing", true]]);
});
