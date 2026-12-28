import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = readFileSync(new URL("ProjectsPanel.qml", import.meta.url), "utf8");
const studio = vm.createContext({});
vm.runInContext(readFileSync(new URL("../editor/Studio.js", import.meta.url), "utf8").replace(/^\.pragma library\s*/, ""), studio);

// the panel's own functions over a scripted ryoku-hub, canvas and open design
function panel(names) {
    const order = [];
    const root = {
        order, projects: [], waiting: [], switching: false, working: "", error: "", studioDir: "/s",
        project: {
            projectId: "old", undoStack: [],
            flush(done) { order.push("flush"); done(true); },
            load(id, done) { order.push("load " + id); root.project.projectId = id; done(true); }
        },
        canvas: { visible: true, thumbnail(path, done) { order.push("draw " + path); root.painted = () => { order.push("painted"); done(true); }; } },
        close() { order.push("close"); }
    };
    const context = vm.createContext({
        root, Studio: studio, I18n: { tr: s => s }, state: {}, stateFile: { writeAdapter() {} }, overdue: { restart() {} }
    });
    for (const name of names) {
        vm.runInContext(source.match(new RegExp("^    function " + name + "\\([^]*?^    }", "m"))[0], context);
        root[name] = context[name];
    }
    return root;
}

test("a design's tile is drawn before the next design is on the canvas", () => {
    const p = panel(["switchTo", "keepThumbnail"]);
    p.switchTo("new");
    assert.deepEqual(p.order, ["draw /s/projects/old/thumb.png"]);
    p.painted();
    assert.deepEqual(p.order.slice(1), ["painted", "flush", "load new"]);
    assert.equal(p.switching, false);
    p.waiting.forEach(once => once()); // the timer after it changes nothing
    assert.equal(p.order.length, 4);
});

test("off view nothing is drawn over the tile of the last save", () => {
    const p = panel(["switchTo", "keepThumbnail"]);
    p.canvas.visible = false;
    p.switchTo("new");
    assert.deepEqual(p.order, ["flush", "load new"]);
});

test("a window that draws no frame still opens the next design", () => {
    const p = panel(["switchTo", "keepThumbnail"]);
    p.switchTo("new");
    p.waiting.forEach(once => once());
    assert.equal(p.project.projectId, "new");
});

test("your own designs come first, and a second one gets a second name", () => {
    assert.ok(source.indexOf('I18n.tr("Yours")') < source.indexOf('I18n.tr("Ready-made, yours to change")'));
    const p = panel(["create"]);
    const asked = [];
    p.refresh = then => { p.projects = [{ name: "My card" }]; if (then) then(); };
    p.studio = args => asked.push(Array.from(args));
    p.create([]);
    p.create(["--from-worn"], null, "flower");
    assert.deepEqual(asked, [["create", "--name", "My card 2"], ["create", "--name", "flower", "--from-worn"]]);
});
