import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"
import "Studio.js" as Studio

// the open Card Studio project: its data, selection, undo and saving. data is replaced on
// every change, never edited in place, so whatever binds to it redraws and undo can keep
// earlier states by reference
QtObject {
    id: root

    property string projectId: ""
    property var data: null
    property var selected: []
    readonly property bool canUndo: root.undoStack.length > 0
    readonly property bool canRedo: root.redoStack.length > 0
    property bool busy: root.jobs > 0
    property string error: ""
    property bool dirty: false
    property bool saving: false

    readonly property string projectsDir: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/card-studio/projects"
    readonly property string dir: root.projectId === "" ? "" : root.projectsDir + "/" + root.projectId

    property int jobs: 0
    property var undoStack: []
    property var redoStack: []
    // a drag sends many updates with one key; they make one undo step while they keep coming
    property string lastKey: ""
    property real lastAt: 0
    property bool saveAgain: false
    property var flushWaiters: []

    signal layersChanged()
    signal saved(bool ok)

    property Timer autosave: Timer {
        interval: 800
        onTriggered: root.save()
    }

    function withFields(base, patch) {
        return Object.assign({}, base, patch);
    }

    function plainObject(v) {
        return !!v && typeof v === "object" && !Array.isArray(v);
    }

    function backendReason(out, err) {
        try {
            var o = JSON.parse(out);
            if (o && o.error)
                return String(o.error);
        } catch (e) {
        }
        return String(err || "").trim();
    }

    function explain(lead, out, err) {
        var why = root.backendReason(out, err);
        return why === "" ? lead : lead + " " + why;
    }

    function layer(id) {
        var layers = root.data ? root.data.layers : [];
        for (var i = 0; i < layers.length; i++)
            if (layers[i].id === id)
                return layers[i];
        return null;
    }

    function assetInfo(name) {
        return root.data && root.data.assets ? root.data.assets[name] || null : null;
    }

    function assetUrl(name) {
        return root.dir === "" || !name ? "" : "file://" + root.dir + "/assets/" + name;
    }

    function load(id, done) {
        root.error = "";
        root.jobs++;
        Changes.run(["ryoku-hub", "studio", "load", id], function (ok, out, err) {
            root.jobs--;
            var parsed = null;
            if (ok) {
                try {
                    parsed = JSON.parse(out);
                } catch (e) {
                    parsed = null;
                }
            }
            if (!root.plainObject(parsed) || !Array.isArray(parsed.layers)) {
                root.error = root.explain(I18n.tr("This project could not be opened."), out, err);
                if (done)
                    done(false);
                return;
            }
            if (!root.plainObject(parsed.assets))
                parsed.assets = {};
            root.autosave.stop();
            root.projectId = id;
            root.data = parsed;
            root.selected = [];
            root.undoStack = [];
            root.redoStack = [];
            root.lastKey = "";
            root.dirty = false;
            root.layersChanged();
            if (done)
                done(true);
        }, { timeout: 15000 });
    }

    function save() {
        if (!root.data || root.projectId === "")
            return;
        root.autosave.stop();
        if (root.saving) {
            root.saveAgain = true;
            return;
        }
        var snapshot = root.data;
        var id = root.projectId;
        root.saving = true;
        var p = root.writer.createObject(root, {
            command: ["ryoku-hub", "studio", "save", id],
            input: JSON.stringify(snapshot)
        });
        p.finished.connect(function (ok, out, err) {
            p.destroy();
            root.saving = false;
            if (ok && id === root.projectId && snapshot === root.data) {
                root.dirty = false;
                root.error = "";
            }
            if (!ok)
                root.error = root.explain(I18n.tr("Your changes could not be saved."), out, err);
            var again = root.saveAgain;
            root.saveAgain = false;
            if (ok && (again || (root.dirty && root.flushWaiters.length > 0))) {
                root.save();
                return;
            }
            root.saved(ok);
            var waiting = root.flushWaiters;
            root.flushWaiters = [];
            for (var i = 0; i < waiting.length; i++)
                waiting[i](ok);
        });
        p.running = true;
    }

    // save now instead of after the autosave delay; done(ok) once the disk holds this state
    function flush(done) {
        if (!root.dirty && !root.saving) {
            done(true);
            return;
        }
        root.flushWaiters = root.flushWaiters.concat([done]);
        if (!root.saving)
            root.save();
    }

    function touched(layersMoved) {
        root.dirty = true;
        root.autosave.restart();
        if (layersMoved)
            root.layersChanged();
    }

    function commit(next, coalesceKey) {
        var now = Date.now();
        var merge = !!coalesceKey && coalesceKey === root.lastKey && now - root.lastAt < 1000;
        if (!merge) {
            var stack = root.undoStack.concat([root.data]);
            if (stack.length > Studio.LIMITS.undo)
                stack = stack.slice(stack.length - Studio.LIMITS.undo);
            root.undoStack = stack;
        }
        root.redoStack = [];
        root.lastKey = coalesceKey || "";
        root.lastAt = now;
        var layersMoved = next.layers !== root.data.layers;
        root.data = next;
        root.touched(layersMoved);
    }

    function restore(state) {
        var layersMoved = state.layers !== root.data.layers;
        root.lastKey = "";
        root.data = state;
        root.selected = root.selected.filter(id => !!root.layer(id));
        root.touched(layersMoved);
    }

    function undo() {
        if (!root.canUndo)
            return;
        var prev = root.undoStack[root.undoStack.length - 1];
        root.undoStack = root.undoStack.slice(0, -1);
        root.redoStack = root.redoStack.concat([root.data]);
        root.restore(prev);
    }

    function redo() {
        if (!root.canRedo)
            return;
        var next = root.redoStack[root.redoStack.length - 1];
        root.redoStack = root.redoStack.slice(0, -1);
        root.undoStack = root.undoStack.concat([root.data]);
        root.restore(next);
    }

    function select(ids) {
        root.selected = (ids || []).filter(id => !!root.layer(id));
    }

    function full(count) {
        if (count < Studio.LIMITS.layers)
            return false;
        root.error = I18n.tr("A design holds up to %1 layers. Remove one to add another.").replace("%1", Studio.LIMITS.layers);
        return true;
    }

    function defaultName(kind, spec) {
        if (spec.name)
            return String(spec.name);
        if (kind === "text")
            return String(spec.text || "RYOKU");
        if (kind === "image")
            return I18n.tr("Picture");
        return kind === "icon" ? I18n.tr("Icon") : I18n.tr("Shape");
    }

    // a picture keeps its own proportions inside the plane, at most 0.6 of its height and 0.8 of its width
    function defaultSize(kind, src, plane, data) {
        if (kind === "text")
            return { w: 0.6, h: 0.16 };
        var info = kind === "image" && data.assets ? data.assets[src] : null;
        if (!info || !(info.width > 0) || !(info.height > 0))
            return { w: 0.4, h: 0.4 };
        var size = Studio.planeSize(plane);
        var h = 0.6;
        var w = h * (info.width / info.height) * (size.height / size.width);
        if (w > 0.8) {
            h *= 0.8 / w;
            w = 0.8;
        }
        return { w: w, h: h };
    }

    function makeLayer(spec, data) {
        var s = spec || {};
        var kind = ["shape", "icon", "image", "text"].indexOf(s.kind) >= 0 ? s.kind : "shape";
        var plane = Studio.plane(s.plane) ? s.plane : "art0";
        var size = root.defaultSize(kind, s.src, plane, data);
        var out = {
            id: Studio.newId(data.layers.map(l => l.id)),
            name: root.defaultName(kind, s),
            plane: plane,
            kind: kind,
            src: "",
            text: kind === "text" ? "RYOKU" : "",
            font: "display",
            x: 0.5,
            y: 0.5,
            w: size.w,
            h: size.h,
            rotation: 0,
            skewX: 0,
            flipX: false,
            flipY: false,
            opacity: 1,
            color: kind === "image" ? "" : "#ffffff",
            outline: { width: 0, color: "#000000" },
            mirror: false,
            visible: true,
            locked: false,
            group: "",
            motion: []
        };
        for (var k in s)
            if (k !== "id" && k !== "kind" && k !== "plane" && k !== "name" && s[k] !== undefined)
                out[k] = s[k];
        if (kind === "text")
            out.src = "";
        return Studio.clampLayer(out);
    }

    function addLayer(spec) {
        if (!root.data || root.full(root.data.layers.length))
            return "";
        var made = root.makeLayer(spec, root.data);
        root.commit(root.withFields(root.data, { layers: root.data.layers.concat([made]) }), "");
        root.selected = [made.id];
        return made.id;
    }

    function patched(layer, patch) {
        var next = Object.assign({}, layer, patch);
        if (root.plainObject(patch.outline))
            next.outline = Object.assign({}, layer.outline || {}, patch.outline);
        next.id = layer.id;
        return Studio.clampLayer(next);
    }

    function update(id, patch, coalesceKey) {
        root.updateMany([id], patch, coalesceKey);
    }

    function updateMany(ids, patch, coalesceKey) {
        if (!root.data || !ids || ids.length === 0 || !patch)
            return;
        var hit = false;
        var layers = root.data.layers.map(function (l) {
            if (ids.indexOf(l.id) < 0)
                return l;
            hit = true;
            return root.patched(l, patch);
        });
        if (hit)
            root.commit(root.withFields(root.data, { layers: layers }), coalesceKey || "");
    }

    function remove(ids) {
        if (!root.data || !ids || ids.length === 0)
            return;
        var layers = root.data.layers.filter(l => ids.indexOf(l.id) < 0);
        if (layers.length === root.data.layers.length)
            return;
        root.commit(root.withFields(root.data, { layers: layers }), "");
        root.selected = root.selected.filter(id => ids.indexOf(id) < 0);
    }

    // copies sit just above their originals, a little offset; a copied group becomes a new group
    function duplicate(ids) {
        if (!root.data || !ids || ids.length === 0)
            return [];
        var taken = root.data.layers.map(l => l.id);
        var groups = {};
        var out = [];
        var fresh = [];
        for (var i = 0; i < root.data.layers.length; i++) {
            var l = root.data.layers[i];
            out.push(l);
            if (ids.indexOf(l.id) < 0)
                continue;
            if (root.full(root.data.layers.length + fresh.length))
                break;
            var copy = Object.assign({}, l, { id: Studio.newId(taken), x: l.x + 0.03, y: l.y + 0.03 });
            if (l.group) {
                if (!groups[l.group])
                    groups[l.group] = Studio.newId(root.data.layers.map(x => x.group).concat(Object.keys(groups).map(g => groups[g])), "g");
                copy.group = groups[l.group];
            }
            taken.push(copy.id);
            fresh.push(copy.id);
            out.push(copy);
        }
        if (fresh.length === 0)
            return [];
        out = out.concat(root.data.layers.slice(out.length - fresh.length));
        root.commit(root.withFields(root.data, { layers: out }), "");
        root.selected = fresh;
        return fresh;
    }

    function move(id, toIndex) {
        if (!root.data)
            return;
        var layers = root.data.layers.slice();
        var from = layers.findIndex(l => l.id === id);
        var to = Math.round(Studio.clamp(toIndex, 0, layers.length - 1));
        if (from < 0 || from === to)
            return;
        var moved = layers.splice(from, 1)[0];
        layers.splice(to, 0, moved);
        root.commit(root.withFields(root.data, { layers: layers }), "");
    }

    function group(ids) {
        if (!root.data || !ids || ids.length < 2)
            return "";
        var g = Studio.newId(root.data.layers.map(l => l.group), "g");
        root.updateMany(ids, { group: g });
        return g;
    }

    // a group is dissolved whole, also its layers that were not picked
    function ungroup(ids) {
        if (!root.data || !ids)
            return;
        var groups = [];
        for (var i = 0; i < ids.length; i++) {
            var l = root.layer(ids[i]);
            if (l && l.group && groups.indexOf(l.group) < 0)
                groups.push(l.group);
        }
        if (groups.length === 0)
            return;
        root.updateMany(root.data.layers.filter(l => groups.indexOf(l.group) >= 0).map(l => l.id), { group: "" });
    }

    // palette, words and badge merge field by field; effects is replaced whole
    function setCard(patch, coalesceKey) {
        if (!root.data || !patch)
            return;
        var card = root.data.card || {};
        var next = Object.assign({}, card);
        for (var k in patch)
            next[k] = root.plainObject(patch[k]) && root.plainObject(card[k]) ? Object.assign({}, card[k], patch[k]) : patch[k];
        root.commit(root.withFields(root.data, { card: next }), coalesceKey || "");
    }

    function setPlane(name, patch, coalesceKey) {
        if (!root.data || !Studio.plane(name) || !patch)
            return;
        var planes = Object.assign({}, root.data.planes || {});
        planes[name] = Object.assign({}, planes[name] || {}, patch);
        root.commit(root.withFields(root.data, { planes: planes }), coalesceKey || "");
    }

    function setLoop(s, coalesceKey) {
        if (!root.data)
            return;
        var loop = Studio.snapLoop(s);
        if (loop !== root.data.loop)
            root.commit(root.withFields(root.data, { loop: loop }), coalesceKey || "");
    }

    function setName(name) {
        var n = String(name || "").trim().slice(0, Studio.LIMITS.name);
        if (!root.data || n === "" || n === root.data.name)
            return;
        root.commit(root.withFields(root.data, { name: n }), "name");
    }

    // decodes the picture into the project's assets and adds it as an image layer on plane;
    // callback(asset) gets the backend's answer, or null when it could not be added
    function importFile(path, callback, plane) {
        var done = callback || function () {};
        if (!root.data || root.projectId === "" || root.full(root.data.layers.length)) {
            done(null);
            return;
        }
        var file = String(path);
        if (file.indexOf("file://") === 0)
            file = decodeURIComponent(file.slice(7));
        var id = root.projectId;
        root.error = "";
        root.jobs++;
        Changes.run(["ryoku-hub", "studio", "import", id, file], function (ok, out, err) {
            root.jobs--;
            var res = null;
            if (ok) {
                try {
                    res = JSON.parse(out);
                } catch (e) {
                    res = null;
                }
            }
            if (!res || !res.asset) {
                root.error = root.explain(I18n.tr("That picture could not be added."), out, err);
                done(null);
                return;
            }
            if (id !== root.projectId || !root.data || root.full(root.data.layers.length)) {
                done(null);
                return;
            }
            var assets = Object.assign({}, root.data.assets || {});
            assets[res.asset] = {
                width: res.width,
                height: res.height,
                frames: res.frames,
                durations: res.durations || []
            };
            var withAssets = root.withFields(root.data, { assets: assets });
            var base = file.replace(/^.*\//, "").replace(/\.[^.]*$/, "");
            var made = root.makeLayer({ kind: "image", src: res.asset, plane: plane || "art0", name: base }, withAssets);
            root.commit(root.withFields(withAssets, { layers: withAssets.layers.concat([made]) }), "");
            root.selected = [made.id];
            done(res);
        }, { timeout: 120000 });
    }

    // brings what an outside site's Copy gave (or an emblem's page link) into the design: the
    // backend only parses the text and writes the pictures it holds, and the layers it answers
    // with land here as one undo step, grouped and selected. callback(result) gets the
    // backend's answer, or { ok: false, error, tooMany } in plain words
    function paste(text, plane, mode, callback) {
        var done = callback || function () {};
        var target = Studio.plane(plane) ? plane : "art0";
        if (!root.data || root.projectId === "") {
            done({ ok: false, error: I18n.tr("Open a design first."), tooMany: false });
            return;
        }
        if (root.full(root.data.layers.length)) {
            done({ ok: false, error: root.error, tooMany: true });
            return;
        }
        var id = root.projectId;
        root.jobs++;
        var p = root.writer.createObject(root, {
            command: ["ryoku-hub", "studio", "paste", id, "--plane", target, "--mode", mode || "auto"],
            input: String(text || "")
        });
        p.finished.connect(function (ok, out, err) {
            p.destroy();
            root.jobs--;
            var res = null;
            if (ok) {
                try {
                    res = JSON.parse(out);
                } catch (e) {
                    res = null;
                }
            }
            if (!root.plainObject(res) || res.ok !== true || !Array.isArray(res.layers)) {
                done({ ok: false, error: root.explain(I18n.tr("That could not be brought in."), out, err), tooMany: false });
                return;
            }
            if (id !== root.projectId || !root.data) {
                done({ ok: false, error: I18n.tr("The design changed before this arrived. Try again."), tooMany: false });
                return;
            }
            var count = root.data.layers.length + res.layers.length;
            if (count > Studio.LIMITS.layers) {
                done({
                    ok: false,
                    error: I18n.tr("This brings %1 layers and a design holds up to %2. Bring it in as one picture instead, or remove some layers first.")
                        .replace("%1", res.layers.length).replace("%2", Studio.LIMITS.layers),
                    tooMany: true
                });
                return;
            }
            var assets = Object.assign({}, root.data.assets || {});
            var given = root.plainObject(res.assets) ? res.assets : {};
            for (var name in given) {
                var info = given[name];
                if (!/^[0-9a-f]{16}\.(png|webp|svg)$/.test(name) || !root.plainObject(info) || !(info.width > 0) || !(info.height > 0))
                    continue;
                assets[name] = {
                    width: info.width,
                    height: info.height,
                    frames: info.frames > 0 ? info.frames : 1,
                    durations: Array.isArray(info.durations) ? info.durations : [0]
                };
            }
            var work = root.withFields(root.data, { assets: assets });
            var gid = res.layers.length > 1 ? Studio.newId(root.data.layers.map(l => l.group), "g") : "";
            var fresh = [];
            for (var i = 0; i < res.layers.length; i++) {
                if (!root.plainObject(res.layers[i]))
                    continue;
                var spec = Object.assign({}, res.layers[i]);
                if (spec.kind === "image" && !assets[spec.src])
                    continue;
                spec.plane = Studio.plane(spec.plane) ? spec.plane : target;
                spec.group = gid;
                var made = root.makeLayer(spec, work);
                work = root.withFields(work, { layers: work.layers.concat([made]) });
                fresh.push(made.id);
            }
            if (fresh.length === 0) {
                done({ ok: false, error: I18n.tr("Nothing in it could be drawn on the card."), tooMany: false });
                return;
            }
            root.commit(work, "");
            root.selected = fresh;
            done(res);
        });
        p.running = true;
    }

    // studio save reads the project on stdin; stdin closes once it is written
    property Component writer: Component {
        Process {
            id: p
            property string input: ""
            property bool didStart: false
            signal finished(bool ok, string out, string err)
            stdinEnabled: true
            stdout: StdioCollector { id: cout }
            stderr: StdioCollector { id: cerr }
            onStarted: {
                p.didStart = true;
                p.write(p.input);
                p.input = "";
                p.stdinEnabled = false;
            }
            onExited: (code, status) => p.finished(code === 0, cout.text, cerr.text)
            // a program that cannot start reports no exit, only that it stopped running
            onRunningChanged: {
                if (!p.running && !p.didStart)
                    p.finished(false, "", Changes.missingText(String(p.command[0])));
            }
        }
    }
}
