import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const qmlJs = name => fs.readFileSync(new URL(name, import.meta.url), "utf8")
    .replace(/^\.pragma library$/m, "").replace(/^\.import .*$/gm, "");
const launcher = {};
vm.runInNewContext(qmlJs("../LauncherSettings.js"), launcher);
const lib = { LauncherSettings: launcher };
vm.runInNewContext(qmlJs("./ItemSchemas.js"), lib);
const plain = v => JSON.parse(JSON.stringify(v));

const kinds = [
    { id: "bar", family: "bar", select: { file: "shell", key: "barStyle" } },
    { id: "dock", family: "surface", select: { file: "shell", key: "dock.design" } },
    { id: "launcher", family: "controller", select: { file: "launcher", key: "variant" } },
    { id: "settings", family: "data", select: { file: "none", key: "" } }
];

function index(items) {
    return { schema: 1, active: "", fallback: "orpheus", kinds, items };
}

function item(id, settings) {
    return { id, name: id.toUpperCase(), category: "subshells", source: "store", prepared: false,
             provides: { settings } };
}

function descriptor(store, rows, extra) {
    return Object.assign({ schema: 1, store, pages: [{ id: "main", title: "Main", sections: [], rows }] }, extra || {});
}

test("a store item with a settings row gets a schema of its own", () => {
    const idx = index([item("tansu", [{ id: "tansu-settings", name: "Tansu", data: descriptor("item", [
        { id: "glow", label: "Glow", control: "toggle", key: "bar.glow", default: true, keywords: ["shine"] }
    ]) }])]);
    const schemas = plain(lib.schemas(idx));
    assert.equal(schemas.length, 1);
    assert.equal(schemas[0].item, "tansu");
    assert.deepEqual(schemas[0].sections, [{ id: "tansu-settings/main", title: "Main" }]);
    const row = schemas[0].rows[0];
    assert.equal(row.id, "tansu-settings/main/glow");
    assert.equal(row.control, "toggle");
    assert.deepEqual(row.bind, { store: "items", key: "tansu/bar.glow", fallback: true });
    // search reaches it, and the row id leads back to its item
    const page = plain(lib.page(idx));
    assert.ok(page.rows.some(r => r.id === row.id && r.keywords.includes("TANSU")));
    assert.equal(lib.owner(idx, row.id), "tansu");
    assert.equal(lib.owner(idx, "tansu-settings/main"), "tansu");
});

test("color and unknown controls are dropped, unknown fields ignored", () => {
    const idx = index([item("gokko", [{ id: "gokko-settings", data: descriptor("item", [
        { id: "tint", label: "Tint", control: "color", key: "tint" },
        { id: "run", label: "Run", control: "action", key: "run", command: ["sh"] },
        { id: "custom", label: "Custom", control: "custom", key: "c" },
        { id: "size", label: "Size", control: "stepper", key: "size", min: 1, max: 9, command: ["rm"], component: "x" }
    ]) }])]);
    const rows = plain(lib.schemas(idx))[0].rows;
    assert.deepEqual(rows.map(r => r.id), ["gokko-settings/main/size"]);
    assert.equal(rows[0].command, undefined);
    assert.equal(rows[0].component, undefined);
});

test("an item with only forbidden rows gets no page", () => {
    const idx = index([item("gokko", [{ id: "gokko-settings", data: descriptor("item", [
        { id: "tint", label: "Tint", control: "color", key: "tint" }
    ]) }])]);
    assert.equal(lib.schemas(idx).length, 0);
});

test("store shell binds <prefix>.<key> in shell.json", () => {
    const idx = index([item("imi", [{ id: "imi-settings", data: descriptor("shell", [
        { id: "size", label: "Icon size", control: "slider", key: "iconSize", min: 0, max: 1, default: 0.5 }
    ], { prefix: "dock.ii" }) }])]);
    assert.deepEqual(plain(lib.schemas(idx))[0].rows[0].bind, { store: "settings", key: "dock.ii.iconSize", fallback: 0.5 });
});

test("theme, designs, subshell and a kind's select key are refused", () => {
    for (const key of ["theme", "theme.design", "theme.colours", "designs.osd", "designs.clipboard", "subshell", "barStyle", "dock.design"])
        assert.equal(lib.writableKey(index([]), key), false, key);
    for (const key of ["dock.ii.iconSize", "bar.glow", "orpheus.cava"])
        assert.equal(lib.writableKey(index([]), key), true, key);

    const row = (id, key) => ({ id, label: id, control: "toggle", key });
    const shellRows = (prefix, rows) => index([item("evil", [{ id: "evil-settings", data: descriptor("shell", rows, { prefix }) }])]);
    // a prefix reaching the theme, part choices or the subshell writes nothing
    assert.equal(lib.schemas(shellRows("theme", [row("a", "design")])).length, 0);
    assert.equal(lib.schemas(shellRows("designs", [row("a", "osd")])).length, 0);
    assert.equal(lib.schemas(shellRows("dock", [row("a", "design")])).length, 0);
    // the same prefix keeps its other keys
    assert.deepEqual(plain(lib.schemas(shellRows("dock", [row("a", "design"), row("b", "autohide")])))[0].rows.map(r => r.bind.key),
        ["dock.autohide"]);
    // a malformed prefix or key never reaches a store
    assert.equal(lib.schemas(shellRows("", [row("a", "x")])).length, 0);
    assert.equal(lib.schemas(shellRows("a..b", [row("a", "x")])).length, 0);
    assert.equal(lib.schemas(index([item("evil", [{ id: "evil-settings", data: descriptor("item", [row("a", "../../x")]) }])])).length, 0);
});

test("malformed, oversized or unknown-store descriptors offer nothing", () => {
    const rows = [{ id: "a", label: "A", control: "toggle", key: "a" }];
    for (const data of [null, "x", { schema: 2, pages: [] }, descriptor("disk", rows),
                        descriptor("item", rows, { padding: "x".repeat(70000) })])
        assert.equal(lib.schemas(index([item("odd", [{ id: "odd-settings", data }])])).length, 0);
});

test("a reset reaches only the item's own places", () => {
    const iris = Object.assign(item("iris", [{ id: "iris-settings", data: descriptor("shell", [
        { id: "a", label: "A", control: "toggle", key: "on" },
        { id: "b", label: "B", control: "toggle", key: "iris.on" }
    ], { prefix: "inir" }) }]), { ownsSetting: { osd: "inir.iris.modules.osd", notifications: "notifications.popups" } });
    const idx = index([iris, item("ii-x", [])]);
    assert.deepEqual(plain(lib.ownBinds(idx, iris)), [
        { store: "items", key: "iris/" }, { store: "settings", key: "iris" },
        { store: "settings", key: "inir.iris" }, { store: "settings", key: "inir.on" }
    ]);
    assert.deepEqual(plain(lib.ownBinds(idx, idx.items[1])), [{ store: "items", key: "ii-x/" }]);
});

// Settings draws the shipped subshells' own options, so a row must use a key the subshell reads
// and the default it falls back to; otherwise "Changed" and Reset would lie.
for (const [id, file] of [["kairos", "IslandSettings.qml"], ["orpheus", "Prefs.qml"]]) {
    test(`every ${id} row matches the key and default ${id} uses`, () => {
        const base = new URL(`../../../shell/quickshell/shell/subshells/${id}/`, import.meta.url);
        const data = JSON.parse(fs.readFileSync(new URL(`data/settings/${id}-settings.json`, base), "utf8"));
        const own = fs.readFileSync(new URL(`qml/settings/${file}`, base), "utf8");
        const metrics = id === "kairos" ? fs.readFileSync(new URL("qml/IslandMetrics.js", base), "utf8").replace(".pragma library", "") : "";
        const M = {};
        vm.runInNewContext(metrics, M);
        const body = /function defaults\(\) \{\s*return (\{[\s\S]*?\n        \});/.exec(own)[1].replace(/cloneLayout\([^)]*\)/, "null");
        const defaults = vm.runInNewContext(`(${body})`, { M });
        const schema = plain(lib.schemas(index([item(id, [{ id: `${id}-settings`, data }])])))[0];
        assert.equal(schema.rows.length, data.pages.flatMap(p => p.rows).length, "a row was refused");
        for (const row of schema.rows) {
            const key = row.bind.key.slice(id.length + 1);
            assert.ok(key in defaults, `${key} is not a ${id} setting`);
            assert.equal(row.default, defaults[key], key);
        }
    });
}
