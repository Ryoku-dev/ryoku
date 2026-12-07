// Oni Helper content-script rules: run with `node test/helper-core.test.mjs`
// (tests/shell-unit-tests.sh finds it).
import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const core = require("../src/helper-core.js");

test("secret fields are never text fields", () => {
  const secret = [
    { tag: "INPUT", type: "password" },
    { tag: "input", type: "hidden" },
    { tag: "input", type: "text", autocomplete: "section-x one-time-code" },
    { tag: "input", type: "text", autocomplete: "cc-number" },
    { tag: "textarea", autocomplete: "new-password" },
    { tag: "input", type: "text", textSecurity: "disc" },
    { tag: "div", editable: true, textSecurity: "circle" },
    { tag: "input", type: "text", inSecretForm: true },
  ];
  for (const d of secret) assert.equal(core.fieldKind(d), "secret", JSON.stringify(d));
  assert.equal(core.fieldKind({ tag: "input", type: "email", autocomplete: "email", textSecurity: "none" }), "input");
  assert.equal(core.fieldKind({ tag: "INPUT" }), "input");
  assert.equal(core.fieldKind({ tag: "input", type: "checkbox" }), "none");
  assert.equal(core.fieldKind({ tag: "textarea" }), "textarea");
  assert.equal(core.fieldKind({ tag: "div", editable: true }), "contenteditable");
  assert.equal(core.fieldKind({ tag: "p" }), "none");
  assert.equal(core.writable("secret"), false);
});

test("the off list covers subdomains and what people type", () => {
  const list = ["Example.com", "https://bank.test:8443/login", "*.mail.org", "not a host"];
  assert.equal(core.siteOff("example.com", list), true);
  assert.equal(core.siteOff("www.example.com", list), true);
  assert.equal(core.siteOff("notexample.com", list), false);
  assert.equal(core.siteOff("bank.test", list), true);
  assert.equal(core.siteOff("a.mail.org", list), true);
  assert.equal(core.siteOff("other.org", list), false);
  assert.equal(core.siteOff("", list), true);
  assert.deepEqual(core.excludeMatches(["Example.com", "example.com", "bad host"]), ["*://example.com/*", "*://*.example.com/*"]);
  assert.deepEqual(core.settings({ enabled: 1, disabledSites: ["A.com", "a.com", 3] }), { enabled: true, disabledSites: ["a.com"] });
});

test("only web pages run the helper, and urls lose query and fragment", () => {
  assert.equal(core.pageAllowed("https://x.org/a"), true);
  for (const u of ["about:blank", "chrome://settings", "moz-extension://id/p.html", "file:///etc/passwd", "view-source:https://x.org", "nonsense"]) {
    assert.equal(core.pageAllowed(u), false, u);
  }
  assert.equal(core.scrubURL("https://x.org/a/b?token=1#frag"), "https://x.org/a/b");
});

test("content messages are rebuilt and capped", () => {
  const big = "x".repeat(core.MAX_SELECTION + 10);
  const m = core.fromContent({ type: "selection", text: big, rect: { x: 1, y: 2, w: 3, h: 4 }, point: { x: "1", y: 2 }, dpr: 2, mode: "write", editable: true, url: "https://a.b/c?q=s", title: "t", extra: "dropped", tab: 99 });
  assert.equal(m.text.length, core.MAX_SELECTION);
  assert.deepEqual(m.rect, { x: 1, y: 2, w: 3, h: 4 });
  assert.equal(m.point, null);
  assert.equal(m.url, "https://a.b/c");
  assert.equal(m.extra, undefined);
  assert.equal(m.tab, undefined, "tab comes from the sender, never the message");
  assert.equal(core.fromContent({ type: "selection", text: "   " }), null);
  assert.equal(core.fromContent({ type: "selection", text: "a", rect: { x: 0, y: 0, w: -1, h: 1 } }).rect, null);
  assert.equal(core.fromContent({ type: "eval", code: "x" }), null);
  assert.equal(core.fromContent({ type: "done", op: "rm", ok: true }).op, "");
  const page = core.fromContent({ type: "page", text: "y".repeat(core.MAX_PAGE + 1), req: "r1" });
  assert.equal(page.truncated, true);
  assert.equal(page.text.length, core.MAX_PAGE);
});

test("desktop messages are rebuilt", () => {
  assert.deepEqual(core.fromHost({ type: "replace", text: "b", expect: "a", req: 3, tab: 1 }), { type: "replace", text: "b", expect: "a", req: 3 });
  assert.deepEqual(core.fromHost({ type: "highlight", clear: 1 }), { type: "highlight", clear: true, req: "" });
  assert.equal(core.fromHost({ type: "collect", what: "cookies" }), null);
  assert.equal(core.fromHost({ type: "script" }), null);
});

test("edits in a text field", () => {
  const f = { value: "hello brave world", selStart: 6, selEnd: 11 };
  assert.deepEqual(core.planEdit(f, { type: "replace", text: "new", expect: "brave" }), { start: 6, end: 11, text: "new" });
  assert.deepEqual(core.planEdit(f, { type: "insert", text: "!" }), { start: 11, end: 11, text: "!" });
  // The selection moved, but the expected text is still there: replace it.
  assert.deepEqual(core.planEdit({ value: "hello brave world", selStart: 0, selEnd: 0 }, { type: "replace", text: "x", expect: "brave" }), { start: 6, end: 11, text: "x" });
  // The text the answer was written for is gone: refuse.
  assert.deepEqual(core.planEdit({ value: "hello world", selStart: 0, selEnd: 5 }, { type: "replace", text: "x", expect: "brave" }), { error: "changed" });
  // Undo puts the original back where the answer now stands, nearest the last edit.
  assert.deepEqual(core.planEdit({ value: "ok ok ok", selStart: 0, selEnd: 0 }, { type: "undo", text: "fine", expect: "ok" }, { start: 6 }), { start: 6, end: 8, text: "fine" });
  assert.deepEqual(core.planEdit({ value: "gone", selStart: 0, selEnd: 0 }, { type: "undo", text: "a", expect: "b" }, null), { error: "changed" });
  assert.deepEqual(core.planEdit({ value: "ab", selStart: 9, selEnd: 1 }, { type: "insert", text: "c" }), { start: 2, end: 2, text: "c" });
});

test("highlight anchors find the right occurrence again", () => {
  const page = "The cat sat. Another cat ran. The cat sat again.";
  const second = page.indexOf("cat", 10);
  const a = core.quoteAnchor(page, second, second + 3);
  assert.equal(a.exact, "cat");
  assert.equal(core.findQuote(page, a), second);
  assert.equal(core.findQuote("Prefix moved. Another cat ran.", a), "Prefix moved. Another cat ran.".indexOf("cat"));
  assert.equal(core.findQuote(page, { exact: "dog" }), -1);
  let list = [];
  for (let i = 0; i < 120; i++) list = core.addAnchor(list, { exact: "w" + i, prefix: "", suffix: "" });
  list = core.addAnchor(list, { exact: "w119", prefix: "", suffix: "" });
  assert.equal(list.length, 100);
  assert.equal(list[list.length - 1].exact, "w119");
  assert.equal(list.filter((x) => x.exact === "w119").length, 1);
});

test("readable text keeps paragraphs and drops blank runs", () => {
  assert.equal(core.cleanText("  a \t b\r\n\n\n\n c\u00a0 "), "a b\n\nc");
});

test("selection frames are rate-limited per tab", () => {
  const allow = core.limiter(2, 1000);
  assert.equal(allow(1, 0), true);
  assert.equal(allow(1, 10), true);
  assert.equal(allow(1, 20), false);
  assert.equal(allow(2, 20), true);
  assert.equal(allow(1, 1011), true);
});
