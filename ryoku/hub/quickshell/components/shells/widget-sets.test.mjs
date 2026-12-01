import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const read = path => fs.readFileSync(new URL(path, import.meta.url), "utf8");
const schema = vm.createContext({});
vm.runInContext(read("../../schema/desktop-dock.js").replace(/^\.pragma .*$/gm, ""), schema);

test("Desktop & dock has a widget sets section, found by search and drawn by the shelf", () => {
    assert.ok(schema.sections.some(s => s.id === "sets"));
    const row = schema.row("widget-sets");
    assert.equal(row.section, "sets");
    assert.equal(row.template, true);
    const page = read("../../pages/DesktopDock.qml");
    assert.match(page, /bodies: \(\{ sets: setsSection/);
    assert.match(page, /WidgetSetShelf \{\s*editorCommand: Schema\.editor\("widgets"\)/);
});

test("the shelf lists every desktop widget set and acts on one part at a time", () => {
    const shelf = read("WidgetSetShelf.qml");
    assert.match(shelf, /ComponentCatalog \{ id: sets; kind: "desktopWidgets"/);
    assert.match(shelf, /model: sets\.cards/);
    assert.match(shelf, /sets\.install\(id, action\)/);
    assert.match(shelf, /sets\.remove\(id\)/);
    assert.doesNotMatch(shelf, /sets\.use\(/, "sets are never a choice of one");
    const catalog = read("ComponentCatalog.qml");
    assert.match(catalog, /root\.packages\.install\(c\.ownerId, verb, verb === "update" \? \[\] : \[c\.partKey\]\)/);
    assert.match(catalog, /root\.packages\.remove\(c\.ownerId, \[c\.partKey\]\)/);
});
