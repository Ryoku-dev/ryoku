// node components/voice-typing/DictationStore.test.mjs
// the settings are read again after every change; a read that is still out when the next change
// goes, as with a quick undo, gives the value before it
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const source = fs.readFileSync(new URL("DictationStore.qml", import.meta.url), "utf8");
const body = name => `(function ${source.match(new RegExp(`^( *)function (${name}\\([^)]*\\) \\{[^]*?\\n)\\1\\}`, "m"))[2]}})`;

test("a slow read does not bring back the value before an undo", () => {
    const disk = { tts: "piper", engine: true }, out = [];
    const store = { writing: 0, writes: 0, readError: "", modelFor: () => null, reason: String, sentence: a => a };
    // the program looks at the file as it starts and answers when the test says so
    const run = (argv, done) => {
        if (argv[2] === "set") {
            out.push(() => { Object.assign(disk, JSON.parse(argv[3])); done(true, "", ""); });
            return;
        }
        const seen = JSON.stringify(disk);
        out.push(() => done(true, seen, ""));
    };
    // a Process that is running does not start again
    const getProc = { command: ["ryoku-hub", "dictation", "get"], busy: false,
                      set running(on) { if (on && !this.busy) { this.busy = true; run(this.command, (ok, text) => { this.busy = false; store.apply(text); }); } } };
    const scope = vm.createContext({ store, getProc, Changes: { touch() {}, run }, I18n: { tr: s => s } });
    for (const name of ["write", "send", "reload", "reread", "apply"])
        store[name] = vm.runInContext(body(name), scope);
    const next = () => out.shift()();

    store.write("tts", "openai", () => {});
    next();                                 // written; the read that follows is out
    store.write("tts", "piper", () => {});  // the undo
    next();                                 // that read, from before the undo
    assert.equal(store.tts, "piper");
    while (out.length > 0)
        next();
    assert.equal(store.tts, "piper");
});
