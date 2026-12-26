import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const read = p => fs.readFileSync(new URL(p, import.meta.url), "utf8");
const page = read("../pages/RyokuAccount.qml");
const store = read("../Singletons/CardAccount.qml");

// the words beside Ember's assistant, from the page's own binding
const binding = page.match(/text: (!root\.signedIn \? I18n\.tr\("Sign in to check"\)[^]*?)\n\s*typeRole:/)[1];
const says = (ember, usage, read = true, signedIn = true) => vm.runInNewContext(binding,
    { root: { signedIn, ember }, CardAccount: { emberUsage: usage, emberRead: read }, I18n: { tr: s => s } });
const plan = { entitlement: { id: "e" }, available: true };
const abroad = { connected: true, active: false, reason: "unsupported_country" };

test("where Ember is not offered the page says so, with or without the plan", () => {
    assert.equal(says(plan, abroad), "Ember isn't available in your country yet.");
    assert.equal(says({ entitlement: null, available: false }, abroad), "Ember isn't available in your country yet.");
});

test("every other state keeps its words", () => {
    assert.equal(says(plan, { connected: true, active: true, reason: null }), "Available");
    assert.equal(says(plan, { connected: true, active: true, reason: "limit_reached" }), "Available");
    assert.equal(says(plan, null), "Available");
    assert.equal(says({ entitlement: { id: "e" }, available: false }, null), "Access paused");
    assert.equal(says({ entitlement: null, available: false }, null), "Not active");
    assert.equal(says(null, null), "Status unavailable");
    assert.equal(says(null, null, false, false), "Sign in to check");
});

test("Available waits for the answer that knows the country", () => {
    assert.equal(says(plan, null, false), "Checking…");
    const root = { signedIn: true, emberUsage: null, emberRead: false };
    let answer;
    const refresh = vm.runInNewContext("(" + store.match(/ {4}(function refreshEmber\(\) \{[^]*?\n {4}\})/)[1] + ")",
        { root, JSON, Changes: { run: (argv, done) => { answer = done; } } });
    refresh();
    assert.equal(root.emberRead, false);
    answer(true, JSON.stringify(abroad));
    assert.deepEqual([root.emberRead, root.emberUsage.reason], [true, "unsupported_country"]);
    root.signedIn = false;
    refresh();
    assert.deepEqual([root.emberRead, root.emberUsage], [false, null]);
    root.signedIn = true;
    refresh();
    answer(false, "");
    assert.deepEqual([root.emberRead, root.emberUsage], [true, null], "an answer that never came must not leave Checking up");
});
