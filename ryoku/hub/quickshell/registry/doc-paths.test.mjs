// The docs, the vault's guide and the desktop's own messages name Settings pages and Store
// categories by hand. Pages moved once and the text did not, so it sent people to places that
// were gone. Every one of those names is checked against the registry here.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const registry = vm.createContext({});
vm.runInContext(fs.readFileSync(new URL("registry.js", import.meta.url), "utf8").replace(/^\.pragma .*$/gm, ""), registry);
const pages = registry.categories.flatMap(c => Array.from(c.pages, id => ({ category: c.label, title: registry.pages[id].title, id, alone: c.pages.length === 1 })));
// a category with one page is drawn as that page
const trails = pages.map(p => p.alone ? p.title : p.category + " > " + p.title);
const labels = registry.categories.map(c => c.label);

const root = fileURLToPath(new URL("../../../../", import.meta.url));
// changelogs keep the names of their day, and the catalogues are made from the sources read here
const grep = pattern => execFileSync("git", ["-C", root, "grep", "-lzIE", pattern, "--", "README.md", "docs", "ryoku",
    ":!ryoku/i18n", ":!*CHANGELOG*", ":!*/vendor/*", ":!*.test.*", ":!*_test.go"], { encoding: "utf8" }).split("\0").filter(Boolean);

const named = (rest, name) => rest.startsWith(name) && !/^[\w&]/.test(rest.slice(name.length));

// the Settings places a text names that do not exist
function lost(text) {
    const flat = text.replace(/\n[ \t]*(?:\/\/|#|--|>)?/g, " ").replace(/\*\*/g, "").replace(/\s*(?:→|>)\s*/g, " > ").replace(/\s+/g, " ");
    return flat.split("Ryoku Settings > ").slice(1).filter(rest => !trails.some(t => named(rest, t))
        && !labels.some(l => named(rest, l) && !rest.startsWith(l + " > "))).map(rest => rest.slice(0, 60));
}

test("a moved page is caught, across a line break and in bold too", () => {
    assert.deepEqual(lost("Ryoku Settings > Appearance > Bar, **Ryoku Settings >\nAppearance > App launcher** and Ryoku Settings > Updates."), []);
    assert.equal(lost("Ryoku Settings > Desktop > Bar").length, 1);
    assert.equal(lost("Ryoku Settings > Apps >\n  Add-ons").length, 1);
});

test("every Ryoku Settings page the text names exists", () => {
    const files = grep("Ryoku Settings");
    assert.ok(files.length > 20);
    assert.deepEqual(files.flatMap(f => lost(fs.readFileSync(root + f, "utf8")).map(p => f + ": Ryoku Settings > " + p)), []);
});

test("the guide's page table is the registry", () => {
    const guide = fs.readFileSync(root + "ryoku/vault/skills/ryoku/gui.md", "utf8");
    const rows = Array.from(guide.matchAll(/^\| ([^|]+) \| ([^|]+) \| `([a-z-]+)` \|/gm), m => m.slice(1, 4).join(" | "));
    assert.deepEqual(rows, Array.from(pages, p => [p.category, p.title, p.id].join(" | ")));
});

test("no text sends anyone to a Store category for bars, which is gone", () => {
    // git grep answers 1 when nothing matches
    assert.throws(() => grep("(install|remove|--category) barstyles"), { status: 1 });
});
