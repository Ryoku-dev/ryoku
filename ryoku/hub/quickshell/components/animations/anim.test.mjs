import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";
import path from "node:path";
import { fileURLToPath } from "node:url";

// load anim.js the way the QML engine links it
const here = path.dirname(fileURLToPath(import.meta.url));
const Anim = vm.createContext({});
vm.runInContext(fs.readFileSync(path.join(here, "anim.js"), "utf8").replace(/^\.pragma .*$/gm, ""), Anim);

test("a curve reaches every window animation and nothing else changes", () => {
    const defaults = [
        { leaf: "windows", enabled: true, speed: 6, bezier: "jelly", style: "" },
        { leaf: "windowsIn", enabled: true, speed: 6, bezier: "jelly", style: "popin 60%" },
        { leaf: "workspaces", enabled: true, speed: 7, bezier: "jelly", style: "slide" },
    ];
    const held = [
        { leaf: "windowsIn", enabled: false, speed: 4.5, bezier: "quick", style: "slide" },
        { leaf: "fadeIn", enabled: true, speed: 2, bezier: "quick", style: "" },
    ];
    const out = JSON.parse(JSON.stringify(Anim.withCurve(held, defaults, "hallucination")));
    assert.deepEqual(out, [
        { bezier: "hallucination", enabled: false, leaf: "windowsIn", speed: 4.5, style: "slide" },
        { leaf: "fadeIn", enabled: true, speed: 2, bezier: "quick", style: "" },
        { bezier: "hallucination", enabled: true, leaf: "windows", speed: 6, style: "" },
    ]);
    assert.equal(held[0].bezier, "quick");
});
