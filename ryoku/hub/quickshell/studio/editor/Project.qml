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
    // Media stays out of project.json, layer history and editable archives.
    property var video: null
    property bool videoLoading: false
    property bool videoFailed: false
    property int videoRequest: 0
    function refreshVideo(value) {
        if (!arguments.length) {
            root.loadVideo();
            return;
        }
        ++root.videoRequest;
        root.videoLoading = false;
        root.videoFailed = false;
        root.video = value || null;
    }
    function loadVideo(done) {
        const id = root.projectId;
        if (!id)
            return;
        const request = ++root.videoRequest;
        root.videoLoading = true;
        Changes.run(["ryoku-hub", "studio", "video", "get", id], (ok, out, err) => {
            if (id !== root.projectId || request !== root.videoRequest) {
                if (done)
                    done(false);
                return;
            }
            let data = null;
            try { data = ok && JSON.parse(out); } catch (_) {}
            const gone = !ok && root.backendReason(out, err) === "this project no longer exists";
            // A video deleted with its design still blocks sharing; a design without one was only deleted.
            root.videoFailed = !data && (!gone || root.videoFailed || !!root.video);
            root.video = data?.revision ? data : null;
            root.videoLoading = false;
            if (gone) {
                // as a save that finds the folder gone: the draft can only become a new design
                root.autosave.stop();
                root.conflict = true;
                root.deleted = true;
                root.dirty = true;
                root.error = root.explain("", out, err);
            } else if (!data)
                root.error = I18n.tr("The saved video could not be verified. Choose a replacement before sharing.");
            if (done)
                done(!!data);
        }, {timeout: 15000});
    }
    property var selected: []
    // Editor views only, never part of a wearable or shared project.
    property bool previewBack: false
    property bool previewPin: false
    readonly property bool canUndo: root.undoStack.length > 0
    readonly property bool canRedo: root.redoStack.length > 0
    property bool busy: root.jobs > 0
    property string error: ""
    property bool dirty: false
    property bool saving: false

    readonly property string projectsDir: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/card-studio/projects"
    readonly property string dir: root.projectId === "" ? "" : root.projectsDir + "/" + root.projectId

    property int jobs: 0
    // pictures on their way in: a big photo takes some seconds
    property int arriving: 0
    property var undoStack: []
    property var redoStack: []
    // a drag sends many updates with one key; they make one undo step while they keep coming
    property string lastKey: ""
    property real lastAt: 0
    property bool saveAgain: false
    property var flushWaiters: []

    // what the project's file held when this window last read or wrote it
    property string diskSum: ""
    property string outsideSum: ""
    property bool conflict: false
    // the project's folder went while this draft was open; only a copy keeps it
    property bool deleted: false

    signal layersChanged()
    signal saved(bool ok)

    // Outside edits become one undo step when the draft is clean.
    // While it is dirty, only the save response can advance its base.
    property FileView watcher: FileView {
        path: root.dir === "" ? "" : root.dir + "/project.json"
        // A render uses one project revision from its first frame to its last.
        watchChanges: !Quickshell.env("RYOKU_STUDIO_JOB")
        printErrors: false
        onFileChanged: {
            reload();
            if (!root.saving && !root.videoLoading)
                root.refreshVideo();
        }
        onLoaded: root.takeOutside(text())
    }
    function takeOutside(written) {
        var sum = Qt.md5(written);
        if (!root.data || sum === root.diskSum || !root.watcher.watchChanges)
            return;
        if (root.dirty || root.saving || root.jobs > 0 || root.conflict) {
            root.outsideSum = sum;
            return;
        }
        if (root.diskSum === "") {
            root.diskSum = sum;
            return;
        }
        var next = null;
        try {
            next = JSON.parse(written);
        } catch (e) {
            return;
        }
        if (!root.plainObject(next) || !Array.isArray(next.layers) || !root.plainObject(next.card))
            return;
        root.diskSum = sum;
        root.outsideSum = "";
        next.assets = root.plainObject(next.assets) ? next.assets : {};
        root.undoStack = root.undoStack.concat([root.data]).slice(-Studio.LIMITS.undo);
        root.redoStack = [];
        root.lastKey = "";
        root.data = next;
        root.selected = root.selected.filter(id => !!root.layer(id));
        root.layersChanged();
    }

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
        if (why === "busy")
            return I18n.tr("This design is already being packed. Wait for it to finish and try again.");
        if (why === "changed")
            return I18n.tr("The design changed while it was being drawn. Try again with the latest version.");
        if (why === "conflict")
            return I18n.tr("Someone else saved this design. Your changes are still here. Save a copy or reload their version.");
        if (why === "this project no longer exists")
            return I18n.tr("This design was deleted elsewhere. Your changes are still here. Save them as a new design.");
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

    function load(id, done, history) {
        root.error = "";
        root.jobs++;
        var draft = root.data;
        Changes.run(["ryoku-hub", "studio", "load", id, "--with-base"], function (ok, out, err) {
            var parsed = null;
            var revision = "";
            if (ok && draft === root.data) {
                try {
                    var result = JSON.parse(out);
                    parsed = result.project;
                    revision = result.md5;
                } catch (e) {
                    parsed = null;
                }
            }
            if (!revision || !root.plainObject(parsed) || !Array.isArray(parsed.layers)) {
                root.jobs--;
                root.error = root.explain(I18n.tr("This project could not be opened."), out, err);
                if (done)
                    done(false);
                return;
            }
            if (!root.plainObject(parsed.assets))
                parsed.assets = {};
            root.autosave.stop();
            root.diskSum = revision;
            root.outsideSum = "";
            root.conflict = false;
            root.deleted = false;
            root.previewBack = false;
            root.previewPin = false;
            root.video = null;
            root.projectId = id;
            root.data = parsed;
            root.selected = [];
            root.undoStack = history || [];
            root.redoStack = [];
            root.lastKey = "";
            root.dirty = false;
            root.watcher.reload();
            root.layersChanged();
            // Only initial load owns an editor job. A watcher recheck after
            // saving still gates exports but must leave the assistant usable.
            root.loadVideo(verified => {
                root.jobDone();
                if (done)
                    done(verified);
            });
        }, { timeout: 15000 });
    }

    function save(asCopy) {
        if (!root.data || root.projectId === "" || (root.conflict && !asCopy))
            return;
        root.autosave.stop();
        if (root.saving) {
            root.saveAgain = true;
            return;
        }
        var snapshot = root.data;
        var id = root.projectId;
        root.saving = true;
        var args = ["ryoku-hub", "studio", "save", id];
        if (asCopy)
            args.push("--copy");
        else if (root.diskSum)
            args.push("--base", root.diskSum);
        var p = root.writer.createObject(root, {
            command: args,
            input: JSON.stringify(snapshot)
        });
        p.finished.connect(function (ok, out, err) {
            p.destroy();
            root.saving = false;
            var res = null;
            try { res = JSON.parse(out); } catch (e) {}
            ok = !!(ok && id === root.projectId && res && res.md5 && (!asCopy || res.id));
            if (!ok && id === root.projectId && res && res.error === "conflict" && res.md5 === root.diskSum) {
                // the disk holds this window's own newer write (a QML import)
                root.saveAgain = false;
                root.save();
                return;
            }
            if (ok) {
                root.diskSum = res.md5;
                root.outsideSum = "";
                root.conflict = false;
                root.deleted = false;
                if (asCopy) {
                    root.projectId = res.id;
                    // the copy's video: carried with its own path, or dropped
                    root.loadVideo();
                }
                root.dirty = snapshot !== root.data;
                root.error = "";
                const missing = asCopy && res.dropped?.length
                    ? I18n.tr("Some files were missing from the copy: %1").replace("%1", res.dropped.join(", ")) : "";
                if (missing && !root.dirty) {
                    root.load(res.id, loaded => {
                        if (loaded)
                            root.error = missing;
                    });
                } else if (missing) {
                    // Edits made during the copy are saved into it now and the notice follows,
                    // so that save cannot clear it.
                    root.flushWaiters = root.flushWaiters.concat([saved => {
                        if (saved)
                            root.error = missing;
                    }]);
                } else if (root.dirty) {
                    root.autosave.restart();
                }
                root.watcher.reload();
            } else {
                if (res && (res.error === "conflict" || res.error === "this project no longer exists")) {
                    root.autosave.stop();
                    root.outsideSum = res.md5 || root.outsideSum;
                    root.conflict = true;
                    root.deleted = res.error !== "conflict";
                    root.dirty = true;
                }
                root.error = root.explain(I18n.tr("Your changes could not be saved."), out, err);
            }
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
        if (root.conflict) {
            done(false);
            return;
        }
        if (!root.dirty && !root.saving) {
            done(true);
            return;
        }
        root.flushWaiters = root.flushWaiters.concat([done]);
        if (!root.saving)
            root.save();
    }

    // Reload theirs keeps this draft one Undo away, as an outside edit does,
    // from the moment theirs shows and whatever the video check says
    function reloadTheirs() {
        root.load(root.projectId, null, root.undoStack.concat([root.data]).slice(-Studio.LIMITS.undo));
    }

    // a write of this window's own moves the base it was made on; a conflict
    // with exactly that write was never someone else's
    function ownWrite(base, md5) {
        if (!base || base !== root.diskSum)
            return;
        root.diskSum = md5;
        if (root.conflict && root.outsideSum === md5) {
            root.conflict = false;
            root.outsideSum = "";
            root.error = "";
        }
    }

    // an outside write that came during a job is taken once it ends, so it
    // becomes one undo step under the job's result instead of a conflict
    function jobDone() {
        root.jobs--;
        if (root.jobs === 0 && root.outsideSum !== "")
            root.takeOutside(root.watcher.text());
    }

    function touched(layersMoved) {
        root.dirty = true;
        if (!root.conflict)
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
        if (layersMoved && next.layers.some(l => !!l.parentPart))
            next = root.withFields(next, { layers: Studio.releaseParts(next.layers) });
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

    // a new design starts with nothing to undo: what the studio did to make it is not the person's
    function forgetHistory() {
        root.undoStack = [];
        root.redoStack = [];
        root.lastKey = "";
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
        if (kind === "path")
            return I18n.tr("Drawing");
        if (kind === "qml")
            return String(spec.src || "").replace(/\.qml$/, "");
        return kind === "icon" ? I18n.tr("Icon") : I18n.tr("Shape");
    }

    // a picture keeps its own proportions inside the plane, at most 0.6 of its height and 0.8 of its width
    function defaultSize(kind, src, plane, data) {
        if (kind === "text")
            return { w: 0.6, h: 0.16 };
        if (kind === "qml")
            return { w: 1, h: 1 };
        var info = kind === "image" && data.assets ? data.assets[src] : { width: 1, height: 1 };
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
        var kind = ["shape", "icon", "image", "text", "path", "qml"].indexOf(s.kind) >= 0 ? s.kind : "shape";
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
            color: kind === "image" || kind === "qml" ? "" : data.card.palette.ink,
            outline: { width: 0, color: "#000000" },
            mirror: false,
            visible: true,
            locked: false,
            group: "",
            motion: []
        };
        Object.keys(s).forEach(k => {
            if (k !== "id" && k !== "kind" && k !== "plane" && k !== "name" && s[k] !== undefined)
                out[k] = s[k];
        });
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
        // a part patched field by field keeps its others; null takes it off
        ["fill", "shadow", "adjust"].forEach(part => {
            if (root.plainObject(patch[part]))
                next[part] = Object.assign({}, Studio.PARTS[part], layer[part] || {}, patch[part]);
            if (next[part] && next[part].color === "accent")
                next[part] = Object.assign({}, next[part], { color: root.data.card.palette.accent });
        });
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

    // copies sit just above their originals, offset a little so they can be told apart; a copied
    // group becomes a new group
    function duplicate(ids, offset) {
        if (!root.data || !ids || ids.length === 0)
            return [];
        var by = offset === undefined ? 0.03 : offset;
        var taken = root.data.layers.map(l => l.id);
        var groups = {}, links = {};
        var out = [];
        var fresh = [];
        for (var i = 0; i < root.data.layers.length; i++) {
            var l = root.data.layers[i];
            out.push(l);
            if (ids.indexOf(l.id) < 0)
                continue;
            if (root.full(root.data.layers.length + fresh.length))
                break;
            var copy = Object.assign({}, l, { id: Studio.newId(taken), x: l.x + by, y: l.y + by });
            if (l.group) {
                if (!groups[l.group])
                    groups[l.group] = Studio.newId(root.data.layers.map(x => x.group).concat(Object.keys(groups).map(g => groups[g])), "g");
                copy.group = groups[l.group];
            }
            links[l.id] = copy.id;
            taken.push(copy.id);
            fresh.push(copy.id);
            out.push(copy);
        }
        if (fresh.length === 0)
            return [];
        out.forEach(l => {
            if (fresh.includes(l.id) && links[l.parentPart])
                l.parentPart = links[l.parentPart];
        });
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

    // restacks layers within their planes: "front", "back", "forward" or "backward". The chosen
    // layers keep their own order, and every other plane its places in the list
    function order(ids, how) {
        if (!root.data || !ids || ids.length === 0)
            return;
        var layers = root.data.layers.slice();
        Studio.planes.forEach(plane => {
            var slots = [];
            layers.forEach((l, i) => { if (l.plane === plane) slots.push(i); });
            var sorted = Studio.reorder(slots.map(i => layers[i]), ids, how);
            slots.forEach((at, i) => layers[at] = sorted[i]);
        });
        if (layers.some((l, i) => l !== root.data.layers[i]))
            root.commit(root.withFields(root.data, { layers: layers }), "");
    }

    // the art plane a new layer joins: the front one in use that draws its layers as they are
    function homePlane() {
        if (root.data.card.sticker && root.data.card.sticker.enabled)
            return "frame";
        for (var i = 3; i > 0; i--) {
            var name = "art" + i, plane = root.data.planes[name] || {};
            if ((plane.blend || "normal") === "normal" && root.data.layers.some(l => l.plane === name && l.visible))
                return name;
        }
        return "art0";
    }

    // layers copied in this design or another: pasted a little aside, as one Undo step. Pictures
    // and QML stay with the project they were added to, so those only paste where it has them
    function pasteLayers(specs) {
        if (!root.data || !Array.isArray(specs) || root.full(root.data.layers.length + specs.length - 1))
            return 0;
        var work = root.data, fresh = [], groups = {}, links = {};
        specs.forEach(spec => {
            if (!root.plainObject(spec) || spec.kind === "image" && !(work.assets || {})[spec.src] || spec.kind === "qml" && !(work.qml || {})[spec.src])
                return;
            var aside = work.layers.some(l => l.x === spec.x && l.y === spec.y) ? 0.03 : 0;
            if (spec.group && !groups[spec.group])
                groups[spec.group] = Studio.newId(work.layers.map(l => l.group).concat(Object.keys(groups).map(g => groups[g])), "g");
            var made = root.makeLayer(Object.assign({}, spec, { x: spec.x + aside, y: spec.y + aside, group: groups[spec.group] || "" }), work);
            work = root.withFields(work, { layers: work.layers.concat([made]) });
            links[spec.id] = made.id;
            fresh.push(made.id);
        });
        if (fresh.length > 0) {
            work.layers.forEach(l => {
                if (fresh.includes(l.id) && l.parentPart)
                    l.parentPart = links[l.parentPart] || "";
            });
            root.commit(work, "");
            root.selected = fresh;
        }
        return fresh.length;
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
        root.commit(root.withFields(root.data, { card: root.mergedCard(patch) }), coalesceKey || "");
    }

    function mergedCard(patch) {
        var card = root.data.card || {};
        var next = Object.assign({}, card);
        for (var k in patch)
            next[k] = root.plainObject(patch[k]) && root.plainObject(card[k]) ? Object.assign({}, card[k], patch[k]) : patch[k];
        return next;
    }

    // depth and cloud run with --patch: they answer the layers to add after the
    // one to hide, picture entries and card fields, and never write the project.
    // One undo step here, saved against this window's base like any edit
    function applyPatch(id, out) {
        var res = null;
        try {
            res = JSON.parse(out);
        } catch (e) {
        }
        if (id !== root.projectId || !root.data || !root.plainObject(res))
            return false;
        var fresh = Array.isArray(res.layers) ? res.layers : [];
        var layers = root.data.layers.slice();
        var at = res.hide ? layers.findIndex(l => l.id === res.hide) : layers.length - 1;
        if (res.hide && at < 0 || layers.length + fresh.length > Studio.LIMITS.layers)
            return false;
        if (res.hide)
            layers[at] = Object.assign({}, layers[at], { visible: false });
        var work = root.withFields(root.data, {
            card: root.mergedCard(root.plainObject(res.card) ? res.card : {}),
            assets: Object.assign({}, root.data.assets, root.plainObject(res.assets) ? res.assets : {})
        });
        for (var i = 0; i < fresh.length; i++)
            layers.splice(at + 1 + i, 0, root.makeLayer(fresh[i], root.withFields(work, { layers: layers })));
        root.commit(root.withFields(work, { layers: layers }), "");
        return true;
    }

    // a ready set of colours; effects wearing the old accent follow it
    function setPalette(palette) {
        var was = root.data.card.palette.accent;
        var effects = (root.data.card.effects || []).map(e => e.color === was ? Object.assign({}, e, { color: palette.accent }) : e);
        var badge = root.data.card.badge.accent === was ? { accent: palette.accent } : {};
        var layers = root.data.layers.map(l => {
            var role = ["ink", "accent", "plate", "rim"].find(r => root.data.card.palette[r] === l.color);
            return role ? Object.assign({}, l, { color: palette[role] }) : l;
        });
        var card = Object.assign({}, root.data.card, { palette: palette, effects: effects, badge: Object.assign({}, root.data.card.badge, badge) });
        root.commit(root.withFields(root.data, { card: card, layers: layers }), "");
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

    // brings a file into the project and adds it as a layer: a picture, decoded, or the reader's
    // own QML, copied and run on this machine only. `at` may hold the plane and the centre for
    // it; callback(answer) gets the backend's answer, or null when it could not be added
    function importFile(path, callback, at, cover) {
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
        // drawings stay sharp at any size, so an SVG comes in as pasted markup does
        if (/\.svg$/i.test(file)) {
            Changes.run(["cat", "--", file], function (ok, out, err) {
                root.jobDone();
                if (!ok) {
                    root.error = root.explain(I18n.tr("That file could not be added."), "", err);
                    done(null);
                    return;
                }
                root.paste(out, at && at.plane || root.homePlane(), "picture", function (res) {
                    if (res.ok === false)
                        root.error = res.error;
                    else if (at && at.x !== undefined)
                        root.update(root.selected[0], { x: at.x, y: at.y }, "import");
                    done(res.ok === false ? null : res);
                });
            }, { timeout: 15000 });
            return;
        }
        var args = ["ryoku-hub", "studio", "import", id, file];
        const picture = !/\.qml$/i.test(file);
        if (picture) {
            args.push("--file-only");
            root.arriving++;
        }
        Changes.run(args, function (ok, out, err) {
            var res = null;
            if (ok) {
                try {
                    res = JSON.parse(out);
                } catch (e) {
                    res = null;
                }
            }
            if (res && res.qml && id === root.projectId)
                root.ownWrite(res.base, res.md5);
            if (picture)
                root.arriving--;
            root.jobDone();
            if (!res || !res.asset && !res.qml) {
                root.error = root.explain(I18n.tr("That file could not be added."), out, err);
                done(null);
                return;
            }
            if (id !== root.projectId || !root.data || root.full(root.data.layers.length)) {
                done(null);
                return;
            }
            root.place(res, file, at, cover);
            done(res);
        }, { timeout: 120000 });
    }
    // the layer for a file the design already holds; res is the backend's answer for it
    function place(res, file, at, cover) {
        var withFile = res.qml ? root.withQml(res) : root.withPicture(res);
        var base = file.replace(/^.*\//, "").replace(/\.[^.]*$/, "");
        const layout = cover && res.asset ? Studio.framePicture(at.plane, res, true) : {};
        var made = root.makeLayer(Object.assign({ plane: root.homePlane(), name: base }, at || {}, layout,
            res.qml ? { kind: "qml", src: res.qml } : { kind: "image", src: res.asset }), withFile);
        root.commit(root.withFields(withFile, { layers: withFile.layers.concat([made]) }), "");
        root.selected = [made.id];
    }
    function withPicture(res) {
        var assets = Object.assign({}, root.data.assets || {});
        assets[res.asset] = { width: res.width, height: res.height, frames: res.frames, durations: res.durations || [] };
        return root.withFields(root.data, { assets: assets });
    }
    function withQml(res) {
        var files = Object.assign({}, root.data.qml || {});
        files[res.qml] = res.version;
        return root.withFields(root.data, { qml: files });
    }
    // the QML file that draws the card's face, "" for Ryoku's own
    function setFace(name) {
        if (root.data && (root.data.face || "") !== name)
            root.commit(root.withFields(root.data, { face: name }), "");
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
            root.jobDone();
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
