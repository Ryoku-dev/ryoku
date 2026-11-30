import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import vm from "node:vm";

for (const name of fs.readdirSync(new URL(".", import.meta.url)).filter(name => name.endsWith(".js"))) {
    test(`${name} imports when the QML host exposes a null module`, () => {
        const code = fs.readFileSync(new URL(name, import.meta.url), "utf8").replace(/^\.pragma .*$/gm, "");
        assert.doesNotThrow(() => vm.runInNewContext(code, {module:null}, {filename:name}));
    });
}
