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

test("a design that lost a file offers a copy without it; any other refusal does not", () => {
    const p = panel(["switchTo", "keepThumbnail", "offerCopy"]);
    p.canvas = null;
    const asked = [], ran = [];
    let yes;
    p.host = { confirm(words, then) { asked.push(words.title); yes = then; } };
    p.refresh = then => { p.projects = [{ id: "lost", name: "hills" }]; then(); };
    p.studio = (args, done) => { ran.push(Array.from(args)); done({ id: "copy" }); };
    p.openProject = id => ran.push(id);
    p.project.load = (id, done) => { p.project.error = 'This project could not be opened. ' + why; done(false); };
    let why = "bad colour";
    p.switchTo("lost");
    assert.equal(asked.length, 0);
    why = 'unknown picture "e6ef528d464baf99.png"';
    p.switchTo("lost");
    assert.equal(asked.length, 1);
    assert.equal(p.project.projectId, "old");
    yes();
    assert.deepEqual(ran, [["rescue", "lost", "hills 2"], "copy"]);
});

test("a picture with a % in its name is handed on as it was chosen", () => {
    const window = readFileSync(new URL("../StudioWindow.qml", import.meta.url), "utf8");
    const accepted = window.match(/id: cover\n[^]*?onAccepted: (\{[^]*?\n        \})/)[1];
    const made = [];
    const context = { cover: { selectedFile: "file:///p/50%2520off%20100%25.png" }, root: { make: (...args) => made.push(args) }, I18n: { tr: s => s } };
    vm.runInNewContext(accepted, context);
    assert.deepEqual(made, [["", "50%20off 100%", true, "file:///p/50%2520off%20100%25.png"]]);
});

test("a damaged design says so when pressed, and is never the one the studio starts with", () => {
    const p = panel(["openProject", "start", "refresh"]);
    p.studio = (args, done) => done([{ id: "good", name: "Good" }, { id: "bad", name: "", dir: "/s/projects/bad", damaged: true }]);
    const opened = [];
    p.switchTo = id => opened.push(id);
    p.wanted = "bad";
    p.start();
    assert.deepEqual(opened, ["good"]);
    assert.equal(p.projects[1].name, "My card");
    p.openProject("bad");
    assert.match(p.error, /project file is damaged.*\/s\/projects\/bad/);
    assert.deepEqual(opened, ["good"]);
});
