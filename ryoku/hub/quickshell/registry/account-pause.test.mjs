import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const load = (name, ctx) => vm.runInContext(fs.readFileSync(new URL(name, import.meta.url), "utf8").replace(/^\.(pragma|import) .*$/gm, ""), ctx);
const R = vm.createContext({});
load("registry.js", R);
const N = vm.createContext({ Registry: R });
load("numbering.js", N);
const S = vm.createContext({});
load("../schema/ryoku-account.js", S);

const out = { accountSignedIn: false }, owner = { accountSignedIn: true };
const ids = gate => R.allPageIds().filter(id => R.available(id, gate));

test("the account is paused, and flipping the switch brings it back", () => {
    assert.equal(R.accountPaused, true);
    R.accountPaused = false;
    assert.ok(ids(out).includes("ryoku-account"));
    R.accountPaused = true;
});

test("paused and signed out, the account page, its category and its number are gone", () => {
    assert.ok(!ids(out).includes("ryoku-account"));
    assert.ok(!ids(undefined).includes("ryoku-account"));
    assert.equal(R.categoryShown("account", out), false);
    assert.equal(N.categoryNumber("appearance", out), "01");
    assert.equal(N.pageNumber("style", out), "01.1");
});

test("paused and signed in, the account page stays and numbers are unchanged", () => {
    assert.ok(ids(owner).includes("ryoku-account"));
    assert.equal(R.categoryShown("account", owner), true);
    assert.equal(N.categoryNumber("appearance", owner), "02");
});

test("a deep link signed out finds no page, so the Hub lands on Home", () => {
    assert.equal(R.available(R.resolve("ember"), out), false);
    assert.equal(R.available(R.resolve("ryoku-account"), owner), true);
});

test("the paused page keeps usage and the website, and sells nothing", () => {
    const v = S.paused(true);
    assert.deepEqual(Array.from(v.rows, r => r.id), ["learn-more", "ember-subscription", "ember-about"]);
    assert.ok(!/\$|plan|sign in|subscribe/i.test(JSON.stringify(v)));
    assert.equal(S.paused(false).rows, S.rows);
});
