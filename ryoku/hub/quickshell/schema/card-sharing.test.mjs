import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

// Card submission, Creator, linked shares and the online switch are gone from the Hub. Cards
// travel as files; the Ryoku Account page keeps sign-in and Ember.
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const read = p => fs.readFileSync(path.join(root, p), "utf8");

function* sources(dir) {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
        const p = path.join(dir, e.name);
        if (e.isDirectory()) yield* sources(p);
        else if (/\.(qml|js)$/.test(e.name)) yield p;
    }
}

test("the submission, publish and online-switch components are deleted", () => {
    for (const f of ["components/about/CardSubmitTab.qml", "components/about/CardSubmissionPanel.qml",
        "components/about/CardOnlineSwitch.qml", "studio/panels/PublishPanel.qml"])
        assert.equal(fs.existsSync(path.join(root, f)), false, f);
    const qmldir = read("components/about/qmldir");
    assert.doesNotMatch(qmldir, /CardSubmit|CardSubmission|CardOnlineSwitch/);
});

test("the Ryoku Account page keeps sign-in and Ember only", () => {
    const schema = read("schema/ryoku-account.js");
    for (const id of ["live-card", "creator", "this-computer"])
        assert.ok(!schema.includes('id: "' + id + '"'), id);
    assert.deepEqual([...schema.matchAll(/id: "([a-z-]+)", section: "ember"/g)].map(m => m[1]), ["ember-subscription", "ember-about"]);
    const account = read("Singletons/CardAccount.qml");
    for (const gone of ["creator", "linkNow", "unlink", "submission", "draft", "prepare"])
        assert.ok(!account.includes(gone), gone);
});

test("no Hub source calls a removed card command or names the old plan", () => {
    const removed = ['"badge", "online"', '"badge", "sync"', '"badge", "erase"', '"cards", "refresh"', '"design", "fetch"',
        '"design", "retire"', '"account", "link"', '"account", "submission"', "--linked", "--issuer"];
    const hits = [];
    for (const f of sources(root)) {
        const text = fs.readFileSync(f, "utf8");
        for (const call of removed)
            if (text.includes(call) && !f.endsWith("card-sharing.test.mjs"))
                hits.push(`${path.relative(root, f)}: ${call}`);
        for (const m of text.matchAll(/"[^"\n]*\bCreator\b(?! and lead developer of Ryoku"| of the NixOS port")[^"\n]*"/g))
            hits.push(`${path.relative(root, f)}: ${m[0]}`);
    }
    assert.deepEqual(hits, []);
});
