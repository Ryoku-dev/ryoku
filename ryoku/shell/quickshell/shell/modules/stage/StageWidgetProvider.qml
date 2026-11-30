pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import stage
import stage.modules.common as StageIsland
import "Singletons" as StageCfg
import "../desktop/Singletons" as WidgetStore
import "../visualizer/Singletons" as VizCfg
import Ryoku.Ui.Singletons

// The Stage Editor's store bridge: Ryoku's real desktop widgets, seen through
// the ported chrome's own widget API. The chrome (stage.modules.common.Config)
// reads its catalogue, counts and placements through this object instead of
// its island store, so the toolbar edits the desktop the user actually has:
// widgets.json for the built-ins and hosted faces, plugins.json (through the
// place tool) for plugin tiles, and the visualizer's own config for the bar.
//
// One per editing screen, owned by that screen's Desktop; the chrome installs
// it while the mode frames that monitor and drops it on the way out.
Scope {
    id: root

    // The output whose widget fork this provider reads and writes.
    property string monitor: ""
    // The roster rows, in the chrome's row shape: {id, label, icon, enabled,
    // group}. Fed from Desktop.addItems, so the catalogue is exactly what the
    // desktop can place, and stays reactive with it.
    property var rows: []
    // The plugin place tool (dev checkout or installed path).
    property string placeTool: "ryoku-plugins-place"
    // Ryoku's live wallpaper, mirrored into the chrome's read path so the
    // folder browser and the colour previews start from what the desktop
    // actually shows (the picks themselves flow back through the shim).
    property string wallpaperPath: ""

    // ── The chrome's view ────────────────────────────────────────────────────

    // The catalogue, in the drawer's row shape.
    readonly property var catalogue: {
        const out = [];
        for (const r of root.rows)
            out.push({ widgetId: r.id, name: r.label, icon: r.icon,
                category: r.group === "" ? "Ryoku" : r.group, description: "" });
        return out;
    }

    // The placed widgets, in the island's entry shape (Ryoku widgets are
    // singletons: one entry, id == widgetId).
    readonly property var activeWidgets: {
        const out = [];
        for (const r of root.rows)
            if (r.enabled)
                out.push({ id: r.id, widgetId: r.id });
        return out;
    }

    // The drop grid, from Ryoku's own stage settings.
    readonly property bool snapEnabled: StageCfg.Config.editGridSnap
    readonly property real gridSize: StageCfg.Config.editGridSize
    function toggleSnap() {
        StageCfg.Config.toggleEditGridSnap();
    }

    function count(widgetId) {
        for (const r of root.rows)
            if (r.id === widgetId)
                return r.enabled ? 1 : 0;
        return 0;
    }
    readonly property var inspectingRow: {
        const id = StageCfg.StageSession.inspecting;
        for (const row of root.rows || [])
            if (row.id === id)
                return row;
        return null;
    }
    readonly property string inspectingLabel: root.inspectingRow && root.inspectingRow.label
        ? root.inspectingRow.label : I18n.tr("Widget")
    readonly property string inspectingIcon: root.inspectingRow && root.inspectingRow.icon
        ? root.inspectingRow.icon : "widgets"

    // Scene leads the toolbar and carries the wallpaper's state as its badge;
    // Visualizer follows the built-ins. Widget settings uses the same provider
    // path but stays hidden until a selected frame hands off to it.
    readonly property var extraSections: [
        {
            "section": "widget",
            "label": root.inspectingLabel,
            "icon": root.inspectingIcon,
            "tooltip": I18n.tr("Tune the selected widget"),
            "intro": "",
            "hidden": true,
            "back": StageCfg.StageSession.inspectingBack || "widgets",
            "page": widgetPage
        },
        {
            "section": "depth",
            "label": I18n.tr("Scene"),
            "icon": "deployed_code",
            "lead": true,
            "signature": true,
            "badge": root.scene.mode === "off" || root.scene.video ? null : root.scene.status,
            "tooltip": I18n.tr("Bring the wallpaper to life: Depth, Parallax or Spatial"),
            "intro": I18n.tr("Give this wallpaper depth. Cut its subject out so widgets sit behind it, let the cut drift, or turn the picture into a 3D scene."),
            "page": depthPage
        },
        {
            "section": "visualizer",
            "label": I18n.tr("Visualizer"),
            "icon": "graphic_eq",
            "tooltip": I18n.tr("The audio visualizer: look, place, colour and motion"),
            "intro": I18n.tr("Pick a look, then drag it on the desktop: its corner sizes it and the dot turns it."),
            "page": visualizerPage
        }
    ]

    // X-ray opens the scene into its planes over the card. A video wallpaper
    // has no pictures to open.
    readonly property bool xrayAvailable: root.wallpaperPath !== "" && !root.scene.video
    readonly property bool xray: StageCfg.StageSession.xray && root.xrayAvailable
    function setXray(on) {
        StageCfg.StageSession.xray = on === true;
    }

    // The chrome builds these over and under the card it frames.
    readonly property Component stripComponent: Component {
        StageStrip {
            provider: root
        }
    }
    readonly property Component xrayComponent: Component {
        StageXray {
            provider: root
        }
    }
    readonly property size screenSize: {
        const scr = root._screen();
        return scr ? Qt.size(scr.width, scr.height) : Qt.size(1920, 1080);
    }
    Component {
        id: widgetPage
        StageWidgetPage {}
    }
    Component {
        id: visualizerPage
        StageVisualizerPage {}
    }
    Component {
        id: depthPage
        StageDepthPage {}
    }

    // ── The scene, and each widget's place in it ─────────────────────────────

    // The wallpaper's scene: one object the toolbar, the Scene page, the stage
    // strip and X-ray all read.
    readonly property StageScene scene: StageScene {
        wall: root.wallpaperPath
    }

    // Screen rectangles of the placed widgets, published by the desktop's
    // frames while composing: X-ray draws widgets it does not host from these.
    property var rects: ({})
    // A batch of { id: box } in one copy of the map, so a group drag costs
    // one change per event rather than one per widget.
    function publishRects(boxes) {
        let next = null;
        for (const key in boxes) {
            const box = boxes[key];
            const old = (next || root.rects)[key];
            if (old && old.x === box.x && old.y === box.y && old.width === box.width && old.height === box.height)
                continue;
            if (!next)
                next = Object.assign({}, root.rects);
            next[key] = { x: box.x, y: box.y, width: box.width, height: box.height };
        }
        if (next)
            root.rects = next;
    }
    function forgetRect(id) {
        const key = "" + id;
        if (!root.rects[key])
            return;
        const next = Object.assign({}, root.rects);
        delete next[key];
        root.rects = next;
    }

    readonly property var placedRows: root.rows.filter(row => row.enabled && row.id !== "visualizer")
    // Every placed stage id, visualizer instances last.
    readonly property var placedIds: {
        const ids = root.placedRows.map(row => row.id);
        if (VizCfg.Config.enabled)
            for (let i = 0; i < VizCfg.Config.count; ++i)
                ids.push("visualizer:" + VizCfg.Config.idAt(i));
        return ids;
    }

    function rowFor(id) {
        for (const row of root.rows)
            if (row.id === id)
                return row;
        return null;
    }

    // One name, glyph and settings route per stage id, for every surface that
    // shows placed widgets: the strip, X-ray, the context bar and the drawer.
    function labelFor(id) {
        const text = "" + id;
        if (text.indexOf("visualizer:") === 0) {
            const index = VizCfg.Config.indexOfId(text.slice(11));
            return VizCfg.Config.count > 1
                ? I18n.tr("Visualizer %1").arg(VizCfg.Config.labelAt(index)) : I18n.tr("Visualizer");
        }
        const row = root.rowFor(text);
        return row ? I18n.tr(String(row.label)) : text;
    }
    function glyphFor(id) {
        if (("" + id).indexOf("visualizer") === 0)
            return "graphic_eq";
        const row = root.rowFor("" + id);
        return row && row.icon ? String(row.icon) : "widgets";
    }
    readonly property string selectedId: StageCfg.StageSession.selected
    function select(id) {
        StageCfg.StageSession.select("" + id);
    }
    // A widget's settings take the drawer; a visualizer opens its own
    // catalogue on that instance.
    function openSettings(id) {
        const text = "" + id;
        StageCfg.StageSession.select(text);
        if (text.indexOf("visualizer:") === 0) {
            VizCfg.Config.setActive(text.slice(11));
            StageCfg.StageSession.openSection("visualizer");
            return;
        }
        const current = GlobalStates.editDrawerSection;
        if (current !== "widget")
            StageCfg.StageSession.inspectingBack = current || "widgets";
        StageCfg.StageSession.inspecting = text;
        StageCfg.StageSession.openSection("widget");
    }
    // Where a placed widget sits in the scene, in a word or two.
    function placeNoteFor(id) {
        if (root.scene.cutMode)
            return root.isFront(id) ? I18n.tr("In front") : I18n.tr("Behind");
        if (root.scene.mode === "spatial" && ("" + id).indexOf("visualizer") !== 0)
            return I18n.tr("Depth %1%").arg(Math.round(root.wallDepth(id) * 100));
        return "";
    }

    // The front list keys plugins by their bare id.
    function liftId(id) {
        const text = "" + id;
        return text.indexOf("plugin:") === 0 ? text.slice(7) : text;
    }
    // The visualizer stays between the backdrop and the cut by design.
    function canLift(id) {
        return root.scene.cutMode && ("" + id).indexOf("visualizer") !== 0;
    }
    function isFront(id) {
        return root.scene.cutMode && StageCfg.Config.isFront(root.scene.mode, root.liftId(id));
    }
    function setFront(ids, front) {
        const mode = root.scene.mode;
        const changed = (Array.isArray(ids) ? ids : [ids])
            .filter(id => root.canLift(id))
            .map(id => root.liftId(id))
            .filter(key => StageCfg.Config.isFront(mode, key) !== front);
        if (changed.length === 0)
            return;
        const apply = on => {
            for (const key of changed)
                StageCfg.Config.setFront(mode, key, on);
        };
        apply(front);
        GlobalStates.editHistoryPush({
            "undo": () => apply(!front),
            "redo": () => apply(front)
        });
    }

    // Spatial depth, 0 far to 1 near: a slider previews live and one release
    // records one undo step.
    function pluginPlacementFor(id) {
        if (("" + id).indexOf("plugin:") !== 0)
            return null;
        const pluginId = ("" + id).slice(7);
        const entry = (WidgetStore.Registry.allPlugins || []).find(candidate => candidate.id === pluginId);
        return entry && entry.placement ? entry.placement : null;
    }
    function applyPluginPlacement(id, placement, key, value) {
        if (!placement)
            return;
        const desktop = placement.desktopWidget || ({});
        const x = desktop.x !== undefined ? desktop.x : 80;
        const y = desktop.y !== undefined ? desktop.y : 80;
        const scale = key === "scale" ? value : (desktop.scale !== undefined ? desktop.scale : 0.85);
        const locked = key === "locked" ? value : desktop.locked === true;
        const opacity = desktop.opacity !== undefined ? desktop.opacity : 1;
        const depth = key === "depth" ? value
            : (desktop.depth !== undefined ? desktop.depth : "");
        root.enqueue([root.placeTool, ("" + id).slice(7), "desktopWidget",
            "" + x, "" + y, "" + scale, "" + locked, "" + opacity,
            depth === "" ? "" : "" + depth]);
    }
    property string _depthTarget: ""
    property real _depthBefore: 0.5
    property real _depthAfter: 0.5
    property var _depthPlacement: null
    function wallDepth(id) {
        const key = "" + id;
        if (root._depthTarget === key)
            return root._depthAfter;
        const placement = root.pluginPlacementFor(key);
        if (placement) {
            const desktop = placement.desktopWidget || ({});
            return Number(desktop.depth !== undefined ? desktop.depth : 0.5);
        }
        return WidgetStore.Config.widgetDepth(key, root.monitor);
    }
    function setWallDepth(id, value) {
        const key = "" + id;
        const clamped = Math.max(0, Math.min(1, value));
        if (root._depthTarget !== key) {
            root.finishWallDepth();
            root._depthBefore = root.wallDepth(key);
            root._depthTarget = key;
            root._depthAfter = root._depthBefore;
            const placement = root.pluginPlacementFor(key);
            root._depthPlacement = placement ? JSON.parse(JSON.stringify(placement)) : null;
        }
        root._depthAfter = clamped;
        if (root._depthPlacement)
            root.applyPluginPlacement(key, root._depthPlacement, "depth", clamped);
        else
            WidgetStore.Config.setWidgetDepth(root.monitor, key, clamped);
        depthCommit.restart();
    }
    function finishWallDepth() {
        if (root._depthTarget === "")
            return;
        depthCommit.stop();
        const id = root._depthTarget;
        const before = root._depthBefore;
        const after = root._depthAfter;
        const snap = root._depthPlacement;
        const monitor = root.monitor;
        root._depthTarget = "";
        root._depthPlacement = null;
        if (Math.abs(after - before) < 0.001)
            return;
        const write = value => {
            if (snap)
                root.applyPluginPlacement(id, snap, "depth", value);
            else
                WidgetStore.Config.setWidgetDepth(monitor, id, value);
        };
        GlobalStates.editHistoryPush({
            "undo": () => write(before),
            "redo": () => write(after)
        });
    }
    Timer {
        id: depthCommit
        interval: 180
        onTriggered: root.finishWallDepth()
    }

    // ── Writers ──────────────────────────────────────────────────────────────

    // Enable a widget, optionally at a drop point, and record the walk-back:
    // the undo of an add is the state before it (a disable, or the old
    // placement a re-add moved), the redo is the same write again. Ryoku's
    // built-ins and hosted faces place through widgets.json (anchor "free" +
    // x/y); plugin tiles through the place tool; the visualizer owns its own
    // placement and is only switched on here. The new widget comes selected,
    // so its context bar is already there to move, size or lift it.
    function addWidget(widgetId, x, y, monitorName) {
        const before = root.snapshot(widgetId);
        root._applyAdd(widgetId, x, y);
        GlobalStates.editHistoryPush({
            "undo": () => root.restore(widgetId, before),
            "redo": () => root._applyAdd(widgetId, x, y)
        });
        if (widgetId !== "visualizer")
            root.select(widgetId);
        return widgetId;
    }

    function _applyAdd(widgetId, x, y) {
        const store = WidgetStore.Config;
        if (widgetId.indexOf("plugin:") === 0) {
            const pid = widgetId.slice(7);
            // A plugin draws on one host at a time, and the desktop draws only
            // the desktopWidget one: a store plugin that also offers a bar
            // glyph arrives on the bar host and would stay there, invisible.
            // QS Bar's own add claims topbarGlyph the same way.
            root.enqueue([root.placeTool, pid, "host", "desktopWidget"]);
            root.enqueue([root.placeTool, pid, "enabled", "true"]);
            if (x !== undefined && y !== undefined)
                root.enqueue([root.placeTool, pid, "desktopWidget", "" + Math.round(x), "" + Math.round(y)]);
            return;
        }
        if (widgetId === "visualizer") {
            VizCfg.Config.setEnabled(true);
            // A drop places the look's centre where the pointer let go, the same
            // way a built-in lands under the cursor: the visualiser box is
            // fractions of the monitor, so the chrome's pixel point converts here.
            if (x !== undefined && y !== undefined)
                root.placeVisualizerAt(x, y);
            return;
        }
        if (x === undefined || y === undefined) {
            store.setFor(root.monitor, widgetId + "Enabled", true);
            return;
        }
        const patch = {};
        patch[widgetId + "Enabled"] = true;
        patch[widgetId + "Anchor"] = "free";
        patch[widgetId + "X"] = Math.round(x);
        patch[widgetId + "Y"] = Math.round(y);
        store.setManyFor(root.monitor, patch);
    }

    function addVisualizer() {
        const v = VizCfg.Config;
        if (v.count >= v.maxVisualizers)
            return "";
        const wasEnabled = v.enabled;
        const stableId = v.addVisualizer();
        if (!stableId)
            return "";
        v.setEnabled(true);
        const id = "visualizer:" + stableId;
        const after = root.snapshot(id);
        GlobalStates.editHistoryPush({
            "undo": () => {
                root.restore(id, null);
                if (!wasEnabled)
                    v.setEnabled(false);
            },
            "redo": () => root.restore(id, after)
        });
        root.select(id);
        return stableId;
    }

    // The drop point is the widget's top-left in screen px; the visualiser has
    // no top-left to keep (it is a centred box), so the box centre lands there
    // and the store's own clamp keeps it on screen.
    function placeVisualizerAt(px, py) {
        const scr = root._screen();
        if (!scr)
            return;
        const v = VizCfg.Config;
        const nx = px / scr.width - v.w / 2;
        const ny = py / scr.height - v.h / 2;
        v.setBox(nx, ny, v.w, v.h, scr.width / Math.max(1, scr.height));
    }

    // The screen this provider frames, falling back to the first one.
    function _screen() {
        return Quickshell.screens.find(s => s.name === root.monitor)
            || Quickshell.screens[0] || null;
    }

    function removeWidget(instanceId) {
        root.restore(instanceId, null);
    }
    // Take a placed widget off the desktop as one undo step.
    function takeOff(instanceId) {
        const id = "" + instanceId;
        const before = root.snapshot(id);
        root.removeWidget(id);
        StageCfg.StageSession.remove(id);
        GlobalStates.editHistoryPush({
            "undo": () => root.restore(id, before),
            "redo": () => root.restore(id, null)
        });
    }

    function visualizerId(instanceId) {
        const text = "" + instanceId;
        return text.indexOf("visualizer:") === 0 ? text.slice(11) : "";
    }
    function visualizerIndex(instanceId) {
        const stableId = root.visualizerId(instanceId);
        return stableId === "" ? -1 : VizCfg.Config.indexOfId(stableId);
    }

    // An indexed visualizer snapshot is its complete settings object plus the
    // roster size. The size distinguishes restoring a moved instance from
    // inserting one that was removed.
    function snapshot(instanceId) {
        const store = WidgetStore.Config;
        if (instanceId.indexOf("plugin:") === 0) {
            const pid = instanceId.slice(7);
            const e = (WidgetStore.Registry.allPlugins || []).find(p => p.id === pid) || null;
            if (!e || !(e.placement && e.placement.enabled === true))
                return null;
            return { plugin: pid, entry: JSON.parse(JSON.stringify(e.placement)) };
        }
        const vi = root.visualizerIndex(instanceId);
        if (vi >= 0) {
            if (!VizCfg.Config.enabled || vi >= VizCfg.Config.count)
                return null;
            return {
                viz: true,
                id: VizCfg.Config.idAt(vi),
                index: vi,
                count: VizCfg.Config.count,
                data: VizCfg.Config.cloneData(VizCfg.Config.dataAt(vi))
            };
        }
        if (instanceId === "visualizer") {
            const all = [];
            for (let i = 0; i < VizCfg.Config.count; ++i)
                all.push(VizCfg.Config.cloneData(VizCfg.Config.dataAt(i)));
            return {
                visualizers: true,
                enabled: VizCfg.Config.enabled,
                active: VizCfg.Config.activeId,
                instances: all
            };
        }
        if (store.get(instanceId + "Enabled", root.monitor) !== true)
            return null;
        return { key: instanceId,
            anchor: store.get(instanceId + "Anchor", root.monitor),
            x: store.get(instanceId + "X", root.monitor),
            y: store.get(instanceId + "Y", root.monitor) };
    }

    // Put a widget back the way a snapshot found it; `null` means it was not
    // on the desktop, so this is the disable or remove path.
    function restore(instanceId, snap) {
        const store = WidgetStore.Config;
        if (instanceId.indexOf("plugin:") === 0) {
            const pid = instanceId.slice(7);
            if (snap === null || snap === undefined) {
                root.enqueue([root.placeTool, pid, "enabled", "false"]);
                return;
            }
            if (snap.entry && Object.keys(snap.entry).length > 0)
                root.enqueue([root.placeTool, pid, "restore", JSON.stringify(snap.entry), "true"]);
            else
                root.enqueue([root.placeTool, pid, "enabled", "true"]);
            return;
        }
        const stableId = root.visualizerId(instanceId);
        if (stableId !== "") {
            const v = VizCfg.Config;
            const vi = v.indexOfId(stableId);
            if (snap === null || snap === undefined) {
                if (vi >= 0)
                    v.removeVisualizer(stableId);
                return;
            }
            if (vi < 0)
                v.insertVisualizer(snap.index, snap.data);
            else
                v.replaceVisualizer(vi, snap.data);
            v.setEnabled(true);
            v.setActive(snap.id || stableId);
            return;
        }
        if (instanceId === "visualizer") {
            if (snap && snap.visualizers)
                VizCfg.Config.replaceAll(snap.instances, snap.active, snap.enabled);
            else
                VizCfg.Config.setEnabled(false);
            return;
        }
        if (snap === null || snap === undefined) {
            store.setFor(root.monitor, instanceId + "Enabled", false);
            return;
        }
        const patch = {};
        patch[instanceId + "Enabled"] = true;
        patch[instanceId + "Anchor"] = snap.anchor;
        patch[instanceId + "X"] = snap.x;
        patch[instanceId + "Y"] = snap.y;
        store.setManyFor(root.monitor, patch);
    }

    // A visualizer gesture records one complete instance document. Full data,
    // rather than only placement, also makes a remove undo exact.
    function recordVisualizer(instanceId, before) {
        if (!before)
            return;
        const after = root.snapshot(instanceId);
        if (!after || JSON.stringify(before) === JSON.stringify(after))
            return;
        GlobalStates.editHistoryPush({
            "undo": () => root.restore(instanceId, before),
            "redo": () => root.restore(instanceId, after)
        });
    }

    // The framed screen's width over its height: the visualiser box is
    // fractions of the monitor, and its clamp needs the real proportions.
    function aspect() {
        const scr = root._screen();
        return scr ? scr.width / Math.max(1, scr.height) : 1;
    }

    // ── The place tool, one command at a time ────────────────────────────────

    // The chrome's store seam is one global; a monitor switch mounts the next
    // screen's provider before this one dies, so only clear the slot when it
    // still holds this provider.
    Component.onCompleted: {
        StageIsland.Config.widgetProvider = root;
        WidgetStore.Config.selectMonitor(root.monitor, true);
    }
    Component.onDestruction: {
        if (StageIsland.Config.widgetProvider === root) {
            StageIsland.Config.widgetProvider = null;
            if (WidgetStore.Config.writeMonitor === root.monitor)
                WidgetStore.Config.selectMonitor("");
        }
    }

    property var _queue: []
    Process {
        id: placeProc
        onExited: (code, status) => root._runNext()
    }
    // The queue seam: the desktop records a plugin gesture's redo as the same
    // place-tool command, run back through here so it can't trample an
    // in-flight undo.
    function enqueue(cmd) {
        root._queue = root._queue.concat([cmd]);
        if (!placeProc.running)
            root._runNext();
    }
    function _runNext() {
        if (root._queue.length === 0)
            return;
        const cmd = root._queue[0];
        root._queue = root._queue.slice(1);
        placeProc.command = cmd;
        placeProc.running = true;
    }
}
