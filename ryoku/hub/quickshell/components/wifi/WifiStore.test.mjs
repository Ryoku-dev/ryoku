// node components/wifi/WifiStore.test.mjs
// the hotspot's name and password read back as they were typed: asked for bare values, nmcli
// still puts a backslash before every ":" and "\" unless told not to
import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const source = fs.readFileSync(new URL("WifiStore.qml", import.meta.url), "utf8");
const body = name => `(function ${source.match(new RegExp(`^( *)function (${name}\\([^)]*\\) \\{[^]*?\\n)\\1\\}`, "m"))[2]}})`;
const nmcli = (argv, values) => {
    const plain = argv[argv.findIndex(a => a === "-e" || a === "--escape") + 1] === "no";
    return values.map(v => plain ? v : v.replace(/[\\:]/g, "\\$&")).join("\n") + "\n";
};

test("a hotspot's name and password keep their colons and backslashes", () => {
    const store = {}, secretsRead = {};
    const scope = vm.createContext({ store, secretsRead, Changes: { touch() {} } });
    for (const name of ["applyProfiles", "takeSecrets"])
        store[name] = vm.runInContext(body(name), scope);
    store.hotspotId = "hotspot";
    store.applyProfiles([{ name: "hotspot", uuid: "u", active: true }]);
    store.takeSecrets(nmcli(secretsRead.command, ["My:net \\ 5", "pass:word"]));
    assert.deepEqual([store.hotspotName, store.hotspotPassword], ["My:net \\ 5", "pass:word"]);
});
