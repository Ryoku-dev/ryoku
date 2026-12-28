import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

function load(relative) {
    const scope = vm.createContext({});
    vm.runInContext(fs.readFileSync(new URL(relative, import.meta.url), "utf8").replace(/^\.(pragma|import) .*$/gm, ""), scope);
    return scope;
}

test("desktop original design has a separate setting from the four application styles", () => {
    const schema = load("./style.js");
    const row = schema.rows.find(row => row.id === "subshell-design");
    assert.equal(row.bind.key, "theme.subshellDesign");
    assert.equal(row.default, "system");
    assert.deepEqual(Array.from(row.options, option => option.value), ["system", "original"]);
    assert.ok(row.template && row.section === "design", "its tile stands with the four styles");
    assert.deepEqual(Array.from(schema.designs, design => design.value), ["lithic", "material", "adwaita", "fluent"]);
});

test("style summary distinguishes the app style from the desktop's authored design", () => {
    const summaries = load("../registry/summaries.js");
    const values = {"theme.design": "material", "theme.subshellDesign": "original"};
    const context = {
        settings: key => values[key],
        value: bind => (bind && bind.store === "colours" && bind.key === "policy" ? "wallpaper" : undefined),
        tr: value => value,
    };
    assert.equal(summaries.pageSummary("style", context), "Material for apps, subshell design for desktop, wallpaper colours");
    values["theme.subshellDesign"] = "system";
    assert.equal(summaries.pageSummary("style", context), "Material design in wallpaper colours");

    const coldContext = {
        settings: key => values[key],
        value: () => undefined,
        config: name => (name === "ryogami.json" ? { theme: { policy: "fixed" } } : undefined),
        tr: value => value,
    };
    assert.equal(summaries.pageSummary("style", coldContext), "Material design in a fixed palette");
});
