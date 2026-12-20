import fs from "node:fs";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const read = path => fs.readFileSync(new URL(path, import.meta.url), "utf8");
function library(path) {
    const context = vm.createContext({});
    vm.runInContext(read(path).replace(/^\.pragma library\s*/, ""), context);
    return context;
}

const guide = library("./GuideContent.js");
const motion = read("../../../backend/studioguide/motion.md");

test("the first lesson names the shipped templates and its puppet commands find each part", () => {
    const start = guide.sections(text => text)[0].blocks.map(block => block.text).join(" ");
    for (const id of ["puppet", "morph", "garden"]) {
        const template = JSON.parse(read("../templates/" + id + ".json"));
        assert.ok(start.includes(template.name), id);
        assert.ok(motion.includes(template.name), id);
        if (id === "puppet") {
            const parts = Array.from(motion.matchAll(/select\(\.name=="([^"]+)"\)/g), match => match[1]);
            assert.equal(parts.length, 2);
            for (const name of parts)
                assert.equal(template.layers.filter(layer => layer.name === name).length, 1, name);
        }
    }
});

test("the terminal guide covers every motion the editor offers", () => {
    for (const preset of library("../editor/Motion.js").presets)
        assert.ok(motion.includes("**" + preset.id + "**"), preset.id);
});
