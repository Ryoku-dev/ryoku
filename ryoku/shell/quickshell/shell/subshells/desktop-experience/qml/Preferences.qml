pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import shell.services
import "Layouts.js" as L
import "Catalogue.js" as C

Singleton {
    id: root
    readonly property string directory: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/ryoku/"
    property var data: C.upgrade(L.initial(), L)
    property var previous: null
    property bool ready: false
    property string message: ""
    readonly property var limits: Object.assign({}, L.appearanceLimits, {
            keys: [0, 1, 0],
            background: [0, 2, 0],
            palette: [0, 3, 0],
            widgetAlign: [0, 2, 1],
            opacity: [45, 100, 82],
            curve: [6, 40, 24],
            dock: [30, 80, 48],
            zoom: [0, 65, 38],
            island: [160, 420, 228],
            speed: [40, 180, 80],
            edge: [0, 3, 0],
            align: [0, 2, 1],
            quality: [0, 2, 1],
            width: [140, 360, 224],
            shelf: [0, 1, 1],
            shelfWeather: [0, 1, 1],
            shelfMusic: [0, 1, 1],
            hide: [0, 2, 0],
            reduce: [0, 1, 0],
            border: [0, 3, 1],
            position: [0, 2, 1],
            minutes: [1, 90, 25],
            breakMinutes:[1,30,5],
            inset: [0, 48, 8],
            blur: [0, 100, 8],
            glassTint: [0, 85, 56],
            glassLiquid: [0, 300, 250],
            glassBlur: [1, 100, 80],
            shadow: [0, 1, 1],
            playerMode:[0,3,2],
            vinylMaterial:[0,2,2],
            beatsEnabled:[0,1,0],
            beatsWidth:[8,36,15],
            beatsGlow:[25,100,75]
        })
    function spaceStyle(name, key, value) {
        const profile = screen(name)
        const layouts = profile.layouts.slice()
        const active = layouts[profile.index]
        const appearance = Object.assign({}, active.appearance, {[key]: Math.round(value)})
        layouts[profile.index] = Object.assign({}, active, {appearance})
        setScreen(name, {layouts})
    }
    function launchGroup(layout, output) {
        const ws = Wm.workspaces.find(w => w.id === layout.workspace && w.canActivate && (!w.output || w.output === output));
        if (ws)
            Wm.focusWorkspace(ws.id);
        for (const id of layout.workflow) {
            const entry = DesktopEntries.byId(id);
            if (entry)
                AppLaunch.run(entry);
        }
    }
    function get(key) {
        const limit = limits[key], v = data.style[key];
        return Number.isInteger(v) ? Math.min(limit[1], Math.max(limit[0], v)) : limit[2];
    }
    readonly property int quality: Perf.blurDisabled ? 0 : get("quality")
    readonly property bool reduced: Motion.reduce || !!get("reduce")
    function ms(t) {
        return reduced ? 0 : Math.round(t * 100 / get("speed"));
    }
    function save(next) {
        if (!ready || !C.valid(next,L)) {
            message = "Cannot save this layout";
            return;
        }
        data = next;
        disk.setText(JSON.stringify(data));
    }
    function style(key, v) {
        save(Object.assign({}, data, {
            style: Object.assign({}, data.style, {
                [key]: Math.round(v)
            })
        }));
    }
    function docks(name) {
        return data.docks["output:" + name] || C.forScreen(screen(name),data.style,L);
    }
    function setDocks(name, state, remember=false) {
        if (remember) previous = data;
        save(Object.assign({},data,{docks:Object.assign({},data.docks,{["output:"+name]:state})}));
    }
    function editDock(name, space) {
        const d=docks(name), spaces=d.spaces.slice();
        spaces[d.index]=space;
        setDocks(name,{index:d.index,spaces});
    }
    function screen(name) {
        return data.screens["output:" + name] || L.profile();
    }
    function setScreen(name, obj) {
        const docks=Object.assign({},data.docks,{["output:"+name]:root.docks(name)});
        save(Object.assign({}, data, {docks,
            screens: Object.assign({}, data.screens, {
                ["output:" + name]: Object.assign({},screen(name),obj)
            })
        }));
    }
    function read(text, importing) {
        try {
            const source = JSON.parse(text);
            const next = C.upgrade(source,L);
            if (!importing && source.version === 1) {
                data = next;
                recovery.path = directory + "desktop-experience.backup-" + Date.now() + ".json";
                recovery.setText(text);
                return;
            }
            if (importing) {
                previous = data;
                save(next);
                message = "Imported preset";
            } else {
                data = next;
                ready = true;
            }
        } catch (err) {
            message = "Invalid configuration. Original file preserved.";
        }
    }
    function restore() {
        if (previous) {
            const value = previous;
            previous = data;
            save(value);
            message = "Restored";
        }
    }
    function reset() {
        if (!ready)
            return;
        previous = data;
        save(C.upgrade(L.initial(),L));
        message = "Reset";
    }
    function exportPreset() {
        if (!ready)
            return;
        preset.setText(JSON.stringify(data, null, 2));
    }
    function importPreset() {
        if (!ready)
            return;
        reader.path = preset.path;
    }
    FileView {
        id: recovery
        preload: false
        atomicWrites: true
        onSaved: { root.ready = true; root.save(root.data); }
        onSaveFailed: root.message = "Backup failed. Saving disabled."
    }
    FileView {
        id: disk
        path: root.directory + "desktop-experience.json"
        atomicWrites: true
        printErrors: false
        onLoaded: root.read(text(), false)
        onLoadFailed: error => {
            if (error === FileViewError.FileNotFound)
                root.ready = true;
            else
                root.message = "Configuration unavailable. Saving disabled.";
        }
        onSaveFailed: root.message = "Could not save preferences"
    }
    FileView {
        id: reader
        printErrors: false
        preload: true
        onLoaded: {
            const raw = text();
            path = "";
            root.read(raw, true);
        }
        onLoadFailed: error => {
            if (!path)
                return;
            path = "";
            root.message = "No readable preset";
        }
    }
    FileView {
        id: preset
        path: root.directory + "desktop-experience.preset.json"
        preload: false
        printErrors: false
        atomicWrites: true
        onSaved: root.message = "Exported desktop-experience.preset.json"
        onSaveFailed: root.message = "Export failed"
    }
}
