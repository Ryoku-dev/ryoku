import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const S = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("Shimmer.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), S);

// the moments the light starts to cross, over ten minutes
function starts(seed) {
    const out = [];
    let was = -1;
    for (let t = 0; t < 600; t += 0.05) {
        const now = S.at(t, seed, false);
        if (now !== -1 && was === -1) out.push(t);
        was = now;
    }
    return out;
}

test("the light rests between crossings and never keeps a beat", () => {
    const at = starts(3.7);
    assert.equal(at.length, 50);
    const gaps = at.slice(1).map((t, i) => t - at[i]);
    assert.ok(Math.min(...gaps) > 4, "two crossings came close together");
    assert.ok(Math.max(...gaps) - Math.min(...gaps) > 5, "the crossings are regular");
    assert.notDeepEqual(at, starts(51.2));
});

test("a card at rest shows no light, and a shared loop crosses at once", () => {
    assert.equal(S.at(0, 3.7, false), -1);
    assert.ok(S.at(0.6, 3.7, true) > 0.4);
    assert.equal(S.at(1.3, 3.7, true), -1);
});
