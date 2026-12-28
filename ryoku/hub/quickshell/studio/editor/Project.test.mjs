import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const source = readFileSync(new URL("Project.qml", import.meta.url), "utf8");
const baker = readFileSync(new URL("Baker.qml", import.meta.url), "utf8");
const notice = readFileSync(new URL("../panels/CanvasNotice.qml", import.meta.url), "utf8");
const renderBody = readFileSync(new URL("../RenderBody.qml", import.meta.url), "utf8");

const depth = readFileSync(new URL("../panels/DepthAssist.qml", import.meta.url), "utf8");
const scene = readFileSync(new URL("../panels/SceneControls.qml", import.meta.url), "utf8");
const studio = vm.createContext({});
vm.runInContext(readFileSync(new URL("Studio.js", import.meta.url), "utf8").replace(/^\.pragma library\s*/, ""), studio);

function methods(file, root, names, Changes = {}, Studio = { LIMITS: { undo: 200 } }, scope = {}) {
    const context = vm.createContext({ root, Changes, Qt: { md5: s => "sum:" + s },
        Studio, I18n: { tr: s => s }, ...scope });
    for (const name of names) {
        const body = file.match(new RegExp("^    function " + name + "\\([^]*?^    }", "m"))[0];
        vm.runInContext(body, context);
        root[name] = context[name];
    }
    return root;
}

function project() {
    const root = {
        projectId: "0123456789ab", data: { name: "Mine", layers: [], card: {} },
        diskSum: "base", outsideSum: "", jobs: 0, dirty: false, conflict: false, saving: false, videoRequest: 0,
        flushWaiters: [], undoStack: [], selected: [], error: "", layersChanged() {}, saved() {},
        autosave: { stop() { this.running = false; }, restart() { this.running = true; } },
        watcher: { watchChanges: true, reload() {}, text: () => root.disk },
        writer: { createObject(parent, options) {
            root.request = options;
            return { destroy() {}, finished: { connect(cb) { root.finish = cb; } } };
        } }
    };
    const Changes = { run(args, cb) { root.loadArgs = Array.from(args); root.loaded = cb; } };
    return methods(source, root, ["takeOutside", "plainObject", "save", "load", "loadVideo", "flush", "touched", "backendReason", "explain",
        "ownWrite", "jobDone", "reloadTheirs", "withFields", "withQml", "withPicture", "commit", "forgetHistory"], Changes);
}

const theirs = JSON.stringify({ name: "Theirs", layers: [], card: {} });

test("dirty and busy drafts keep their base until a clean outside read", () => {
    const p = project();
    p.jobs = 1;
    p.takeOutside(theirs);
    assert.equal(p.diskSum, "base");
    assert.equal(p.outsideSum, "sum:" + theirs);
    p.jobs = 0;
    p.takeOutside(theirs);
    assert.equal(p.diskSum, "sum:" + theirs);
    assert.equal(p.data.name, "Theirs");
    assert.equal(p.undoStack[0].name, "Mine");
    p.touched(false);
    p.takeOutside(theirs + " ");
    p.save();
    assert.deepEqual(Array.from(p.request.command), ["ryoku-hub", "studio", "save", p.projectId, "--base", "sum:" + theirs]);
    p.finish(true, '{"md5":"saved"}');
    assert.equal(p.diskSum, "saved");
    assert.equal(p.dirty, false);
});

test("a conflict keeps the window open until the draft is saved as a copy", () => {
    const p = project();
    const results = [];
    p.touched(false);
    p.takeOutside(theirs);
    p.flush(ok => results.push(ok));
    p.flush(ok => results.push(ok));
    assert.equal(p.request.command.at(-1), "base");
    p.finish(false, '{"error":"conflict","md5":"newer"}');
    assert.equal(p.conflict, true);
    assert.equal(p.outsideSum, "newer");
    assert.equal(p.diskSum, "base");
    assert.equal(p.data.name, "Mine");
    assert.equal(p.dirty, true);
    const previous = p.request;
    p.touched(false);
    p.flush(ok => results.push(ok));
    p.save();
    assert.equal(p.autosave.running, false);
    assert.equal(p.request, previous);
    assert.deepEqual(results, [false, false, false]);
    assert.match(notice, /Save mine as a copy/);
    assert.match(notice, /Reload theirs/);
    p.save(true);
    assert.deepEqual(Array.from(p.request.command), ["ryoku-hub", "studio", "save", p.projectId, "--copy"]);
    assert.equal(JSON.parse(p.request.input).name, "Mine");
    p.finish(true, '{"id":"ba9876543210","md5":"copy","dropped":[]}');
    assert.equal(p.conflict, false);
    assert.equal(p.projectId, "ba9876543210");
    assert.equal(p.diskSum, "copy");
    assert.equal(p.dirty, false);
});

test("reloading the same project takes the loaded revision, even without a watcher event", () => {
    const p = project();
    p.conflict = p.dirty = true;
    p.load(p.projectId);
    assert.equal(p.loadArgs.at(-1), "--with-base");
    p.loaded(true, JSON.stringify({ project: JSON.parse(theirs), md5: "theirs" }));
    assert.equal(p.data.name, "Theirs");
    assert.equal(p.diskSum, "theirs");
    assert.equal(p.conflict, false);
    assert.equal(p.dirty, false);
});

test("baker and editor translate refusals into sentences", () => {
    const p = project();
    const b = methods(baker, { project: p }, ["explain"]);
    for (const error of ["busy", "changed", "conflict"]) {
        for (const host of [p, b]) {
            const message = host.explain("", JSON.stringify({ error }), "");
            assert.match(message, /[.!]$/);
            assert.notEqual(message.trim(), error);
        }
    }
});

test("importing a picture leaves the base alone and a local QML import only advances its own base", () => {
    for (const [file, base, expected] of [["art.gif", "base", "base"], ["Rain.qml", "base", "new"], ["Rain.qml", "outside", "base"]]) {
        const p = project();
        Object.assign(p, { full: () => false, homePlane: () => "art0", makeLayer: spec => spec, commit: data => { p.data = data; } });
        const Changes = { run(args, done) {
            assert.equal(args.includes("--file-only"), file === "art.gif");
            done(true, JSON.stringify(file === "art.gif" ? { asset: "image.webp", frames: 3 } : { qml: file, version: "1", base, md5: "new" }));
        } };
        methods(source, p, ["importFile", "place", "withFields", "withQml", "withPicture"], Changes);
        p.importFile(file);
        assert.equal(p.data.layers.length, 1);
        assert.equal(p.diskSum, expected);
    }
});

test("a checked render draws only the revision Go checked", () => {
    const p = project();
    p.watcher.watchChanges = false;
    p.takeOutside(theirs);
    assert.equal(p.data.name, "Mine");
    assert.equal(p.diskSum, "base");
    const open = renderBody.match(/^        function open\(\) \{[^]*?^        }/m)[0];
    for (const [base, loaded, expected] of [["checked", "checked", "drew"], ["checked", "newer", "changed"], [undefined, "any", "drew"]]) {
        const said = [];
        const context = vm.createContext({
            root: { job: { project: "0123456789ab", base }, fail: why => said.push(why) },
            library: { error: "" },
            project: { diskSum: loaded, error: "", load(id, done) { done(true); } },
            drawing: { draw: () => said.push("drew") }
        });
        vm.runInContext(open + "; open();", context);
        assert.deepEqual(said, [expected]);
    }
});

test("depth and cloud answers land as one undo step and never write the project", () => {
    const p = project();
    p.data = { name: "Mine", assets: { "0123456789abcdef.png": { width: 4, height: 4 } }, card: { palette: { ink: "#ffffff" }, scene: {}, sticker: { enabled: false, finish: "orbit" } },
        layers: [{ id: "pic", name: "pic", kind: "image", src: "0123456789abcdef.png", plane: "art0", x: 0.5, y: 0.5, w: 0.4, h: 0.4, visible: true }] };
    methods(source, p, ["applyPatch", "mergedCard", "makeLayer", "defaultSize", "defaultName", "commit", "withFields"], {}, studio);
    const jobs = [];
    const Changes = { run(args, done) { jobs.push({ args: Array.from(args), done }); } };
    const panel = methods(depth, { project: p, marks: [], status: "" }, ["run"], Changes, undefined, { picture: { id: "pic" } });
    panel.run("cutout");
    assert.deepEqual(jobs[0].args, ["ryoku-hub", "studio", "depth", p.projectId, "pic", "cutout", "--patch"]);
    const subject = { id: "l0a1b", name: "Subject", kind: "image", src: "fedcba9876543210.png", plane: "art0", x: 0.5, y: 0.5, w: 0.4, h: 0.4, visible: true };
    jobs[0].done(true, JSON.stringify({ layers: [subject], hide: "pic", assets: { "fedcba9876543210.png": { width: 4, height: 4 } } }));
    assert.deepEqual(p.data.layers.map(l => [l.name, l.visible, l.src]), [["pic", false, "0123456789abcdef.png"], ["Subject", true, "fedcba9876543210.png"]]);
    assert.ok(p.data.assets["fedcba9876543210.png"] && p.data.assets["0123456789abcdef.png"]);
    assert.equal(p.undoStack.length, 1);
    assert.equal(p.dirty, true);
    assert.equal(panel.status, "New layers added. The original is hidden.");
    p.save();
    p.finish(true, '{"md5":"saved"}');
    p.data = p.withFields(p.data, { layers: [] });
    panel.run("cutout");
    jobs[1].done(true, JSON.stringify({ layers: [subject], hide: "pic", assets: {} }));
    assert.equal(p.data.layers.length, 0);
    assert.match(panel.status, /changed/);

    const controls = methods(scene, { project: p, cloudMessage: "" }, ["importCloud"], Changes);
    controls.importCloud("/points.ply");
    assert.deepEqual(jobs[2].args, ["ryoku-hub", "studio", "cloud", p.projectId, "/points.ply", "--patch"]);
    jobs[2].done(true, JSON.stringify({ points: 1, card: { scene: { preset: "cloud", cloud: "AAAA" }, sticker: { enabled: true, back: true } }, layers: [], hide: "", assets: {} }));
    assert.equal(p.data.card.scene.preset, "cloud");
    assert.deepEqual([p.data.card.sticker.enabled, p.data.card.sticker.back, p.data.card.sticker.finish], [true, true, "orbit"]);
    assert.equal(p.undoStack.length, 2);
    assert.equal(controls.cloudMessage, "");
});

function importing(p, full = () => false) {
    const answers = [];
    Object.assign(p, { full, homePlane: () => "art0", makeLayer: spec => spec });
    methods(source, p, ["importFile", "place"], { run(args, done) { answers.push(done); } });
    return answers;
}

test("a QML import moves the base even when its layer no longer fits", () => {
    const p = project();
    let full = false;
    const answers = importing(p, () => full);
    p.importFile("Rain.qml");
    full = true;
    answers[0](true, JSON.stringify({ qml: "Rain.qml", version: "1", base: "base", md5: "imported" }));
    assert.equal(p.data.layers.length, 0);
    assert.equal(p.diskSum, "imported");
});

test("a save that met this window's own QML import is sent again, in either order", () => {
    for (const saveFirst of [false, true]) {
        const p = project();
        const answers = importing(p);
        p.touched(false);
        p.save();
        const first = p.request;
        p.importFile("Rain.qml");
        const imported = () => answers[0](true, JSON.stringify({ qml: "Rain.qml", version: "1", base: "base", md5: "imported" }));
        if (!saveFirst)
            imported();
        p.finish(false, '{"error":"conflict","md5":"imported"}');
        if (saveFirst) {
            assert.equal(p.conflict, true);
            imported();
            p.save();
        }
        assert.equal(p.conflict, false, "own import read as a conflict");
        assert.equal(p.error, "");
        assert.notEqual(p.request, first);
        assert.deepEqual(Array.from(p.request.command).slice(-2), ["--base", "imported"]);
        assert.equal(JSON.parse(p.request.input).layers.length, 1);
    }
});

test("an outside edit that lands during a job is taken when the job ends", () => {
    for (const picture of [false, true]) {
        const p = project();
        const answers = importing(p);
        p.disk = theirs;
        p.importFile(picture ? "art.png" : "notes.txt");
        p.takeOutside(theirs);
        assert.equal(p.data.name, "Mine");
        if (picture)
            answers[0](true, JSON.stringify({ asset: "0123456789abcdef.png", width: 1, height: 1, frames: 1 }));
        else
            answers[0](false, "", "Pick a picture or a GIF");
        assert.equal(p.data.name, "Theirs");
        assert.equal(p.diskSum, "sum:" + theirs);
        assert.equal(p.undoStack[0].name, "Mine");
        assert.equal(p.data.layers.length, picture ? 1 : 0);
        p.touched(false);
        p.save();
        assert.equal(p.request.command.at(-1), "sum:" + theirs);
    }
});

test("an outside edit that lands while a load checks its video is taken when the check ends", () => {
    const p = project();
    p.load(p.projectId);
    p.loaded(true, JSON.stringify({ project: JSON.parse(theirs), md5: "theirs" }));
    assert.deepEqual(p.loadArgs.slice(2, 4), ["video", "get"]);
    p.disk = JSON.stringify({ name: "Newer", layers: [], card: {} });
    p.takeOutside(p.disk);
    assert.equal(p.data.name, "Theirs");
    p.loaded(true, "{}");
    assert.equal(p.jobs, 0);
    assert.equal(p.data.name, "Newer");
    assert.deepEqual(Array.from(p.undoStack, s => s.name), ["Theirs"]);
});

test("Reload theirs keeps the draft one Undo away", () => {
    const p = project();
    p.undoStack = [{ name: "Older" }];
    p.touched(false);
    p.takeOutside(theirs);
    p.save();
    p.finish(false, '{"error":"conflict","md5":"theirs"}');
    p.reloadTheirs();
    p.loaded(true, JSON.stringify({ project: JSON.parse(theirs), md5: "theirs" }));
    // the load ends once its video is checked; this design has none
    p.loaded(true, "{}");
    assert.equal(p.data.name, "Theirs");
    assert.deepEqual(p.undoStack.map(s => s.name), ["Older", "Mine"]);
    assert.equal(p.conflict, false);
});

test("Reload theirs keeps the draft one Undo away even when the video check fails", () => {
    const p = project();
    p.touched(false);
    p.takeOutside(theirs);
    p.save();
    p.finish(false, '{"error":"conflict","md5":"theirs"}');
    p.reloadTheirs();
    p.loaded(true, JSON.stringify({ project: JSON.parse(theirs), md5: "theirs" }));
    assert.deepEqual(Array.from(p.undoStack, s => s.name), ["Mine"]);
    p.loaded(false, "");
    assert.equal(p.data.name, "Theirs");
    assert.deepEqual(Array.from(p.undoStack, s => s.name), ["Mine"]);
});

test("a draft saved as a copy reads the copy's own video and names what the copy left out", () => {
    for (const edited of [true, false]) {
        const p = project();
        p.video = { revision: "old", source: "/projects/0123456789ab/video/video.mp4" };
        p.touched(false);
        p.save(true);
        if (edited)
            p.data = { name: "Edited while saving", layers: [], card: {} };
        p.finish(true, '{"id":"ba9876543210","md5":"copy","dropped":["video"]}');
        if (edited) {
            assert.deepEqual(p.loadArgs, ["ryoku-hub", "studio", "video", "get", "ba9876543210"]);
            p.loaded(true, "{}");
            if (p.autosave.running)
                p.save();
            // the edit lands in the copy, and that save leaves the notice
            assert.deepEqual(Array.from(p.request.command), ["ryoku-hub", "studio", "save", "ba9876543210", "--base", "copy"]);
            assert.equal(JSON.parse(p.request.input).name, "Edited while saving");
            p.finish(true, '{"md5":"edited"}');
        } else {
            assert.deepEqual(p.loadArgs, ["ryoku-hub", "studio", "load", "ba9876543210", "--with-base"]);
            p.loaded(true, JSON.stringify({ project: { name: "Mine", layers: [], card: {} }, md5: "copy" }));
            p.loaded(true, "{}");
        }
        assert.equal(p.video, null);
        assert.equal(p.dirty, false);
        assert.equal(p.error, "Some files were missing from the copy: video");
    }
});

test("a watcher's video check that finds the design deleted offers the draft as a new design", () => {
    const changed = source.match(/onFileChanged: (\{[^]*?\n        \})/)[1];
    for (const [video, said] of [[null, "this project no longer exists"], [{ revision: "saved" }, "this project no longer exists"],
        [null, "video changed, reopen the video picker"]]) {
        const p = project();
        methods(source, p, ["refreshVideo"]);
        p.video = video;
        p.videoFailed = false;
        if (video)
            p.touched(false);
        vm.runInNewContext(changed, { root: p, reload() {} });
        assert.deepEqual(p.loadArgs, ["ryoku-hub", "studio", "video", "get", p.projectId]);
        p.loaded(false, JSON.stringify({ error: said }));
        const gone = said === "this project no longer exists";
        assert.match(p.error, gone ? /deleted elsewhere/ : /video could not be verified/);
        assert.deepEqual([!!p.deleted, p.conflict, p.video, p.videoLoading], [gone, gone, null, false]);
        if (gone)
            assert.deepEqual([p.dirty, p.autosave.running], [true, false]);
        // only a design that had a video keeps sharing blocked once it is gone
        assert.equal(p.videoFailed, !gone || !!video);
    }
});

test("a deleted project offers its draft as a new design", () => {
    const p = project();
    const results = [];
    p.touched(false);
    p.flush(ok => results.push(ok));
    p.finish(false, '{"error":"this project no longer exists"}');
    assert.deepEqual([p.conflict, p.deleted, p.dirty, p.autosave.running], [true, true, true, false]);
    assert.match(p.error, /deleted elsewhere/);
    p.flush(ok => results.push(ok));
    assert.deepEqual(results, [false, false]);
    p.save(true);
    assert.deepEqual(Array.from(p.request.command), ["ryoku-hub", "studio", "save", p.projectId, "--copy"]);
    p.finish(true, '{"id":"ba9876543210","md5":"copy","dropped":[]}');
    assert.deepEqual([p.conflict, p.deleted, p.projectId], [false, false, "ba9876543210"]);
});

test("the notice's choices copy the draft or reload theirs, and a deleted design only copies", () => {
    const plaques = notice.split("Plaque {").slice(1);
    const binding = (block, name, project) => vm.runInNewContext(block.match(new RegExp("^\\s*" + name + ": (.*)$", "m"))[1],
        { root: { project }, I18n: { tr: s => s } });
    const calls = [];
    const project = { deleted: false, save: (...a) => calls.push(["save", ...a]), reloadTheirs: () => calls.push(["reload"]) };
    const [copy, reload] = ["Save mine as a copy", "Reload theirs"].map(label => plaques.find(b => b.includes('"' + label + '"')));
    binding(copy, "onClicked", project);
    binding(reload, "onClicked", project);
    assert.deepEqual(calls, [["save", true], ["reload"]]);
    assert.equal(binding(copy, "text", project), "Save mine as a copy");
    project.deleted = true;
    assert.equal(binding(copy, "text", project), "Save as a new design");
    assert.equal(binding(reload, "visible", project), false);
});

test("every watcher read goes through takeOutside, and the window's own save adds no undo step", () => {
    const watcher = source.match(/property FileView watcher: FileView \{[^]*?\n    \}/)[0];
    assert.match(watcher, /onFileChanged: \{\s*reload\(\);/);
    const read = [];
    vm.runInNewContext(watcher.match(/onLoaded: (.*)/)[1], { root: { takeOutside: t => read.push(t) }, text: () => "disk" });
    assert.deepEqual(read, ["disk"]);
    const p = project();
    p.touched(false);
    p.save();
    const written = p.request.input;
    p.takeOutside(written);
    assert.equal(p.undoStack.length, 0);
    assert.equal(p.data.name, "Mine");
    p.finish(true, JSON.stringify({ md5: "sum:" + written }));
    p.takeOutside(written);
    assert.deepEqual([p.undoStack.length, p.dirty, p.conflict, p.diskSum], [0, false, false, "sum:" + written]);
});

test("a new design starts with nothing to undo, and the first change after it is a step of its own", () => {
    const p = project();
    p.commit({ ...p.data, name: "Set up" }, "name");
    p.forgetHistory();
    assert.equal(p.undoStack.length, 0);
    p.commit({ ...p.data, name: "Mine again" }, "name");
    assert.equal(p.undoStack.at(-1).name, "Set up");
    const made = readFileSync(new URL("../StudioWindow.qml", import.meta.url), "utf8").match(/^    function make\([^]*?^    }/m)[0];
    assert.equal(made.match(/forgetHistory\(\)/g).length, 3);
});

test("the studio says that a picture is on its way until it has arrived or failed", () => {
    for (const answer of [[true, JSON.stringify({ asset: "0123456789abcdef.png", width: 1, height: 1, frames: 1 })], [false, "", "Pick a picture or a GIF"]]) {
        const p = project();
        p.arriving = 0;
        const answers = importing(p);
        p.importFile("art.png");
        assert.equal(p.arriving, 1);
        answers[0](...answer);
        assert.equal(p.arriving, 0);
    }
});

test("a new design from a picture opens only once the picture is in, and is decoded once", () => {
    const window = readFileSync(new URL("../StudioWindow.qml", import.meta.url), "utf8");
    const run = answer => {
        const did = [], root = { section: "import", beginEditing() { did.push("open"); } };
        const studioProject = { setCard() {}, forgetHistory() { did.push("forget"); },
            place(res, file) { did.push("place " + res.asset + " " + file); }, importFile(file) { did.push("import " + file); } };
        const projects = { create(args, then) { did.push(Array.from(args).join(" ")); if (answer) then(answer); } };
        methods(window, root, ["make"], {}, undefined, { projects, studioProject });
        root.make("", "Me", true, "file:///p/100%25%20me.png");
        assert.equal(root.section, "create", "the reason shows on the page it started from");
        return did;
    };
    assert.deepEqual(run(null), ["--picture /p/100% me.png"]);
    assert.deepEqual(run({ picture: { asset: "a.png" } }), ["--picture /p/100% me.png", "forget", "open", "place a.png /p/100% me.png", "forget"]);
    assert.deepEqual(run({ id: "x" }), ["--picture /p/100% me.png", "forget", "open", "import /p/100% me.png"]);
});
