const test = require('node:test');
const assert = require('node:assert/strict');
const Answer = require('./answer.js');
const Dictionary = require('./dictionary.js');
const Languages = require('./languages.js');

test('the answer escapes what the model writes before any markup', () => {
    const b = Answer.blocks("<img src=x onerror=1> **bold** `a<b`", "Mono", "#fff");
    assert.equal(b.length, 1);
    assert.ok(b[0].html.startsWith("&lt;img src=x onerror=1&gt; <b>bold</b> "));
    assert.ok(b[0].html.includes("a&lt;b"));
    assert.ok(!b[0].html.includes("<img"));
});

test('the answer splits paragraphs, lists, headings and fenced code', () => {
    const b = Answer.blocks("# Title\nfirst line\nsecond\n\n- one\n- two\n\n```\nx < 1\n```\nafter", "M", "#000");
    assert.deepEqual(b.map(p => p.kind), ["text", "text", "text", "code", "text"]);
    assert.equal(b[0].html, "<b>Title</b>");
    assert.equal(b[1].html, "first line<br>second");
    assert.equal(b[2].html, "• one<br>• two");
    assert.equal(b[3].html, "x &lt; 1");
});

test('an unfinished fence while streaming still shows as code', () => {
    const b = Answer.blocks("look:\n```\nls -la", "M", "#000");
    assert.deepEqual(b.map(p => p.kind), ["text", "code"]);
});

test('links become anchors only for http and https', () => {
    const b = Answer.blocks("see [docs](https://ryoku.dev/x) and javascript:alert(1)", "M", "#000");
    assert.ok(b[0].html.includes('<a href="https://ryoku.dev/x">docs</a>'));
    assert.ok(!b[0].html.includes('href="javascript'));
});

test('a dictionary answer reads as translation, phonetic and senses', () => {
    const e = Dictionary.parse("efímero · pasajero\n/ɪˈfɛm(ə)rəl/\nadjective: Que dura poco.\n> Ephemeral state.\nnoun: Algo breve.\n> An ephemeral.");
    assert.equal(e.translation, "efímero · pasajero");
    assert.equal(e.phonetic, "/ɪˈfɛm(ə)rəl/");
    assert.deepEqual(e.senses, [{ pos: "adjective", def: "Que dura poco.", ex: "Ephemeral state." }, { pos: "noun", def: "Algo breve.", ex: "An ephemeral." }]);
});

test('a part of speech may be any language, with commas', () => {
    const e = Dictionary.parse("efímero\nadjetivo, informática: Creado para una tarea.\n> An ephemeral workspace.");
    assert.deepEqual(e.senses, [{ pos: "adjetivo, informática", def: "Creado para una tarea.", ex: "An ephemeral workspace." }]);
});

test('a loose dictionary answer keeps its first line as the translation', () => {
    assert.deepEqual(Dictionary.parse("hola"), { translation: "hola", phonetic: "", senses: [] });
});

test('the word is marked in its example, escaped', () => {
    assert.equal(Dictionary.mark("a <b> Word here", "word", "#f00", "#fff"),
        'a &lt;b&gt; <span style="background-color:#f00;color:#fff">&nbsp;Word&nbsp;</span> here');
});

test('a word or a short phrase gets the dictionary card', () => {
    assert.equal(Languages.isWord("ephemeral"), true);
    assert.equal(Languages.isWord("a quick brown fox"), true);
    assert.equal(Languages.isWord("a quick brown fox jumps"), false);
    assert.equal(Languages.isWord("two\nlines"), false);
    assert.equal(Languages.isWord("東京都庁舎"), true);
    assert.equal(Languages.isWord("東京都庁舎前"), false);
});

test('languages put the recent ones first and filter by either name', () => {
    const l = Languages.lists(["Spanish", "English"], "", "Spanish");
    assert.deepEqual(l.recent.map(x => x.id), ["Spanish", "English"]);
    assert.equal(l.recent[0].chosen, true);
    assert.ok(!l.all.some(x => x.id === "Spanish"));
    assert.deepEqual(Languages.lists([], "日本", "").all.map(x => x.id), ["Japanese"]);
});
