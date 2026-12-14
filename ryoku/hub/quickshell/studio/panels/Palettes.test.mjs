import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const context = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("./Palettes.js", import.meta.url), "utf8").replace(/^\.pragma library\s*/, ""), context);

const light = hex => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map(c => c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
    .reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0);

test("every ready palette can be submitted: four colours, and words that read", () => {
    for (const p of context.list) {
        for (const role of ["ink", "accent", "plate", "rim"])
            assert.match(p[role], /^#[0-9a-f]{6}$/, p.id + " " + role);
        const [a, b] = [light(p.ink), light(p.plate)].sort((x, y) => y - x);
        assert.ok((a + 0.05) / (b + 0.05) >= 4.5, p.id);
    }
});
