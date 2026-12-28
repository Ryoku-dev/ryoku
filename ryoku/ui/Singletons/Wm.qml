pragma Singleton

import QtQuick
import Quickshell
import Quickshell.WindowManager
import Quickshell.Wayland
import Ryoku.Bus

// Capability-shaped view of the window manager. The daemon provider owns the
// workspace and window state; Wayland protocols enrich it with handles and
// protocol-only flags. Consumers ask caps.*, never which compositor is running.
Singleton {
    id: root

    readonly property string sockPath: Bus.sockPath

    // Provider state is versioned by section. The ordinary topic carries
    // coalesced snapshots; focused-output changes use a compact topic because
    // cursor crossings are frequent. Each section is copied into a backing
    // property only when its own version moves, so a window drag leaves the
    // workspace join, keyboard feed and output list untouched.
    property var _v: null

    property bool _ready: false
    readonly property var emptyCaps: ({
        workspaces: false,
        specialWorkspace: false,
        workspaceMoveToOutput: false,
        windowWorkspaceMap: false,
        workspaceFullscreenState: false,
        windowGeometry: false,
        focusHistory: false,
        windowRules: false,
        layerRules: false,
        submap: false,
        globalShortcuts: false,
        focusGrab: false,
        workspaceSlideStyle: false,
        screenShader: false,
        plugins: false,
        liveConfigEval: false,
        configReload: false,
        animations: false,
        cursorSet: false,
        nativeOverview: false,
        overviewBackdrop: false,
        overviewState: false,
        outputPower: false,
        keyboardLayoutSwitch: false,
        monitorConfig: false,
        outputMirror: false,
        outputVrr: false,
        outputHdr: false,
        windowFloat: false,
        titleBar: false,
        windowPlace: false,
        targetedWindowControl: false,
        tiledLayout: false,
        stackingLayout: false,
        columnFill: false,
        sessionExit: false,
        nightLight: false,
        touchpadToggle: false,
        paletteBorder: false,
        persistentScreenCapture: false,
        keyboardGrabSharesPointer: false,
        popupsAboveWindows: false,
        nestedSession: false,
        perWorkspaceLayout: false,
        pointerPosition: false,
        hyprdrive: false,
        releaseBinds: false,
        bindRepeat: false,
        cleanReleaseBinds: false,
        screenCastPixels: false,
        cachedWindowBlur: false,
        blursEveryWindow: false
    })
    property var _caps: root.emptyCaps
    property string _workspaceModel: "fixed"
    property string _provider: ""
    property var _configFiles: []
    property string _focusedOutput: ""
    property var _outputs: []
    property bool _overviewOpen: false
    property string _keyboardLayout: ""
    property var _keyboardLayouts: []
    property var _winResidue: []
    property var _wsResidue: []

    readonly property bool ready: root._ready

    // Every capability key is always present as a boolean, so read Wm.caps.<name>
    // directly with no undefined guard.
    readonly property var caps: root._caps
    readonly property string workspaceModel: root._workspaceModel
    // The running window manager as the provider names itself, for display
    // only: behaviour asks caps, never this.
    readonly property string provider: root._provider

    readonly property string focusedOutput: root._focusedOutput
    readonly property var outputs: root._outputs
    readonly property var configFiles: root._configFiles

    // The compositor's native overview is open (niri). False on a compositor
    // with no overview event, so a blur gated on it simply stays off there.
    readonly property bool overviewOpen: root._overviewOpen

    // Active xkb layout name (human string) and the configured layout list.
    readonly property string keyboardLayout: root._keyboardLayout
    readonly property var keyboardLayouts: root._keyboardLayouts

    // Bound at declaration so the Wayland registry binds early; the lists fill in
    // asynchronously after connect.
    // Quickshell 0.3.2 aborts when this is read with no Wayland to ask.
    readonly property var _windowsets: Qt.platform.pluginName.startsWith("wayland") ? WindowManager.windowsets : []
    property var _toplevelModel: ToplevelManager.toplevels
    readonly property var toplevels: root._toplevelModel ? root._toplevelModel.values : []

    function outputByName(name) {
        const outs = root.outputs;
        for (let i = 0; i < outs.length; i++)
            if (outs[i].name === name)
                return outs[i];
        return null;
    }

    // The compositor's scale factor for an output, so a surface can convert
    // its logical rectangle back to physical pixels. 1 until the daemon has
    // reported that output.
    function outputScale(name) {
        const o = root.outputByName(name);
        return o && typeof o.scale === "number" && o.scale > 0 ? o.scale : 1;
    }

    // The provider owns workspace identity and state. ext-workspace-v1 enriches
    // matching names with protocol-only flags; it is a fallback only while the
    // provider list is empty.
    readonly property var workspaces: {
        const sets = root._windowsets || [];
        const byName = {};
        for (let i = 0; i < sets.length; i++)
            byName[sets[i].name] = sets[i];

        const residue = root._wsResidue || [];
        const out = [];
        if (residue.length > 0) {
            for (let i = 0; i < residue.length; i++) {
                const r = residue[i];
                const s = byName[r.name] || null;
                out.push({
                    id: r.id !== undefined && r.id !== "" ? String(r.id) : r.name,
                    name: r.name,
                    index: r.index !== undefined ? r.index : r.idx,
                    active: r.active === true,
                    urgent: s ? s.urgent === true : false,
                    canActivate: s ? s.canActivate === true : root.caps.workspaces === true,
                    windows: r.windows || 0,
                    occupied: (r.windows || 0) > 0,
                    fullscreen: r.fullscreen === true,
                    special: r.special === true,
                    output: r.output || "",
                    layout: r.layout || ""
                });
            }
            return out;
        }

        for (let i = 0; i < sets.length; i++) {
            const s = sets[i];
            out.push({
                id: s.name,
                name: s.name,
                active: s.active === true,
                urgent: s.urgent === true,
                canActivate: s.canActivate === true,
                windows: 0,
                occupied: false,
                fullscreen: false,
                special: false,
                output: "",
                layout: ""
            });
        }
        return out;
    }

    function workspaceById(id) {
        const list = root.workspaces;
        for (let i = 0; i < list.length; i++)
            if (list[i].id === id)
                return list[i];
        return null;
    }

    function workspaceByName(name) {
        const list = root.workspaces;
        for (let i = 0; i < list.length; i++)
            if (list[i].name === name)
                return list[i];
        return null;
    }

    // The workspace shown on the focused output.
    readonly property var focusedWorkspace: {
        const list = root.workspaces;
        for (let i = 0; i < list.length; i++)
            if (list[i].active && list[i].output === root.focusedOutput)
                return list[i];
        for (let i = 0; i < list.length; i++)
            if (list[i].active)
                return list[i];
        return null;
    }

    // True when the workspace shown on `name` holds a fullscreen window.
    function outputHasFullscreen(name) {
        const o = root.outputByName(name);
        if (!o || !o.activeWorkspace)
            return false;
        const key = String(o.activeWorkspace);
        const ws = root.workspaceById(key) || root.workspaceByName(key);
        const providerFullscreen = !!ws && ws.fullscreen === true;
        if (providerFullscreen || root.caps.workspaceFullscreenState === true)
            return providerFullscreen;
        const wins = root.windows;
        for (let i = 0; i < wins.length; i++) {
            const w = wins[i];
            if (String(w.workspace || "") === key
                    && String(w.output || "") === String(name)
                    && w.toplevel?.fullscreen === true)
                return true;
        }
        return false;
    }

    // Daemon window residue (identity, workspace, focus order, geometry) joined to
    // the foreign-toplevel handle for capture and activate. Keyed on
    // (appId, title, output); tied same-key windows pair in list order. Two
    // identical-title windows of one app on one output can swap handles.
    readonly property var windows: {
        const tls = root.toplevels;
        const buckets = ({});
        for (let i = 0; i < tls.length; i++) {
            const t = tls[i];
            // During output removal a toplevel's screens list can still hold an
            // entry for the destroyed screen, which reads as null.
            const scr = t.screens && t.screens.length ? t.screens[0] : null;
            const k = (t.appId || "") + "\u0000" + (t.title || "") + "\u0000"
                + (scr ? scr.name : "");
            (buckets[k] || (buckets[k] = [])).push(t);
        }
        const cursor = ({});
        const out = [];
        for (let i = 0; i < root._winResidue.length; i++) {
            const w = root._winResidue[i];
            const k = (w.appId || "") + "\u0000" + (w.title || "") + "\u0000" + (w.output || "");
            const arr = buckets[k];
            const at = cursor[k] || 0;
            const tl = (arr && at < arr.length) ? arr[at] : null;
            cursor[k] = at + 1;
            out.push({
                id: w.id,
                appId: w.appId || "",
                title: w.title || "",
                workspace: w.workspace || "",
                output: w.output || "",
                focusOrder: (typeof w.focusOrder === "number" ? w.focusOrder : -1),
                floating: w.floating === true,
                x: w.x || 0,
                y: w.y || 0,
                width: w.width || 0,
                height: w.height || 0,
                toplevel: tl
            });
        }
        return out;
    }

    // no toplevel handle and no defaults here, views that need those key their model off windows
    readonly property BusListModel windowRows: BusListModel {
        topic: "wm"
        path: "windows"
        key: "id"
        roles: ["id", "appId", "title", "workspace", "output"]
    }

    // The foreign-toplevel activated flag marks the focused window on every
    // compositor; focusOrder is only meaningful where caps.focusHistory is set,
    // so it is the fallback, and only for a window on a workspace its output is
    // showing: after a switch to an empty workspace nothing is activated, and
    // the last-focused window of the workspace just left must not read as focus.
    readonly property var _focusedCandidate: {
        const list = root.windows;
        for (let i = 0; i < list.length; i++)
            if (list[i].toplevel && list[i].toplevel.activated)
                return list[i];
        for (let i = 0; i < list.length; i++)
            if (list[i].focusOrder === 0 && root._windowIsShown(list[i]))
                return list[i];
        return null;
    }

    // False only when the compositor reports the window's workspace and its
    // output's shown workspace and they differ.
    function _windowIsShown(w) {
        const o = root.outputByName(w.output);
        if (!o || !o.activeWorkspace || !w.workspace)
            return true;
        return root._wsId(w.workspace) === root._wsId(o.activeWorkspace);
    }

    // windows rebuilds every object on any title change, so the focused one is
    // only replaced when one of its own fields moved; otherwise an unrelated
    // window retitling would fire every onFocusedWindowChanged listener.
    property var _focusedWindow: null
    readonly property var focusedWindow: root._focusedWindow

    function _sameWindow(a, b) {
        if (a === b)
            return true;
        if (!a || !b)
            return false;
        const keys = Object.keys(a);
        if (keys.length !== Object.keys(b).length)
            return false;
        for (let i = 0; i < keys.length; i++)
            if (a[keys[i]] !== b[keys[i]])
                return false;
        return true;
    }

    function _adoptFocused() {
        const next = root._focusedCandidate;
        if (!root._sameWindow(root._focusedWindow, next))
            root._focusedWindow = next;
    }

    on_FocusedCandidateChanged: root._adoptFocused()

    function windowsOnWorkspace(key) {
        const workspace = root._wsId(key);
        const list = root.windows;
        const out = [];
        for (let i = 0; i < list.length; i++)
            if (String(list[i].workspace) === workspace)
                out.push(list[i]);
        return out;
    }

    // ---- actions ----
    // Each names a neutral action, gates on the capability action.go maps it to
    // (empty capability = always allowed), and rides the daemon `wm.act` call.
    function _act(action, cap, args) {
        if (cap !== "" && root.caps[cap] !== true)
            return;
        root._call("wm.act", { action: action, args: args });
    }

    // Request/response variant: cb receives the wm.act result string, "" on a
    // gated-out call or failure. Used where an action reports state to restore.
    function _actResult(action, cap, args, cb) {
        if (cap !== "" && root.caps[cap] !== true) {
            if (cb) cb("");
            return;
        }
        Bus.call("wm.act", { action: action, args: args }, (ok, result) => {
            if (cb) cb(ok && typeof result === "string" ? result : "");
        });
    }

    // Acknowledged action variant for mutations that must not be persisted
    // until the compositor confirms them. cb(success, error) runs exactly once
    // for a reply; capability rejection is an immediate failure.
    property var _pending: ({})
    property int _nextId: 0
    function _actStatus(action, cap, args, cb) {
        if (cap !== "" && root.caps[cap] !== true) {
            if (cb) cb(false, "unsupported capability: " + cap);
            return;
        }
        const id = ++root._nextId;
        const pending = { status: true, callback: cb, deadline: Date.now() + 8000, request: 0 };
        root._pending[id] = pending;
        statusExpiry.running = true;
        pending.request = Bus.call("wm.act", { action: action, args: args }, (ok, result, error) => {
            if (root._pending[id] !== pending)
                return;
            delete root._pending[id];
            statusExpiry.running = root._hasStatusPending();
            if (!pending.callback)
                return;
            if (ok)
                pending.callback(true, "");
            else
                pending.callback(false, error === "disconnected"
                    ? "window-manager control connection closed"
                    : String(error || "window-manager action failed"));
        });
    }

    function focusWindow(id) { root._act("window.focus", "", [String(id)]); }
    function closeWindow(id) { root._act("window.close", "", [String(id)]); }
    function focusApp(appId) { root._act("app.focus", "", [String(appId)]); }
    function floatWindow(id) { root._act("window.float", "windowFloat", [String(id)]); }
    // Position is output-relative and all dimensions are logical pixels. The
    // provider validates the opaque id and output rather than silently falling
    // back to the focused window or output. cb(success, error) is optional.
    function placeWindow(id, x, y, width, height, output, cb) {
        root._actStatus("window.place", "windowPlace", [
            String(id), String(Math.round(x)), String(Math.round(y)),
            String(Math.round(width)), String(Math.round(height)), String(output)
        ], cb);
    }
    // Actions take Workspace.ID. Most callers already pass that opaque key;
    // display names remain accepted for older widgets that address a workspace
    // by its label.
    function _wsId(key) {
        const k = String(key);
        const list = root.workspaces;
        for (let i = 0; i < list.length; i++)
            if (String(list[i].id) === k)
                return k;
        for (let i = 0; i < list.length; i++)
            if (String(list[i].name) === k)
                return String(list[i].id);
        return k;
    }

    function moveWindowToWorkspace(id, ws) { root._act("window.moveToWorkspace", "workspaces", [String(id), root._wsId(ws)]); }

    function focusWorkspace(ws) { root._act("workspace.focus", "workspaces", [root._wsId(ws)]); }
    function cycleWorkspace(delta) { root._act("workspace.cycle", "workspaces", [String(delta)]); }
    function moveWorkspaceToOutput(ws, output) { root._act("workspace.moveToOutput", "workspaceMoveToOutput", [root._wsId(ws), String(output)]); }
    function toggleSpecialWorkspace(name) { root._act("workspace.toggleSpecial", "specialWorkspace", [String(name || "")]); }

    function cycleKeyboardLayout() { root._act("keyboard.cycleLayout", "keyboardLayoutSwitch", []); }
    function setCursor(theme, size) { root._act("cursor.set", "cursorSet", [String(theme), String(size)]); }
    function reloadConfig(scope) { root._act("config.reload", "configReload", [String(scope || "")]); }
    function setOutputPower(output, on) { root._act("output.power", "outputPower", [on ? "on" : "off", String(output)]); }
    function toggleOverview() { root._act("overview.toggle", "nativeOverview", []); }
    function enterSubmap(name) { root._act("submap.enter", "submap", [String(name)]); }
    function resetSubmap() { root._act("submap.reset", "submap", []); }

    // Live exclusive tweaks. screenShader takes a shader name; focusFollowsMouse
    // sets a follow mode and reports the previous one to cb for the caller to
    // restore.
    function setScreenShader(name) { root._act("decoration.screenShader", "screenShader", [String(name || "")]); }
    function setFocusFollowsMouse(mode, cb) { root._actResult("input.focusFollowsMouse", "liveConfigEval", [String(mode)], cb); }
    function setWorkspaceLayout(ws, layout) { root._act("workspace.layout", "tiledLayout", [String(ws), String(layout)]); }

    // Where the pointer is, for a surface that opens under a pointer that is
    // not moving: cb receives { output, x, y } in output-local logical pixels,
    // or null where the compositor cannot say.
    function locatePointer(cb) {
        root._actResult("pointer.locate", "pointerPosition", [], result => {
            let position = null;
            try {
                position = result ? JSON.parse(result) : null;
            } catch (e) {
                position = null;
            }
            cb(position && typeof position.output === "string" && isFinite(position.x) && isFinite(position.y) ? position : null);
        });
    }

    // ---- transport ----
    // The full topic moves only the sections that changed. Focus arrives on a
    // compact topic so crossing an output never makes the GUI thread parse the
    // output, workspace and window lists again. Versions make the two topics
    // safe to apply in either order, they reset when the daemon restarts
    function _version(frameVersions, key) {
        const n = frameVersions ? frameVersions[key] : undefined;
        return typeof n === "number" ? n : 0;
    }

    function _newer(frameVersions, key) {
        const previous = root._v && typeof root._v[key] === "number" ? root._v[key] : -1;
        return root._version(frameVersions, key) > previous;
    }

    function _mark(frameVersions, key) {
        if (root._v === null)
            root._v = ({});
        root._v[key] = root._version(frameVersions, key);
    }

    function _apply(frame) {
        try {
            if (!frame || typeof frame !== "object" || Array.isArray(frame))
                return;
            const v = frame.versions;
            if (!v) {
                root._v = null;
                root._ready = frame.ready === true;
                root._caps = frame.caps || root.emptyCaps;
                root._workspaceModel = frame.workspaceModel || "fixed";
                root._provider = frame.provider || "";
                root._configFiles = frame.configFiles || [];
                root._focusedOutput = frame.focusedOutput || "";
                root._outputs = frame.outputs || [];
                root._overviewOpen = frame.overviewOpen === true;
                root._keyboardLayout = frame.keyboardLayout || "";
                root._keyboardLayouts = frame.keyboardLayouts || [];
                root._winResidue = frame.windows || [];
                root._wsResidue = frame.workspaces || [];
                return;
            }
            if (root._newer(v, "ready")) {
                root._ready = frame.ready === true;
                root._caps = frame.caps || root.emptyCaps;
                root._workspaceModel = frame.workspaceModel || "fixed";
                root._provider = frame.provider || "";
                root._configFiles = frame.configFiles || [];
                root._mark(v, "ready");
            }
            if (root._newer(v, "windows")) {
                root._winResidue = frame.windows || [];
                root._mark(v, "windows");
            }
            if (root._newer(v, "workspaces")) {
                root._wsResidue = frame.workspaces || [];
                root._mark(v, "workspaces");
            }
            if (root._newer(v, "focus")) {
                root._focusedOutput = frame.focusedOutput || "";
                root._mark(v, "focus");
            }
            if (root._newer(v, "outputs")) {
                root._outputs = frame.outputs || [];
                root._mark(v, "outputs");
            }
            if (root._newer(v, "keyboard")) {
                root._keyboardLayout = frame.keyboardLayout || "";
                root._keyboardLayouts = frame.keyboardLayouts || [];
                root._mark(v, "keyboard");
            }
            if (root._newer(v, "overview")) {
                root._overviewOpen = frame.overviewOpen === true;
                root._mark(v, "overview");
            }
        } catch (e) {
        }
    }

    function _applyFocus(frame) {
        try {
            if (!frame || typeof frame !== "object" || Array.isArray(frame))
                return;
            const v = typeof frame.version === "number" ? frame.version : 0;
            const previous = root._v && typeof root._v.focus === "number" ? root._v.focus : -1;
            if (v <= previous)
                return;
            root._focusedOutput = frame.focusedOutput || "";
            if (root._v === null)
                root._v = ({});
            root._v.focus = v;
        } catch (e) {
        }
    }

    function _call(method, args) {
        Bus.call(method, args);
    }

    function _hasStatusPending() {
        const ids = Object.keys(root._pending);
        for (let i = 0; i < ids.length; i++) {
            const pending = root._pending[ids[i]];
            if (pending && pending.status === true)
                return true;
        }
        return false;
    }

    // cancel the queued call too or a reconnect applies a mutation the caller saw fail
    function _failStatusPending(error, expiredOnly) {
        const now = Date.now();
        const ids = Object.keys(root._pending);
        for (let i = 0; i < ids.length; i++) {
            const id = ids[i];
            const pending = root._pending[id];
            if (!pending || pending.status !== true
                    || (expiredOnly === true && pending.deadline > now))
                continue;
            delete root._pending[id];
            Bus.cancel(pending.request);
            if (pending.callback)
                pending.callback(false, error);
        }
        statusExpiry.running = root._hasStatusPending();
    }

    Timer {
        id: statusExpiry
        interval: 500
        repeat: true
        onTriggered: root._failStatusPending("window-manager action timed out", true)
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (!Bus.connected)
                root._v = null;
        }
    }

    Component.onCompleted: {
        root._adoptFocused();
        Bus.subscribe("wm", root._apply);
        Bus.subscribe("wm.focus", root._applyFocus);
    }
}
