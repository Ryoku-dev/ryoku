pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import stage.services
import stage.modules.common
import stage.modules.ii.editMode
import Ryoku.Ui.Singletons
import shell.services as ShellServices

Singleton {
    id: root

    // Persistent.ready is an explicit dependency because JsonAdapter initially
    // exposes the "{}" default before replacing it with states.json.
    readonly property var screens: {
        void Persistent.ready;
        try {
            const value = JSON.parse(Persistent.states.desktopShortcutsJson);
            return value && typeof value === "object" && !Array.isArray(value) ? value : {};
        } catch (error) {
            console.warn("[DesktopShortcuts] Invalid persisted data:", error);
            return {};
        }
    }
    property string error: ""
    property var importQueue: []
    property var currentImport: null

    // ── Grid ───────────────────────────────────────────────────────────────
    // One lattice for everything that places an icon. The cell is the
    // spacing preset scaled by the icon size, so a bigger icon takes a
    // bigger cell instead of crowding its neighbours; a second label line
    // adds a row of text to the cell's height. The lattice is laid so the
    // icon itself, not its cell, sits on the margin.
    readonly property var options: Config.options.background.desktopIcons
    readonly property var iconSteps: [0.75, 1, 1.25, 1.5, 1.75, 2]
    readonly property real iconScale: root.iconSteps.includes(Config.options.background.desktopIconScale)
        ? Config.options.background.desktopIconScale : 1
    readonly property real iconSize: Math.round(56 * root.iconScale)
    readonly property real baseCell: root.options.spacing === "compact" ? 72
        : root.options.spacing === "wide" ? 104 : 86
    readonly property real cellWidth: Math.round(root.baseCell * root.iconScale / 10) * 10
    readonly property real cellHeight: root.cellWidth
        + (root.options.labelLines === 2 && root.options.labels !== "never" ? 20 : 0)
    // Where the icon sits in its cell: centred across, under the tile's
    // padding. The grid is shifted by this, so the margin is measured to
    // the icon and a cell may hang past an edge by its empty inset.
    readonly property int tilePad: 4
    readonly property real iconInsetX: Math.round((root.cellWidth - root.iconSize) / 2)
    readonly property real iconInsetY: root.tilePad
    // The edge margin is read and written through one clamp, so a wider
    // value stored by an older build comes back inside the slider's range.
    readonly property int maxMargin: 48
    readonly property int margin: root.clampMargin(root.options.margin)
    function clampMargin(value) {
        return Math.max(0, Math.min(root.maxMargin, Math.round(Number(value) || 0)));
    }
    readonly property bool hidden: root.options.hidden ?? false

    function stepIconScale(direction) {
        const steps = root.iconSteps;
        const at = Math.max(0, steps.indexOf(root.iconScale));
        const next = steps[Math.max(0, Math.min(steps.length - 1, at + direction))];
        if (next !== root.iconScale)
            Config.options.background.desktopIconScale = next;
    }
    function setHidden(value) {
        Config.options.background.desktopIcons.hidden = value;
    }

    // The cells' box: the margin on every edge, plus the bar's and the
    // dock's edges when `avoidPanels` is on, widened by the icon's inset
    // in its cell so the first icon (not its cell) lands on the margin.
    function workArea(screenName) {
        const screen = Quickshell.screens.find(s => s.name === screenName);
        const w = screen?.width ?? 1920;
        const h = screen?.height ?? 1080;
        const m = root.margin;
        const panelInsets = root.options.avoidPanels
            ? EditModeInsets.insetsFor(screenName)
            : { "top": 0, "right": 0, "bottom": 0, "left": 0 };
        const x = Math.round(m + panelInsets.left - root.iconInsetX);
        const y = Math.round(m + panelInsets.top - root.iconInsetY);
        const x2 = Math.round(w - m - panelInsets.right + root.iconInsetX);
        const y2 = Math.round(h - m - panelInsets.bottom);
        return { x: x, y: y, width: Math.max(root.cellWidth, x2 - x), height: Math.max(root.cellHeight, y2 - y),
            screenWidth: w, screenHeight: h };
    }

    function grid(screenName) {
        const area = root.workArea(screenName);
        const origin = root.options.origin ?? "topLeft";
        return {
            area: area,
            cw: root.cellWidth,
            ch: root.cellHeight,
            cols: Math.max(1, Math.floor(area.width / root.cellWidth)),
            rows: Math.max(1, Math.floor(area.height / root.cellHeight)),
            right: origin === "topRight" || origin === "bottomRight",
            bottom: origin === "bottomLeft" || origin === "bottomRight",
            byColumns: (root.options.flow ?? "columns") !== "rows"
        };
    }
    // Keeps a cell's icon on the screen: the cell may hang past an edge by
    // the empty inset around its icon, never further.
    function clampCell(x, y, screenWidth, screenHeight) {
        return {
            x: Math.max(-root.iconInsetX, Math.min(screenWidth - root.cellWidth + root.iconInsetX, x)),
            y: Math.max(-root.iconInsetY, Math.min(screenHeight - root.cellHeight, y))
        };
    }
    function cellPos(g, col, row) {
        const x = g.right ? g.area.x + g.area.width - (col + 1) * g.cw : g.area.x + col * g.cw;
        const y = g.bottom ? g.area.y + g.area.height - (row + 1) * g.ch : g.area.y + row * g.ch;
        return root.clampCell(x, y, g.area.screenWidth, g.area.screenHeight);
    }
    function cellOf(g, x, y) {
        const col = Math.round((g.right ? g.area.x + g.area.width - g.cw - x : x - g.area.x) / g.cw);
        const row = Math.round((g.bottom ? g.area.y + g.area.height - g.ch - y : y - g.area.y) / g.ch);
        return { col: Math.max(0, Math.min(g.cols - 1, col)), row: Math.max(0, Math.min(g.rows - 1, row)) };
    }
    // The i-th cell in fill order: down the first column (or across the
    // first row) from the origin corner. Past the last cell the fill keeps
    // going off the area, where the layer's clamp stacks the overflow.
    function slotCell(g, index) {
        if (g.byColumns)
            return { col: Math.floor(index / g.rows), row: index % g.rows };
        return { col: index % g.cols, row: Math.floor(index / g.cols) };
    }
    function key(cell) {
        return cell.col + ":" + cell.row;
    }
    // The free cell closest to (col, row), by distance; the cell itself
    // when the whole area is taken.
    function nearestFree(g, taken, col, row) {
        let best = null, bestDistance = Infinity;
        for (let c = 0; c < g.cols; ++c) {
            for (let r = 0; r < g.rows; ++r) {
                if (taken.has(c + ":" + r))
                    continue;
                const d = (c - col) * (c - col) * g.cw * g.cw + (r - row) * (r - row) * g.ch * g.ch;
                if (d < bestDistance) {
                    bestDistance = d;
                    best = { col: c, row: r };
                }
            }
        }
        return best ?? { col: col, row: row };
    }
    function firstFree(g, taken) {
        for (let i = 0; i < g.cols * g.rows; ++i) {
            const cell = root.slotCell(g, i);
            if (!taken.has(root.key(cell)))
                return cell;
        }
        return null;
    }
    function takenCells(g, items, exceptIds) {
        const taken = new Set();
        for (const item of items) {
            if (!exceptIds || !exceptIds.has(item.id))
                taken.add(root.key(root.cellOf(g, item.x, item.y)));
        }
        return taken;
    }
    // Put each listed item (in order) on the nearest free cell to where it
    // stands. The rest of the desktop keeps its cells.
    function settle(g, items, ids) {
        const moving = new Set(ids);
        const taken = root.takenCells(g, items, moving);
        const landed = new Map();
        for (const item of items) {
            if (!moving.has(item.id))
                continue;
            const want = root.cellOf(g, item.x, item.y);
            const cell = root.nearestFree(g, taken, want.col, want.row);
            taken.add(root.key(cell));
            landed.set(item.id, root.cellPos(g, cell.col, cell.row));
        }
        return items.map(item => landed.has(item.id) ? Object.assign({}, item, landed.get(item.id)) : item);
    }
    // Lay the items out in the given order, one cell each, from the origin.
    function arrangeList(g, ordered) {
        return ordered.map((item, i) => {
            const cell = root.slotCell(g, i);
            return Object.assign({}, item, root.cellPos(g, cell.col, cell.row));
        });
    }

    // ── Order ──────────────────────────────────────────────────────────────
    readonly property var typeRank: ({ "app": 0, "group": 1, "directory": 2, "file": 3, "url": 4 })
    function useCount(item) {
        if (item.type === "group")
            return (item.apps ?? []).reduce((sum, app) => sum + (app.launchCount ?? 0), item.launchCount ?? 0);
        return item.launchCount ?? 0;
    }
    function extension(item) {
        const name = String(item.path || "");
        const dot = name.lastIndexOf(".");
        return dot > name.lastIndexOf("/") ? name.slice(dot + 1).toLowerCase() : "";
    }
    function sorted(items, by, descending) {
        const label = item => String(item.name || item.id).toLocaleLowerCase();
        const indexed = items.map((item, index) => ({ item: item, index: index }));
        indexed.sort((a, b) => {
            let d = 0;
            if (by === "type") {
                d = (root.typeRank[a.item.type] ?? 0) - (root.typeRank[b.item.type] ?? 0);
                if (d === 0)
                    d = root.extension(a.item).localeCompare(root.extension(b.item));
            } else if (by === "added") {
                d = (a.item.addedAt ?? 0) - (b.item.addedAt ?? 0);
                if (d === 0)
                    d = a.index - b.index;
            } else if (by === "used") {
                // Most used first: the natural reading of the list.
                d = root.useCount(b.item) - root.useCount(a.item);
            }
            if (d === 0)
                d = label(a.item).localeCompare(label(b.item));
            return descending ? -d : d;
        });
        return indexed.map(entry => entry.item.type === "group"
            ? Object.assign({}, entry.item, {
                apps: root.sorted(entry.item.apps ?? [], by, descending)
            }) : entry.item);
    }
    // Sort now. Choosing the order already in use flips its direction, the
    // way a column header does.
    function sortBy(screenName, by) {
        if (by === root.options.sortBy)
            Config.options.background.desktopIcons.sortDescending = !root.options.sortDescending;
        else {
            Config.options.background.desktopIcons.sortBy = by;
            Config.options.background.desktopIcons.sortDescending = false;
        }
        const g = root.grid(screenName);
        root.save(screenName, root.arrangeList(g, root.sorted(root.itemsFor(screenName),
            root.options.sortBy, root.options.sortDescending)));
    }
    function setKeepSorted(value) {
        if ((root.options.keepSorted ?? false) === value)
            return;
        Config.options.background.desktopIcons.keepSorted = value;
        if (value)
            root.renormalizeAll();
    }
    function setAutoArrange(value) {
        if ((root.options.autoArrange ?? false) === value)
            return;
        Config.options.background.desktopIcons.autoArrange = value;
        if (value)
            root.arrangeAll();
    }

    function readingOrder(g, items) {
        return items.map((item, index) => {
            const cell = root.cellOf(g, item.x, item.y);
            const order = g.byColumns ? cell.col * g.rows + cell.row : cell.row * g.cols + cell.col;
            return { item: item, index: index, order: order };
        }).sort((a, b) => (a.order - b.order) || (a.index - b.index)).map(entry => entry.item);
    }
    function writeLayoutAction(next) {
        if (!Persistent.ready || Persistent.blockWrites)
            return false;
        root.pushUndo();
        return root.writeAll(next);
    }
    function arrangeAll() {
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next)) {
            const items = root.readingOrder(root.grid(name), root.itemsFor(name));
            next[name] = root.normalize(name, root.arrangeList(root.grid(name), items));
        }
        return root.writeLayoutAction(next);
    }
    function setOrigin(value) {
        if (!value || root.options.origin === value)
            return false;
        const ordered = {};
        for (const name of Object.keys(root.screens))
            ordered[name] = root.readingOrder(root.grid(name), root.itemsFor(name));
        Config.options.background.desktopIcons.origin = value;
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next))
            next[name] = root.normalize(name, root.arrangeList(root.grid(name), ordered[name]));
        return root.writeLayoutAction(next);
    }
    function setFlow(value) {
        if (!value || root.options.flow === value)
            return false;
        const ordered = {};
        for (const name of Object.keys(root.screens))
            ordered[name] = root.readingOrder(root.grid(name), root.itemsFor(name));
        Config.options.background.desktopIcons.flow = value;
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next))
            next[name] = root.normalize(name, root.arrangeList(root.grid(name), ordered[name]));
        return root.writeLayoutAction(next);
    }
    // Puts a screen's icons back on the grid after the grid itself moved
    // (a new margin, the panels' edges, an older lattice): the layout
    // travels with the origin corner, keeping its shape, then every icon
    // settles on the nearest free cell. A layout already on the grid is
    // left alone, so a person's own arrangement is never pulled about.
    function fitted(screenName) {
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName);
        const onGrid = item => {
            const cell = root.cellOf(g, item.x, item.y);
            const p = root.cellPos(g, cell.col, cell.row);
            return p.x === item.x && p.y === item.y;
        };
        if (items.every(onGrid))
            return null;
        const corner = root.cellPos(g, 0, 0);
        const xs = items.map(item => item.x);
        const ys = items.map(item => item.y);
        const dx = corner.x - (g.right ? Math.max(...xs) : Math.min(...xs));
        const dy = corner.y - (g.bottom ? Math.max(...ys) : Math.min(...ys));
        const moved = items.map(item => Object.assign({}, item, { x: item.x + dx, y: item.y + dy }));
        return root.options.keepSorted ? root.normalize(screenName, moved)
            : root.settle(g, moved, moved.map(item => item.id));
    }
    // Every connected screen; `record` makes it one undo step (a person's
    // setting change), otherwise it is load-time bookkeeping.
    function fitAll(record) {
        if (!Config.ready || !Persistent.ready)
            return false;
        const next = Object.assign({}, root.screens);
        let changed = false;
        for (const name of Object.keys(next)) {
            const out = root.isConnected(name) ? root.fitted(name) : null;
            if (out) {
                next[name] = out;
                changed = true;
            }
        }
        if (!changed)
            return false;
        return record === true ? root.writeLayoutAction(next) : root.writeAll(next);
    }
    function setMargin(value) {
        const margin = root.clampMargin(value);
        if ((root.options.margin ?? 0) === margin)
            return false;
        Config.options.background.desktopIcons.margin = margin;
        return root.fitAll(true);
    }
    function setAvoidPanels(value) {
        if ((root.options.avoidPanels ?? false) === value)
            return false;
        Config.options.background.desktopIcons.avoidPanels = value;
        return root.fitAll(true);
    }
    function setSpacing(value) {
        if (!value || root.options.spacing === value || !Persistent.ready || Persistent.blockWrites)
            return false;
        root.pushUndo();
        Config.options.background.desktopIcons.spacing = value;
        return true;
    }

    // ── Stacks ─────────────────────────────────────────────────────────────
    // With stacks on, every loose app, folder and file lives in its kind's
    // stack: a group entry marked `stack`, opened by the same popup as any
    // app group. User-made groups stay as they are. Turning stacks off
    // hands the members back to the desktop around their stack.
    function stackName(kind) {
        return kind === "directory" ? Translation.tr("Folders")
            : kind === "file" ? Translation.tr("Files") : Translation.tr("Apps");
    }
    function stackIcon(kind) {
        return kind === "directory" ? "folder" : kind === "file" ? "text-x-generic" : "folder-applications";
    }
    function stackify(items) {
        const stacks = new Map();
        const out = [];
        for (const item of items) {
            if (item.type === "group" && item.stack) {
                const copy = Object.assign({}, item, { apps: (item.apps ?? []).slice() });
                stacks.set(item.stack, copy);
                out.push(copy);
            }
        }
        for (const item of items) {
            if (item.type === "group")
                continue;
            const kind = item.type === "directory" ? "directory"
                : item.type === "file" || item.type === "url" ? "file" : "app";
            let stack = stacks.get(kind);
            if (!stack) {
                stack = { id: "stack:" + kind, type: "group", stack: kind, name: root.stackName(kind),
                    icon: root.stackIcon(kind), apps: [], x: item.x, y: item.y, addedAt: Date.now() };
                stacks.set(kind, stack);
                out.push(stack);
            }
            if (!stack.apps.some(app => app.id === item.id))
                stack.apps.push(item);
        }
        return out.filter(item => !(item.type === "group" && item.stack) || item.apps.length > 0)
            .concat(items.filter(item => item.type === "group" && !item.stack));
    }
    function unstack(g, items) {
        let out = items.filter(item => !(item.type === "group" && item.stack));
        for (const stack of items.filter(item => item.type === "group" && item.stack)) {
            const taken = root.takenCells(g, out);
            const home = root.cellOf(g, stack.x, stack.y);
            for (const member of stack.apps ?? []) {
                const cell = root.nearestFree(g, taken, home.col, home.row);
                taken.add(root.key(cell));
                out.push(Object.assign({}, member, root.cellPos(g, cell.col, cell.row)));
            }
        }
        return out;
    }
    function setStacks(value) {
        if ((root.options.stacks ?? false) === value)
            return;
        root.pushUndo();
        Config.options.background.desktopIcons.stacks = value;
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next)) {
            const items = root.itemsFor(name);
            next[name] = root.normalize(name, value ? items : root.unstack(root.grid(name), items));
        }
        root.writeAll(next);
    }

    // What every save goes through: stacks absorb their kind, and a kept
    // order is re-applied, so neither has to be remembered by the callers.
    function normalize(screenName, items) {
        let out = items;
        if (root.options.stacks)
            out = root.stackify(out);
        const g = root.grid(screenName);
        if (root.options.keepSorted)
            out = root.arrangeList(g, root.sorted(out, root.options.sortBy, root.options.sortDescending));
        return out;
    }
    function renormalizeAll() {
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next)) {
            const items = root.itemsFor(name);
            next[name] = root.options.keepSorted ? root.normalize(name, items)
                : root.settle(root.grid(name), items, items.map(item => item.id));
        }
        root.pushUndo();
        root.writeAll(next);
    }

    // ── Undo ───────────────────────────────────────────────────────────────
    // Snapshots of the whole store, taken before every change a person
    // makes (drags, sorts, arranges, removals); launches and reflows are
    // bookkeeping and never recorded. Session only.
    property var undoStack: []
    readonly property bool canUndo: root.undoStack.length > 0
    function pushUndo() {
        const json = Persistent.states.desktopShortcutsJson;
        if (root.undoStack.length > 0 && root.undoStack[root.undoStack.length - 1] === json)
            return;
        root.undoStack = root.undoStack.concat([json]).slice(-30);
    }
    function undo() {
        if (!root.canUndo || !Persistent.ready || Persistent.blockWrites)
            return;
        const json = root.undoStack[root.undoStack.length - 1];
        root.undoStack = root.undoStack.slice(0, -1);
        Persistent.states.desktopShortcutsJson = json;
    }

    // ── Reflow ─────────────────────────────────────────────────────────────
    // A new cell size scales every layout about its origin corner, then
    // settles whatever the scaling pushed together, so a size change keeps
    // the arrangement the person made instead of piling it up.
    property real lastCellWidth: 0
    property real lastCellHeight: 0
    onCellWidthChanged: Qt.callLater(root.reflow)
    onCellHeightChanged: Qt.callLater(root.reflow)
    // A hot reload builds this singleton with the config already loaded:
    // no ready edge will come, so the size in force is the baseline now.
    Component.onCompleted: {
        if (Config.ready) {
            root.lastCellWidth = root.cellWidth;
            root.lastCellHeight = root.cellHeight;
        }
        Qt.callLater(root.fitAll);
    }
    Connections {
        target: Config
        function onReadyChanged() {
            root.lastCellWidth = 0;
            Qt.callLater(root.reflow);
            Qt.callLater(root.fitAll);
        }
    }
    Connections {
        target: Persistent
        function onReadyChanged() {
            Qt.callLater(root.fitAll);
        }
    }
    Connections {
        target: Quickshell
        function onScreensChanged() {
            Qt.callLater(root.fitAll);
        }
    }
    function reflow() {
        if (!Config.ready || !Persistent.ready)
            return;
        const ow = root.lastCellWidth, oh = root.lastCellHeight;
        root.lastCellWidth = root.cellWidth;
        root.lastCellHeight = root.cellHeight;
        if (ow <= 0 || (ow === root.cellWidth && oh === root.cellHeight))
            return;
        const next = Object.assign({}, root.screens);
        for (const name of Object.keys(next)) {
            const items = root.itemsFor(name);
            if (items.length === 0)
                continue;
            const g = root.grid(name);
            const sx = root.cellWidth / ow, sy = root.cellHeight / oh;
            const ax = g.right ? g.area.x + g.area.width : g.area.x;
            const ay = g.bottom ? g.area.y + g.area.height : g.area.y;
            const scaled = items.map(item => {
                // Measured from the corner's own side of the icon, so the
                // icons nearest the corner stay put.
                const ex = g.right ? item.x + ow : item.x;
                const ey = g.bottom ? item.y + oh : item.y;
                const nx = ax + (ex - ax) * sx - (g.right ? root.cellWidth : 0);
                const ny = ay + (ey - ay) * sy - (g.bottom ? root.cellHeight : 0);
                return Object.assign({}, item, { x: nx, y: ny });
            });
            next[name] = root.options.keepSorted ? root.normalize(name, scaled)
                : root.settle(g, scaled, scaled.map(item => item.id));
        }
        root.writeAll(next);
    }

    // ── Store ──────────────────────────────────────────────────────────────
    function importUrls(screenName, urls, x, y, targetId) {
        if (!Persistent.ready || !urls.length)
            return false;
        root.importQueue.push({ screen: screenName, urls: urls, x: x, y: y, target: targetId });
        root.startImport();
        return true;
    }

    function startImport() {
        if (root.currentImport || !root.importQueue.length)
            return;
        root.error = "";
        root.currentImport = root.importQueue.shift();
        resolver.command = ["/usr/bin/python3",
            FileUtils.trimFileProtocol(Qt.resolvedUrl("desktop_shortcuts.py")),
            JSON.stringify(root.currentImport.urls)];
        resolver.running = true;
    }

    Process {
        id: resolver
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const result = JSON.parse(text);
                    const request = root.currentImport;
                    root.error = result.errors.join("\n");
                    root.add(request.screen, result.items, request.x, request.y, request.target);
                } catch (error) {
                    root.error = Translation.tr("Could not import desktop shortcut");
                    console.warn("[DesktopShortcuts]", error);
                }
            }
        }
        onExited: (exitCode, exitStatus) => {
            if (exitCode !== 0)
                root.error = Translation.tr("Could not import desktop shortcut");
            root.currentImport = null;
            resolver.command = [];
            Qt.callLater(root.startImport);
        }
    }

    function itemsFor(screenName) {
        const items = root.screens[screenName];
        return Array.isArray(items) ? items : [];
    }

    function placedAppIds(screenName) {
        const found = [];
        const seen = new Set();
        for (const item of root.itemsFor(screenName)) {
            const entries = item.type === "group" ? (item.apps ?? []) : [item];
            for (const entry of entries) {
                if (entry.type === "app" && !seen.has(entry.id)) {
                    seen.add(entry.id);
                    found.push(entry.id);
                }
            }
        }
        return found;
    }
    function locate(screenName, appId) {
        for (const item of root.itemsFor(screenName)) {
            if (item.type === "app" && item.id === appId)
                return { where: "desktop", folderId: "", folderName: "", isStack: false };
            if (item.type === "group" && (item.apps ?? []).some(app => app.id === appId))
                return { where: "folder", folderId: item.id,
                    folderName: item.name || (item.stack ? root.stackName(item.stack) : Translation.tr("Folder")),
                    isStack: !!item.stack };
        }
        return { where: "", folderId: "", folderName: "", isStack: false };
    }
    function folders(screenName) {
        return root.readingOrder(root.grid(screenName), root.itemsFor(screenName))
            .filter(item => item.type === "group" && !item.stack)
            .map(item => ({ id: item.id, name: item.name || Translation.tr("Folder"),
                count: (item.apps ?? []).length }));
    }
    function appEntry(items, appId) {
        for (const item of items) {
            if (item.type === "app" && item.id === appId)
                return item;
            if (item.type === "group") {
                const member = (item.apps ?? []).find(app => app.id === appId);
                if (member)
                    return member;
            }
        }
        return null;
    }
    function withoutApps(items, ids) {
        const out = [];
        for (const item of items) {
            if (item.type === "app" && ids.has(item.id))
                continue;
            if (item.type === "group") {
                const apps = (item.apps ?? []).filter(app => !ids.has(app.id));
                if (item.stack && apps.length === 0)
                    continue;
                out.push(Object.assign({}, item, { apps: apps }));
            } else {
                out.push(item);
            }
        }
        return out;
    }
    function nextFolderName(items, requested) {
        const wanted = String(requested ?? "").trim();
        if (wanted)
            return wanted;
        const base = Translation.tr("Folder");
        const used = new Set(items.filter(item => item.type === "group" && !item.stack)
            .map(item => String(item.name || "")));
        if (!used.has(base))
            return base;
        let number = 2;
        while (used.has(base + " " + number))
            ++number;
        return base + " " + number;
    }
    function uniqueFolderId(items) {
        const used = new Set(items.map(item => item.id));
        let id = "folder:" + Date.now();
        let suffix = 2;
        while (used.has(id))
            id = "folder:" + Date.now() + ":" + suffix++;
        return id;
    }
    function freePoint(screenName, items, x, y) {
        const g = root.grid(screenName);
        const taken = root.takenCells(g, items);
        let cell;
        if (Number.isFinite(x) && Number.isFinite(y)) {
            const wanted = root.cellOf(g, x, y);
            cell = root.nearestFree(g, taken, wanted.col, wanted.row);
        } else {
            cell = root.firstFree(g, taken) ?? root.slotCell(g, items.length);
        }
        return root.cellPos(g, cell.col, cell.row);
    }
    function newFolder(screenName, name, x, y) {
        const items = root.itemsFor(screenName).slice();
        const point = root.freePoint(screenName, items, x, y);
        const id = root.uniqueFolderId(items);
        const folder = { id: id, type: "group", name: root.nextFolderName(items, name),
            icon: "folder", apps: [], x: point.x, y: point.y, addedAt: Date.now() };
        if (!root.save(screenName, items.concat([folder])))
            return "";
        if (root.hidden)
            root.setHidden(false);
        return id;
    }
    function addToFolder(screenName, folderId, entries) {
        const items = root.itemsFor(screenName);
        const folder = items.find(item => item.id === folderId && item.type === "group");
        if (!folder || !entries || entries.length === 0)
            return false;
        const ids = new Set(entries.filter(entry => entry && entry.id).map(entry => entry.id));
        const resolved = [];
        for (const entry of entries) {
            if (!entry || !entry.id || resolved.some(item => item.id === entry.id))
                continue;
            resolved.push(root.appEntry(items, entry.id) ?? entry);
        }
        let next = root.withoutApps(items, ids);
        if (folder.stack) {
            for (const entry of resolved) {
                const point = root.freePoint(screenName, next, folder.x, folder.y);
                next.push(Object.assign({}, entry, point, { addedAt: entry.addedAt ?? Date.now() }));
            }
        } else {
            next = next.map(item => item.id === folderId
                ? Object.assign({}, item, { apps: (item.apps ?? []).concat(resolved.map(entry =>
                    Object.assign({}, entry, { addedAt: entry.addedAt ?? Date.now() }))) }) : item);
        }
        return root.save(screenName, next);
    }
    // Screens that hold icons, connected or not, other than this one: the
    // sources "Move icons here" offers after a monitor change.
    function otherScreens(screenName) {
        return Object.keys(root.screens).filter(name => name !== screenName && root.itemsFor(name).length > 0);
    }
    function isConnected(screenName) {
        return Quickshell.screens.some(s => s.name === screenName);
    }

    function writeAll(next) {
        if (!Persistent.ready || Persistent.blockWrites)
            return false;
        Persistent.states.desktopShortcutsJson = JSON.stringify(next);
        return true;
    }
    // `record` false for bookkeeping writes (launch counts), which must not
    // cost the person an undo step.
    function save(screenName, items, record = true) {
        if (!Persistent.ready || Persistent.blockWrites)
            return false;
        if (record)
            root.pushUndo();
        const next = Object.assign({}, root.screens);
        next[screenName] = root.normalize(screenName, items);
        return root.writeAll(next);
    }

    function add(screenName, entries, x, y, targetId) {
        if (!entries || entries.length === 0)
            return false;
        const original = root.itemsFor(screenName);
        const materialized = [];
        const seenTop = new Set();
        const seenApps = new Set();
        for (const candidate of entries) {
            if (!candidate || !candidate.id || seenTop.has(candidate.id))
                continue;
            if (candidate.type === "app") {
                if (seenApps.has(candidate.id))
                    continue;
                seenApps.add(candidate.id);
                materialized.push(root.appEntry(original, candidate.id) ?? candidate);
            } else if (candidate.type === "group") {
                const apps = [];
                for (const app of candidate.apps ?? []) {
                    if (!app.id || seenApps.has(app.id))
                        continue;
                    seenApps.add(app.id);
                    apps.push(root.appEntry(original, app.id) ?? app);
                }
                materialized.push(Object.assign({}, candidate, { apps: apps }));
            } else {
                materialized.push(original.find(item => item.id === candidate.id) ?? candidate);
            }
            seenTop.add(candidate.id);
        }
        if (materialized.length === 0)
            return false;
        const appIds = new Set();
        const topIds = new Set();
        for (const entry of materialized) {
            topIds.add(entry.id);
            for (const app of entry.type === "group" ? (entry.apps ?? []) : [entry]) {
                if (app.type === "app")
                    appIds.add(app.id);
            }
        }
        let items = root.withoutApps(original, appIds)
            .filter(item => !topIds.has(item.id));
        const targetIndex = targetId && materialized.every(entry => root.isGroupable(entry))
            ? items.findIndex(item => item.id === targetId && root.isGroupable(item)) : -1;
        if (targetIndex >= 0) {
            const target = items[targetIndex];
            const apps = target.type === "group" ? (target.apps ?? []).slice() : [target];
            for (const entry of materialized) {
                for (const app of entry.type === "group" ? (entry.apps ?? []) : [entry]) {
                    if (!apps.some(existing => existing.id === app.id))
                        apps.push(app);
                }
            }
            items[targetIndex] = { id: target.type === "group" ? target.id : root.uniqueFolderId(items),
                type: "group", name: target.type === "group" ? target.name : Translation.tr("Folder"),
                icon: "folder", apps: apps, x: target.x, y: target.y,
                addedAt: target.addedAt ?? Date.now() };
        } else {
            // The drop point's nearest free cell: the grid every other
            // placement walks.
            const now = Date.now();
            for (const entry of materialized)
                items.push(Object.assign({}, entry, root.freePoint(screenName, items, x, y),
                    { addedAt: entry.addedAt ?? now }));
        }
        return root.save(screenName, items);
    }

    // A person's drag. It says where this icon goes, so a kept order steps
    // aside for it; planDrop picks the cell (and the neighbour it bumps).
    function releaseKeptOrder() {
        if (root.options.keepSorted)
            Config.options.background.desktopIcons.keepSorted = false;
    }
    function move(screenName, itemId, x, y, targetId) {
        const items = root.itemsFor(screenName);
        const source = items.find(item => item.id === itemId);
        if (!source)
            return;
        const target = items.find(item => item.id === targetId && item.id !== itemId && root.isGroupable(item));
        if (target && root.isGroupable(source)) {
            const apps = target.type === "group" ? target.apps.slice() : [target];
            for (const app of source.type === "group" ? source.apps : [source]) {
                if (!apps.some(existing => existing.id === app.id))
                    apps.push(app);
            }
            root.save(screenName, items.filter(item => item.id !== itemId).map(item => item.id === target.id
                ? { id: target.type === "group" ? target.id : root.uniqueFolderId(items), type: "group",
                    name: target.type === "group" ? target.name : Translation.tr("Folder"), icon: "folder",
                    apps: apps, x: target.x, y: target.y, addedAt: target.addedAt ?? Date.now() } : item));
        } else {
            root.releaseKeptOrder();
            const plan = root.planDrop(screenName, itemId, x, y);
            root.save(screenName, items.map(item => item.id === itemId ? Object.assign({}, item, { x: plan.x, y: plan.y })
                : item.id === plan.bumpId ? Object.assign({}, item, { x: plan.bumpX, y: plan.bumpY }) : item));
        }
    }
    // Where a drop at (x, y) lands: the cell under the icon. When another
    // icon holds it, autoArrange bumps that icon to the nearest free cell
    // (the dragged icon's old cell counts as free); otherwise the drop
    // itself takes the nearest free cell. The drag preview and the release
    // both come here, with or without autoArrange.
    function planDrop(screenName, itemId, x, y) {
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName);
        const cell = root.cellOf(g, x, y);
        const occupant = items.find(item => item.id !== itemId
            && root.key(root.cellOf(g, item.x, item.y)) === root.key(cell));
        const plan = { x: 0, y: 0, bumpId: "", bumpX: 0, bumpY: 0 };
        const landing = occupant && !root.options.autoArrange
            ? root.nearestFree(g, root.takenCells(g, items, new Set([itemId])), cell.col, cell.row) : cell;
        const p = root.cellPos(g, landing.col, landing.row);
        plan.x = p.x;
        plan.y = p.y;
        if (occupant && root.options.autoArrange) {
            const taken = root.takenCells(g, items, new Set([itemId, occupant.id]));
            taken.add(root.key(cell));
            const out = root.nearestFree(g, taken, cell.col, cell.row);
            const q = root.cellPos(g, out.col, out.row);
            plan.bumpId = occupant.id;
            plan.bumpX = q.x;
            plan.bumpY = q.y;
        }
        return plan;
    }

    function remove(screenName, itemId) {
        root.save(screenName, root.itemsFor(screenName).filter(item => item.id !== itemId));
    }
    // Bulk forms of the two gestures a multi-selection produces. One save
    // for the whole set: a group move must not write the store per icon.
    // Each moved icon settles on the nearest free cell of the grid.
    function moveMany(screenName, moves) {
        root.releaseKeptOrder();
        const landed = new Map(moves.map(move => [move.id, move]));
        const next = root.itemsFor(screenName).map(item => landed.has(item.id)
            ? Object.assign({}, item, { x: landed.get(item.id).x, y: landed.get(item.id).y })
            : item);
        root.save(screenName, root.settle(root.grid(screenName), next, moves.map(move => move.id)));
    }

    function removeMany(screenName, ids) {
        const gone = new Set(ids);
        root.save(screenName, root.itemsFor(screenName).filter(item => !gone.has(item.id)));
    }
    // "Align to grid": every icon onto the nearest free cell of the grid,
    // in reading order from the origin, so the set keeps its shape and
    // collisions go to the nearest room rather than a corner.
    function alignToGrid(screenName) {
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName).slice()
            .sort((a, b) => (a.y - b.y) || (a.x - b.x));
        if (items.length === 0)
            return;
        root.releaseKeptOrder();
        root.save(screenName, root.settle(g, items, items.map(item => item.id)));
    }

    // ── Selection ──────────────────────────────────────────────────────────
    // Align: onto one line, along the chosen edge or centre. Icons the line
    // would pile up step along it, one cell at a time, to the next free spot.
    function alignSelection(screenName, ids, mode) {
        root.releaseKeptOrder();
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName);
        const picked = new Set(ids);
        const chosen = items.filter(item => picked.has(item.id));
        if (chosen.length < 2)
            return;
        const minX = Math.min(...chosen.map(i => i.x)), maxX = Math.max(...chosen.map(i => i.x));
        const minY = Math.min(...chosen.map(i => i.y)), maxY = Math.max(...chosen.map(i => i.y));
        const vertical = mode === "left" || mode === "hcenter" || mode === "right";
        const line = mode === "left" ? minX : mode === "right" ? maxX
            : mode === "hcenter" ? Math.round((minX + maxX) / 20) * 10
            : mode === "top" ? minY : mode === "bottom" ? maxY : Math.round((minY + maxY) / 20) * 10;
        const order = chosen.slice().sort((a, b) => vertical ? (a.y - b.y) || (a.x - b.x) : (a.x - b.x) || (a.y - b.y));
        const others = items.filter(item => !picked.has(item.id));
        const placed = [];
        const clash = (x, y) => others.concat(placed).some(o => Math.abs(o.x - x) < g.cw && Math.abs(o.y - y) < g.ch);
        const landed = new Map();
        for (const item of order) {
            let x = vertical ? line : item.x;
            let y = vertical ? item.y : line;
            let guard = 0;
            while (clash(x, y) && guard++ < 200) {
                if (vertical)
                    y += g.ch;
                else
                    x += g.cw;
            }
            placed.push({ x: x, y: y });
            landed.set(item.id, { x: x, y: y });
        }
        root.save(screenName, items.map(item => landed.has(item.id) ? Object.assign({}, item, landed.get(item.id)) : item));
    }
    // Distribute: the two outermost stay, the rest spread evenly between
    // them - at least a cell apart, so a tight cluster opens up instead.
    function distributeSelection(screenName, ids, axis) {
        root.releaseKeptOrder();
        const items = root.itemsFor(screenName);
        const picked = new Set(ids);
        const chosen = items.filter(item => picked.has(item.id))
            .sort((a, b) => axis === "horizontal" ? (a.x - b.x) : (a.y - b.y));
        if (chosen.length < 2)
            return;
        const first = chosen[0], last = chosen[chosen.length - 1];
        const span = axis === "horizontal" ? last.x - first.x : last.y - first.y;
        const cell = axis === "horizontal" ? root.cellWidth : root.cellHeight;
        const step = Math.max(cell, span / (chosen.length - 1));
        const landed = new Map();
        chosen.forEach((item, i) => {
            const v = Math.round(((axis === "horizontal" ? first.x : first.y) + i * step) / 10) * 10;
            landed.set(item.id, axis === "horizontal" ? { x: v, y: item.y } : { x: item.x, y: v });
        });
        root.save(screenName, items.map(item => landed.has(item.id) ? Object.assign({}, item, landed.get(item.id)) : item));
    }
    // Stack: one column (or row) from the selection's first icon, in
    // reading order, stepping over cells other icons hold.
    function stackSelection(screenName, ids, axis) {
        root.releaseKeptOrder();
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName);
        const picked = new Set(ids);
        const chosen = items.filter(item => picked.has(item.id))
            .sort((a, b) => axis === "column" ? (a.x - b.x) || (a.y - b.y) : (a.y - b.y) || (a.x - b.x));
        if (chosen.length < 2)
            return;
        const anchor = chosen.reduce((best, item) => (item.y < best.y || (item.y === best.y && item.x < best.x)) ? item : best, chosen[0]);
        const others = items.filter(item => !picked.has(item.id));
        const clash = (x, y) => others.some(o => Math.abs(o.x - x) < g.cw && Math.abs(o.y - y) < g.ch);
        const landed = new Map();
        let x = anchor.x, y = anchor.y;
        for (const item of chosen) {
            let guard = 0;
            while (clash(x, y) && guard++ < 200) {
                if (axis === "column")
                    y += g.ch;
                else
                    x += g.cw;
            }
            landed.set(item.id, { x: x, y: y });
            if (axis === "column")
                y += g.ch;
            else
                x += g.cw;
        }
        root.save(screenName, items.map(item => landed.has(item.id) ? Object.assign({}, item, landed.get(item.id)) : item));
    }
    // Fold the selection's apps (and app groups) into one new group, where
    // the first of them stood. Folders and files are left where they are.
    function groupSelection(screenName, ids) {
        const items = root.itemsFor(screenName);
        const picked = new Set(ids);
        const chosen = items.filter(item => picked.has(item.id) && root.isGroupable(item))
            .sort((a, b) => (a.y - b.y) || (a.x - b.x));
        if (chosen.length < 2)
            return;
        const apps = [];
        for (const item of chosen) {
            for (const app of item.type === "group" ? item.apps : [item]) {
                if (!apps.some(existing => existing.id === app.id))
                    apps.push(app);
            }
        }
        const gone = new Set(chosen.map(item => item.id));
        const group = { id: root.uniqueFolderId(items), type: "group", name: Translation.tr("Folder"),
            icon: "folder", apps: apps, x: chosen[0].x, y: chosen[0].y, addedAt: Date.now() };
        root.save(screenName, items.filter(item => !gone.has(item.id)).concat([group]));
    }
    function canGroup(screenName, ids) {
        const picked = new Set(ids);
        return root.itemsFor(screenName).filter(item => picked.has(item.id) && root.isGroupable(item)).length >= 2;
    }

    // ── Screens ────────────────────────────────────────────────────────────
    // Icons are stored per output name; these move them between outputs -
    // onto the first free cells of the target, in their old reading order.
    function moveToScreen(fromScreen, toScreen, ids) {
        if (fromScreen === toScreen)
            return;
        const source = root.itemsFor(fromScreen);
        const moving = new Set(ids ?? source.map(item => item.id));
        const leaving = source.filter(item => moving.has(item.id)).sort((a, b) => (a.y - b.y) || (a.x - b.x));
        if (leaving.length === 0)
            return;
        const g = root.grid(toScreen);
        const target = root.itemsFor(toScreen).filter(item => !moving.has(item.id));
        const taken = root.takenCells(g, target);
        const arrived = [];
        for (const item of leaving) {
            const cell = root.firstFree(g, taken) ?? root.slotCell(g, target.length + arrived.length);
            taken.add(root.key(cell));
            arrived.push(Object.assign({}, item, root.cellPos(g, cell.col, cell.row)));
        }
        root.pushUndo();
        const next = Object.assign({}, root.screens);
        next[fromScreen] = source.filter(item => !moving.has(item.id));
        next[toScreen] = root.normalize(toScreen, target.concat(arrived));
        root.writeAll(next);
    }

    function rename(screenName, itemId, name) {
        if (!name.trim())
            return;
        root.save(screenName, root.itemsFor(screenName).map(item => item.id === itemId
            ? Object.assign({}, item, { name: name.trim() }) : item));
    }

    function removeMember(screenName, groupId, appId) {
        const items = root.itemsFor(screenName);
        const group = items.find(item => item.id === groupId && item.type === "group");
        if (!group || !(group.apps ?? []).some(app => app.id === appId))
            return false;
        return root.save(screenName, items.map(item => item.id === groupId
            ? Object.assign({}, item, { apps: (item.apps ?? []).filter(app => app.id !== appId) }) : item));
    }

    function canTakeOut(screenName, folderId) {
        const folder = root.itemsFor(screenName).find(item => item.id === folderId && item.type === "group");
        return !!folder && !(folder.stack && root.options.stacks);
    }
    function takeOut(screenName, folderId, appId, x, y) {
        if (!root.canTakeOut(screenName, folderId))
            return false;
        const items = root.itemsFor(screenName);
        const folder = items.find(item => item.id === folderId && item.type === "group");
        const entry = (folder.apps ?? []).find(app => app.id === appId);
        if (!entry)
            return false;
        let next = root.withoutApps(items, new Set([appId]));
        const g = root.grid(screenName);
        let px = x, py = y;
        if (!Number.isFinite(px) || !Number.isFinite(py)) {
            const home = root.cellOf(g, folder.x, folder.y);
            const beside = root.cellPos(g, Math.min(g.cols - 1, home.col + 1), home.row);
            px = beside.x;
            py = beside.y;
        }
        const point = root.freePoint(screenName, next, px, py);
        next.push(Object.assign({}, entry, point));
        return root.save(screenName, next);
    }
    function moveToFolder(screenName, fromFolderId, appId, toFolderId) {
        const items = root.itemsFor(screenName);
        const source = items.find(item => item.id === fromFolderId && item.type === "group");
        const entry = (source?.apps ?? []).find(app => app.id === appId);
        if (!source || !entry || fromFolderId === toFolderId)
            return toFolderId || "";
        let next = root.withoutApps(items, new Set([appId]));
        let destinationId = toFolderId;
        let destination = next.find(item => item.id === destinationId && item.type === "group");
        if (!destinationId) {
            destinationId = root.uniqueFolderId(next);
            const g = root.grid(screenName);
            const home = root.cellOf(g, source.x, source.y);
            const beside = root.cellPos(g, Math.min(g.cols - 1, home.col + 1), home.row);
            const point = root.freePoint(screenName, next, beside.x, beside.y);
            destination = { id: destinationId, type: "group", name: root.nextFolderName(next, ""),
                icon: "folder", apps: [], x: point.x, y: point.y, addedAt: Date.now() };
            next.push(destination);
        }
        if (!destination)
            return "";
        if (destination.stack) {
            const point = root.freePoint(screenName, next, destination.x, destination.y);
            next.push(Object.assign({}, entry, point));
        } else {
            next = next.map(item => item.id === destinationId
                ? Object.assign({}, item, { apps: (item.apps ?? []).concat([entry]) }) : item);
        }
        return root.save(screenName, next) ? destinationId : "";
    }
    function removeApp(screenName, appId) {
        if (!root.locate(screenName, appId).where)
            return false;
        return root.save(screenName, root.withoutApps(root.itemsFor(screenName), new Set([appId])));
    }

    // Dissolve a group: its members return to the desktop as individual
    // tiles, fanning out from the group's own cell.
    function ungroup(screenName, groupId) {
        const g = root.grid(screenName);
        const items = root.itemsFor(screenName);
        const group = items.find(item => item.id === groupId && item.type === "group");
        if (!group)
            return;
        const rest = items.filter(item => item.id !== groupId);
        const taken = root.takenCells(g, rest);
        const home = root.cellOf(g, group.x, group.y);
        const members = (group.apps ?? []).map(app => {
            const cell = root.nearestFree(g, taken, home.col, home.row);
            taken.add(root.key(cell));
            return Object.assign({}, app, root.cellPos(g, cell.col, cell.row));
        });
        root.save(screenName, rest.concat(members));
    }

    function application(appId) {
        const entry = TaskbarApps.getCachedDesktopEntry(appId);
        return entry ? { id: entry.id, type: "app", name: entry.name, icon: entry.icon, path: "" } : null;
    }

    function launch(entry) {
        if ((entry.type === "directory" || entry.type === "file" || entry.type === "url") && entry.path) {
            Spawn.runApp(["xdg-open", entry.path], { label: entry.type });
        } else if (entry.path) {
            Spawn.runApp(["gio", "launch", entry.path], { label: entry.id });
        } else {
            ShellServices.AppLaunch.run(TaskbarApps.getCachedDesktopEntry(entry.id), null);
        }
        Qt.callLater(() => root.countLaunch(entry.id));
    }
    // "Most used" is fed here: the entry, wherever it lives - loose on any
    // screen or inside a group - gets one more launch.
    function countLaunch(itemId) {
        if (!Persistent.ready || Persistent.blockWrites)
            return;
        const bump = item => Object.assign({}, item, { launchCount: (item.launchCount ?? 0) + 1, lastUsed: Date.now() });
        let changed = false;
        const next = {};
        for (const name of Object.keys(root.screens)) {
            next[name] = root.itemsFor(name).map(item => {
                if (item.id === itemId) {
                    changed = true;
                    return bump(item);
                }
                if (item.type === "group" && (item.apps ?? []).some(app => app.id === itemId)) {
                    changed = true;
                    return Object.assign({}, item, { apps: item.apps.map(app => app.id === itemId ? bump(app) : app) });
                }
                return item;
            });
            if (root.options.keepSorted && root.options.sortBy === "used")
                next[name] = root.normalize(name, next[name]);
        }
        if (changed)
            root.writeAll(next);
    }

    // Only apps and app groups fold together. Files, folders and URLs retain
    // their own launch semantics; automatic stacks can still collect them.
    function isGroupable(item) {
        return (item.type === "app" || item.type === "group") && !item.stack;
    }

    // ── Badges ─────────────────────────────────────────────────────────────
    // Running apps, by the dock's own normalized id, and unread counts by
    // app name. Built once per change of the sources, looked up per icon.
    readonly property var runningIds: {
        const ids = new Set();
        for (const app of TaskbarApps.apps) {
            if (app.toplevels.length > 0)
                ids.add(TaskbarApps.normalizeAppId(app.appId));
        }
        return ids;
    }
    readonly property var notificationCounts: {
        const counts = {};
        const groups = Notifications.groupsByAppName ?? {};
        for (const name of Object.keys(groups))
            counts[String(name).toLowerCase()] = groups[name].notifications.length;
        return counts;
    }
    function appKey(item) {
        if (item.type !== "app")
            return "";
        if (item.path)
            return TaskbarApps.normalizeAppId(item.path.substring(item.path.lastIndexOf("/") + 1));
        return TaskbarApps.normalizeAppId(item.id);
    }
    function isRunning(item) {
        if (item.type === "group")
            return (item.apps ?? []).some(app => root.runningIds.has(root.appKey(app)));
        const k = root.appKey(item);
        return k !== "" && root.runningIds.has(k);
    }
    function unreadCount(item) {
        if (item.type === "group")
            return (item.apps ?? []).reduce((sum, app) => sum + root.unreadCount(app), 0);
        if (item.type !== "app")
            return 0;
        const byName = root.notificationCounts[String(item.name ?? "").toLowerCase()] ?? 0;
        if (byName > 0)
            return byName;
        const k = root.appKey(item);
        const tail = k.substring(k.lastIndexOf(".") + 1);
        return root.notificationCounts[k] ?? root.notificationCounts[tail] ?? 0;
    }

    // ── IPC ────────────────────────────────────────────────────────────────
    // For keybinds: `qs -c ii ipc call desktopIcons toggleHidden`.
    IpcHandler {
        target: "desktopIcons"
        function toggleHidden(): void {
            root.setHidden(!root.hidden);
        }
        function sort(by: string): void {
            const screen = Wm.focusedOutput ?? "";
            if (screen !== "")
                root.sortBy(screen, by);
        }
        function align(): void {
            const screen = Wm.focusedOutput ?? "";
            if (screen !== "")
                root.alignToGrid(screen);
        }
        function undo(): void {
            root.undo();
        }
        function biggerIcons(): void {
            root.stepIconScale(1);
        }
        function smallerIcons(): void {
            root.stepIconScale(-1);
        }
    }
}
