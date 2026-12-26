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

// the store's own functions, with the account tool's answers given by hand
const account = () => {
    const calls = [];
    const root = { status: { state: "unread" }, job: "", error: "", emberUsage: null, emberRead: false, emberAsk: 0,
        get signedIn() { return this.status.state === "signed_in"; }, get busy() { return this.job !== ""; } };
    const box = { root, JSON, String, I18n: { tr: s => s },
        Changes: { run: (argv, done) => calls.push({ what: argv.slice(2).join(" "), done }) } };
    for (const [, body, name] of store.matchAll(/^ {4}(function (\w+)\([^)]*\) \{(?:[^\n]*\}|[^]*?\n {4}\}))$/gm))
        root[name] = vm.runInNewContext("(" + body + ")", box);
    const answer = (what, value, late = false) => {
        const at = late ? calls.findIndex(c => c.what === what) : calls.findLastIndex(c => c.what === what);
        calls.splice(at, 1)[0].done(value !== null, value === null ? "" : JSON.stringify(value), "no answer");
    };
    const page = () => says(root.status.ember || null, root.emberUsage, root.emberRead, root.signedIn);
    const status = (accountID, ember) => ({ state: "signed_in", accountID, ember });
    return { root, answer, page, status };
};
const yes = { connected: true, active: true, reason: null };
const noTerms = { connected: true, active: false, reason: "consent_required" };
const none = { entitlement: null, available: false };

test("Available waits for the answer that knows the country", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", plan));
    assert.equal(page(), "Checking…");
    answer("ember status", abroad);
    assert.equal(page(), "Ember isn't available in your country yet.");
    root.refresh();
    answer("status", status("a", plan));
    answer("ember status", null);
    assert.equal(page(), "Status unavailable", "an answer that never came must not leave Checking up");
});

test("the plan just bought is not judged by the answer from before", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", none));
    answer("ember status", { connected: true, active: false, reason: "not_entitled" });
    root.refresh();
    answer("status", status("a", plan));
    assert.equal(page(), "Checking…");
    answer("ember status", yes);
    assert.equal(page(), "Available");
});

test("another account never sees the answer of the one before", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", plan));
    root.signOut();
    answer("signout", { state: "signed_out" });
    answer("ember status", yes);
    assert.equal(root.emberUsage, null, "an answer on its way at the sign-out");
    root.signIn();
    answer("signin", { state: "pending" });
    root.poll();
    answer("poll", { state: "signed_in", accountID: "b" });
    assert.equal(root.emberUsage, null);
    answer("status", status("b", plan));
    assert.equal(page(), "Checking…");
    answer("ember status", abroad);
    // changed from outside this window, with nothing signed out here
    root.refresh();
    answer("status", status("c", plan));
    assert.equal(page(), "Checking…");
});

test("an account that does not answer leaves nothing called Available", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", plan));
    answer("ember status", yes);
    root.refresh();
    answer("status", null);
    assert.equal(page(), "Status unavailable");
});

test("of two answers that cross, the newer question counts", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", plan));
    root.refresh();
    answer("status", status("a", plan));
    answer("ember status", noTerms);
    answer("ember status", yes, true);
    assert.equal(page(), "Access paused");
});

test("looking again at the same account keeps its answer up meanwhile", () => {
    const { root, answer, page, status } = account();
    root.refresh();
    answer("status", status("a", plan));
    answer("ember status", yes);
    root.refresh();
    answer("status", status("a", plan));
    assert.equal(page(), "Available");
});
