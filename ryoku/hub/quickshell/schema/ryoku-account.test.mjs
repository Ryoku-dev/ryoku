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
    assert.equal(says({ entitlement: { id: "e" }, available: false }, null), "Access paused");
    assert.equal(says({ entitlement: null, available: false }, null), "Not active");
    assert.equal(says(null, null), "Status unavailable");
    assert.equal(says(null, null, false, false), "Sign in to check");
});

test("the page never says Available when Ember did not say so", () => {
    assert.equal(says(plan, null), "Status unavailable", "the question failed");
    assert.equal(says(plan, { connected: false }), "Status unavailable", "this computer got no key to ask with");
    assert.equal(says(plan, { connected: true, active: false, reason: "account_on_hold" }), "Access paused");
    assert.equal(says(plan, { connected: false, reason: "key_revoked" }), "Access paused");
});

// `account status` carries no consent since 2026-12-21; the assistant's status names missing terms
test("Review terms shows only when the terms are what is missing", () => {
    const review = page.match(/readonly property bool reviewTerms: (.*)/)[1];
    const asks = (usage, signedIn = true) => {
        const root = { signedIn, status: { state: "signed_in", ember: plan } };
        const accepted = page.match(/readonly property bool accountTermsAccepted: ([^]*?)\n\n/);
        if (accepted) root.accountTermsAccepted = vm.runInNewContext(accepted[1], { root });
        return vm.runInNewContext(review, { root, CardAccount: { emberUsage: usage } });
    };
    assert.equal(asks({ connected: true, active: true, reason: null }), false, "accepted");
    assert.equal(asks({ connected: true, active: false, reason: "consent_required" }), true, "not accepted, or a version that no longer counts");
    assert.equal(asks({ connected: true, active: false, reason: "consent_required" }, false), false, "signed out");
    assert.equal(asks(null), false, "not known: Manage leads to the account, and Ember itself says when terms are missing");
    assert.equal(asks(abroad), false, "another reason");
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
