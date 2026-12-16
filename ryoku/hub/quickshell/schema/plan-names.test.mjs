import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

// The owner's rule (2026-12-14): people read "Card updates", never "Creator". The plan id
// stays `creator` in code; only words someone reads are checked here.
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function* sources(dir) {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
        const p = path.join(dir, e.name);
        if (e.isDirectory()) yield* sources(p);
        else if (/\.(qml|js)$/.test(e.name)) yield p;
    }
}

test("no text in the Hub calls the card plan Creator", () => {
    const hits = [];
    for (const f of sources(root)) {
        for (const m of fs.readFileSync(f, "utf8").matchAll(/"[^"\n]*\bCreator\b[^"\n]*"/g))
            hits.push(`${path.relative(root, f)}: ${m[0]}`);
    }
    assert.deepEqual(hits, []);
});
