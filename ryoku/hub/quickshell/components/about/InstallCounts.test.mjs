import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const source = read("InstallCounts.qml");
const schema = vm.createContext({});
vm.runInContext(read("../../schema/about.js").replace(/^\.pragma .*$/gm, ""), schema);

function control() {
    const root = { busy: false, saved: "", failure: "" };
    const jobs = [];
    const Changes = { run(argv, done) { jobs.push({ argv: [...argv], done }); } };
    const context = vm.createContext({ root, Changes, I18n: { tr: text => text } });
    for (const match of source.matchAll(/^    function (\w+)\([^]*?^    \}/gm)) {
        vm.runInContext(match[0], context);
        root[match[1]] = context[match[1]];
    }
    function reply(command, output = "", ok = true) {
        const job = jobs.shift();
        assert.deepEqual(job.argv, ["ryostore-content", "telemetry", command]);
        job.done(ok, output);
    }
    return { root, reply, jobs };
}

test("Privacy makes install consent and manual crash review distinct search results", () => {
    const rows = schema.rows.filter(r => r.section === "privacy");
    assert.equal(schema.sections.find(s => s.id === "privacy").title, "Privacy");
    const counts = rows.find(r => r.id === "install-counts");
    assert.equal(counts.control, "custom");
    assert.ok(counts.keywords.includes("telemetry"));
    assert.ok(counts.keywords.includes("privacy"));
    for (const words of ["Off by default", "after you opt in", "1–6 hours", "item ID", "random one-use code", "deletes pending reports"])
        assert.ok(counts.detail.includes(words), words);
    const review = rows.find(r => r.id === "crash-reports");
    assert.deepEqual([...review.command], ["ryostore-content", "telemetry", "review"]);
    assert.match(review.detail, /summary.*choice.*never uploads.*raw logs.*GitHub.*public/);
    assert.match(source, /Component.onCompleted: refresh\(\)/);
    assert.match(source, /onToggled: root.change\(checked\)/);
    assert.doesNotMatch(source, /onCheckedChanged|telemetry", "review"/);
});

test("loading and revisiting only read consent, changes require an explicit toggle", () => {
    const { root, reply, jobs } = control();
    root.change(true);
    assert.equal(jobs.length, 0);
    root.refresh();
    root.change(true);
    reply("status", "off\n");
    assert.equal(root.saved, "off");
    root.change(true);
    root.change(false);
    reply("enable");
    reply("status", "on\n");
    assert.equal(root.saved, "on");
    root.refresh();
    reply("status", "on\n");
    root.change(false);
    reply("disable");
    reply("status", "off\n");
    assert.equal(root.saved, "off");
    assert.equal(root.failure, "");
    assert.equal(jobs.length, 0);
});

test("unavailable or malformed status cannot opt in, and a failed change keeps the saved choice", () => {
    const { root, reply, jobs } = control();
    for (const [out, ok] of [["on", false], ["yes", true], ["", true]]) {
        root.refresh();
        reply("status", out, ok);
        assert.equal(root.saved, "");
        assert.ok(root.failure);
        root.change(true);
        assert.equal(jobs.length, 0);
    }
    root.refresh();
    reply("status", "on");
    root.change(false);
    reply("disable", "", false);
    reply("status", "on");
    assert.equal(root.saved, "on");
    assert.ok(root.failure);
    assert.equal(root.busy, false);
    assert.equal(jobs.length, 0);
});

test("a partial failure is visible even if consent changed", () => {
    const { root, reply } = control();
    root.refresh();
    reply("status", "on");
    root.change(false);
    reply("disable", "", false);
    reply("status", "off");
    assert.equal(root.saved, "off");
    assert.ok(root.failure);
});
