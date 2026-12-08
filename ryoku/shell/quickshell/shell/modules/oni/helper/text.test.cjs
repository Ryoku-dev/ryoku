const test = require('node:test');
const assert = require('node:assert/strict');
const Answer = require('./answer.js');
const Dictionary = require('./dictionary.js');
const Languages = require('./languages.js');

const ink = { mono: "M", codePx: 12, code: "#c0c0c0", codeBg: "", link: "#0a0", kw: "#k", str: "#s", num: "#n", com: "#m", fn: "#f" };

test('the answer escapes what the model writes before any markup', () => {
    const b = Answer.blocks("<img src=x onerror=1> **bold** `a<b`", ink);
    assert.equal(b.length, 1);
    assert.ok(b[0].html.startsWith("&lt;img src=x onerror=1&gt; <b>bold</b> "));
    assert.ok(b[0].html.includes("a&lt;b"));
    assert.ok(!b[0].html.includes("<img"));
    const code = Answer.blocks("```html\n<script>alert(1)</script>\n```", ink);
    assert.ok(!code[0].html.includes("<script") && code[0].code === "<script>alert(1)</script>");
});

test('the answer splits headings, paragraphs, lists, quotes, rules and fenced code', () => {
    const b = Answer.blocks("## Title\nfirst line\nsecond\n\n- one\n- [x] two\n  more\n3. three\n\n> said\n\n---\n```bash\nx < 1\n```\nafter", ink);
    assert.deepEqual(b.map(p => p.kind), ["heading", "text", "list", "list", "quote", "rule", "code", "text"]);
    assert.equal(b[0].level, 2);
    assert.equal(b[1].html, "first line<br>second");
    assert.deepEqual(b[2].items.map(i => [i.mark, i.check, i.html]), [["", null, "one"], ["", true, "two<br>more"]]);
    assert.equal(b[3].ordered, true);
    assert.equal(b[3].items[0].mark, "3.");
    assert.equal(b[6].lang, "bash");
    assert.equal(b[6].code, "x < 1");
});

test('a table keeps its header, cells, alignment and column weights', () => {
    const b = Answer.blocks("| Tool | Command |\n|---|:-:|\n| pacman | `pacman -Syu` |\n| a \\| b | yay |", ink);
    assert.equal(b.length, 1);
    assert.equal(b[0].kind, "table");
    assert.deepEqual(b[0].head, ["Tool", "Command"]);
    assert.deepEqual(b[0].align, ["left", "center"]);
    assert.equal(b[0].rows.length, 2);
    assert.equal(b[0].rows[1][0], "a | b");
    assert.ok(b[0].rows[0][1].includes("pacman -Syu"));
});

test('an unfinished fence while streaming still shows as code, with the caret in it', () => {
    const b = Answer.blocks("look:\n```\nls -la", ink, "|");
    assert.deepEqual(b.map(p => p.kind), ["text", "code"]);
    assert.equal(b[1].open, true);
    assert.ok(b[1].html.endsWith("|"));
});

test('code is coloured by its language, and a command guesses shell', () => {
    const sh = Answer.highlight("sudo pacman -Syu # all", "", ink);
    assert.ok(sh.includes('<span style="color:#f">sudo</span> <span style="color:#f">pacman</span> <span style="color:#n">-Syu</span>'));
    assert.ok(sh.includes('font-style:italic">#'));
    const go = Answer.highlight('func main() { s := "x<" }', "go", ink);
    assert.ok(go.includes('<span style="color:#k">func</span> <span style="color:#f">main</span>'));
    assert.ok(go.includes("&quot;x&lt;&quot;"));
    assert.equal(Answer.highlight("a < b", "unknown", ink), "a &lt; b");
});

test('links become anchors only for http and https', () => {
    const b = Answer.blocks("see [docs](https://ryoku.dev/x) and javascript:alert(1), https://archlinux.org/news.", ink);
    assert.ok(b[0].html.includes('href="https://ryoku.dev/x">docs</a>'));
    assert.ok(b[0].html.includes('href="https://archlinux.org/news">'));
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
