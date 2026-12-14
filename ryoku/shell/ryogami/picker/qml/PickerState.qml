import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

QtObject {
    id: state

    property LibraryView view
    property CardField field

    property string collection: "wallpapers"
    property SettingValue _displayMode: SettingValue { key: "components.wallpaperSelector.displayMode" }
    readonly property string mode: {
        var v = state._displayMode.value
        return (v === undefined || v === null || v === "") ? "slices" : String(v)
    }

    // The setting decides how each open starts; the keymap toggle flips it until the picker hides.
    property var filterBarOverride: null
    property bool overFilterBar: false
    readonly property string barMode: String(state._barVisibility.value || "always")
    readonly property bool filterBarShown: state.searchOpen || state.filtersOpen
        || (state.filterBarOverride ?? (state.barMode === "always" || (state.barMode === "hover" && state.overFilterBar)))
    onBarModeChanged: state.filterBarOverride = null
    property bool filtersReady: false
    property bool _startPending: false
    property bool searchOpen: false
    property string searchMode: "tags"   // "tags" | "describe"
    property bool helpOpen: false

    property string sheet: ""             // "" when none
    property var sheetArgs: ({})
    // True while an open sheet wants the card scene visible through it (a folio design section).
    property bool sceneThrough: false

    property bool filtersOpen: false

    // Shared with the island layer, which draws every sheet and drawer in one blob field.
    property real chromeBottom: 0
    property real chromeRight: 0
    property real settingsAnchorX: 0
    property real downloadAnchorX: 0
    property string drawerKey: ""
    property real drawerAnchorX: 0
    property rect drawerTarget: Qt.rect(0, 0, 0, 0)
    property real drawerProgress: 0
    readonly property real drawerGap: 14
    readonly property rect drawerNow: {
        var p = Math.max(0, Math.min(1, state.drawerProgress))
        var t = state.drawerTarget
        var bud = 56
        var x0 = state.drawerAnchorX - bud / 2
        var y0 = state.chromeBottom + state.drawerGap
        function mix(a, b, k) { return a + (b - a) * k }
        var pw = Math.min(1, p * 1.25)
        return Qt.rect(mix(x0, t.x, pw), mix(y0, t.y, p), mix(bud, t.width, pw), mix(0, t.height, p))
    }

    property rect searchIsland: Qt.rect(0, 0, 0, 0)
    property rect searchPanelNow: Qt.rect(0, 0, 0, 0)
    property real searchProgress: 0

    property bool themeBarOpen: false
    property bool riceWorkshopOpen: false
    property var riceEntry: null
    // The rice share dialog: "save" names a capture of this desktop, "export" writes
    // riceShareEntry to a folder, "import" installs a folder someone shared, "submit" sends
    // riceShareEntry to the Store.
    property string riceShare: ""
    property var riceShareEntry: null
    // Hidden for a picture or a sign-in, and about to come back to the same dialog.
    property bool away: false
    property bool multipickerOpen: false
    property int multipickerRow: -1

    property string monitor: ""           // output name the picker opened on
    function currentWorkspace() {
        const list = Wm.workspaces ?? []
        for (let i = 0; i < list.length; ++i) {
            const workspace = list[i]
            if (workspace.active && (!state.monitor || workspace.output === state.monitor)) {
                return {
                    "id": String(workspace.id ?? ""),
                    "name": String(workspace.name ?? ""),
                    "output": String(workspace.output || state.monitor || "")
                }
            }
        }
        return null
    }

    readonly property string currentWorkspaceName: {
        const workspace = state.currentWorkspace()
        if (!workspace)
            return ""
        return workspace.name || workspace.id
    }
    property bool shown: false

    // Restoring the last card and mapping the window under a stationary
    // pointer are not requests to repaint the desktop.
    property int previewRow: -1
    readonly property var previewEntry: state.view && state.previewRow >= 0 && state.previewRow < state.view.count
        ? state.view.get(state.previewRow) : null
    readonly property string hoverKey: state.previewEntry?.key || ""
    readonly property string hoverType: state.previewEntry?.type || "static"
    property Connections _browse: Connections {
        target: state.field
        function onBrowsed(row) {
            if (state._hoverActive)
                state.previewRow = row
        }
    }

    signal toastRequested(string message, string kind)
    signal hideRequested()
    signal showRequested()

    property SettingValue _applyOnMonitor: SettingValue { key: "general.applyOnPickerMonitor" }
    property SettingValue _closeOnSelection: SettingValue { key: "general.closeOnSelection" }
    property SettingValue _startPosition: SettingValue { key: "components.wallpaperSelector.startPosition" }
    property SettingValue _lastApplied: SettingValue { key: "components.wallpaperSelector.lastAppliedKey" }
    property SettingValue _livePreview: SettingValue { key: "selector.livePreview" }
    property SettingValue _shellHover: SettingValue { key: "shell.hoverPreview" }
    property SettingValue _barVisibility: SettingValue { key: "general.filterBarVisibility" }

    property Connections _livePreviewConn: Connections {
        target: state._livePreview
        function onValueChanged() {
            if (state._bool(state._livePreview))
                return
            state._hoverDwell.stop()
            Theme.previewPalette = null
            Daemon.call("wall.preview.clear", {})
        }
    }

    function _bool(sv) { return sv && sv.value === true }

    function setCollection(name) {
        if (state.collection === name)
            return
        state.collection = name
        if (state.view)
            state.view.collection = name
    }

    // Editors still being rebuilt for the new picker. Their entry points show Soon.
    readonly property var comingSoon: ["themeDesigner", "playlists", "schedule", "effects"]
    function isComingSoon(name) { return state.comingSoon.indexOf(name) >= 0 }

    function openSheet(name, args) {
        if (state.isComingSoon(name)) {
            state.toast(I18n.tr("Coming soon"), "info")
            return
        }
        state.sheetArgs = args || ({})
        state.sheet = name
    }
    function closeSheet() {
        state.sheet = ""
        state.sheetArgs = ({})
    }

    function openBrowser(provider) {
        state.openSheet("browser", { provider: provider || "" })
    }

    function toast(message, kind) {
        state.toastRequested(message, kind || "info")
    }

    function openRiceShare(mode, entry) {
        state.riceShareEntry = entry || null
        state.riceShare = mode
    }
    function openStore() {
        Quickshell.execDetached(["ryostore", "open", "rices"])
        state.hideRequested()
    }
    function closeRiceShare() {
        state.riceShare = ""
        state.riceShareEntry = null
    }

    function runAction(id, args) {
        Daemon.call("settings.action", { id: id, args: args || ({}) }, function(result, error) {
            if (error)
                state.toast(error.message || I18n.tr("That action could not be completed."), "error")
            else if (result && result.result && result.result.message)
                state.toast(result.result.message, "info")
        })
    }

    function applyRow(row, chooseDisplays) {
        if (!state.view)
            return
        var e = state.view.get(row)
        if (!e || !e.key)
            return
        if (state.collection === "themes") {
            // A theme tile is the fixed-palette choice; the daemon applies it and the masthead's
            // wallpaper-colours toggle reads the same policy, so the two never disagree.
            if (e.key === "Wallpaper") {
                Settings.set("theme.policy", "wallpaper")
            } else {
                Settings.set("theme.staticTheme", e.key)
                Settings.set("theme.policy", "fixed")
            }
            if (state._bool(state._closeOnSelection))
                state.hideRequested()
            return
        }
        if (state.collection === "rices") {
            state.riceEntry = Library.entry("rices", e.key)
            state.riceWorkshopOpen = true
            return
        }
        if (chooseDisplays) {
            state.multipickerRow = row
            state.multipickerOpen = true
            return
        }
        var full = Library.entry(state.collection, e.key)
        var outs = state.applyTargets()
        state._applyWall(full && full.key ? full : e, outs, ({}), ({}))
        if (state._bool(state._closeOnSelection))
            state.hideRequested()
    }

    function applyEntry(entry, outputs, audioMap, volumeMap, target) {
        if (!entry)
            return
        state._applyWall(entry, outputs, audioMap, volumeMap, target)
        state.multipickerOpen = false
        if (state._bool(state._closeOnSelection))
            state.hideRequested()
    }

    function applyTargets() {
        return (state._bool(state._applyOnMonitor) && state.monitor) ? [state.monitor] : []
    }

    function _applyWall(entry, outputs, audioMap, volumeMap, target) {
        var type = entry.type || "static"
        var params = { type: type, outputs: outputs || [] }
        if (type === "we")
            params.we_id = entry.weId || entry.we_id || entry.key
        else
            params.path = entry.path || entry.videoFile || entry.key
        if (target && target.kind === "workspace") {
            params.target = "workspace"
            params.workspace = target.workspace || state.currentWorkspace()
        }
        if (audioMap && Object.keys(audioMap).length > 0)
            params.outputs_audio = audioMap
        if (volumeMap && Object.keys(volumeMap).length > 0)
            params.outputs_volume = volumeMap
        Daemon.call("wall.apply", params, function(result, error) {
            if (error)
                state.toast(error.message || I18n.tr("This wallpaper could not be applied."), "error")
        })
    }

    function toggleFavourite(row) {
        if (!state.view || (state.collection !== "wallpapers" && state.collection !== "workshop"))
            return
        var e = state.view.get(row)
        if (!e || !e.key)
            return
        Daemon.call("wall.set_favourite", { key: e.key, favourite: !e.favourite })
    }

    function closeTopLayer() {
        if (state.sheet !== "") { state.closeSheet(); return true }
        if (state.filtersOpen) { state.filtersOpen = false; return true }
        if (state.multipickerOpen) { state.multipickerOpen = false; return true }
        if (state.riceShare !== "") { state.closeRiceShare(); return true }
        if (state.riceWorkshopOpen) { state.riceWorkshopOpen = false; return true }
        if (state.themeBarOpen) { state.themeBarOpen = false; return true }
        if (state.helpOpen) { state.helpOpen = false; return true }
        if (state.searchOpen) { state.searchOpen = false; return true }
        if (state.field && state.field.flippedIndex >= 0) { state.field.unflip(); return true }
        return false
    }
    function goBack() {
        if (!state.closeTopLayer())
            state.hideRequested()
    }

    function _currentWallpaperKey() {
        var current = Library.currentByOutput
        var key = current[state.monitor]
        if (!key) {
            for (var output in current) {
                key = current[output]
                break
            }
        }
        return key || ""
    }

    function _settleStartPosition(allowFallback) {
        if (!state._startPending || !state.shown || !state.filtersReady
                || !state.field || !state.view || state.view.count <= 0)
            return
        var key = state._currentWallpaperKey()
        if (!key && !allowFallback)
            return
        var index = key ? state.view.indexOfKey(key) : -1
        if (index < 0)
            index = state.view.newestIndex()
        state.field.currentIndex = index >= 0 ? index : 0
        state._startPending = false
    }

    function applyStartPosition() {
        if (!state.field || !state.view)
            return
        var mode = state._startPosition.value ? String(state._startPosition.value) : "applied"
        state._startPending = false
        if (mode === "browsing")
            return
        if (mode === "beginning") {
            state.field.currentIndex = 0
            return
        }
        state._startPending = true
        Library.refreshOutputs()
        state._settleStartPosition(false)
    }

    function openInitialSearch() {
        if (state.shown && state.filtersReady && state.sheet === "" && Settings.value("general.searchAlwaysVisible"))
            state.searchOpen = true
    }
    onFiltersReadyChanged: {
        if (state.filtersReady) {
            state._settleStartPosition(false)
            state.openInitialSearch()
        }
    }

    property Connections _libraryConn: Connections {
        target: Library
        function onCurrentChanged() { state._settleStartPosition(true) }
        function onChanged(collection) { state._settleStartPosition(false) }
    }

    readonly property bool _hoverActive: state.shown && state.sheet === "" && !state.searchOpen && !state.multipickerOpen
    property Timer _hoverDwell: Timer {
        interval: 50
        onTriggered: state._pushHover()
    }
    onHoverKeyChanged: if (state._hoverActive) state._hoverDwell.restart()
    onHoverTypeChanged: if (state._hoverActive) state._hoverDwell.restart()

    // Accepts either chrome role names or the desktop's material names.
    function _chromePalette(p) {
        if (!p)
            return null
        function has(k) { return typeof p[k] === "string" && p[k].length > 0 }
        return {
            primary: has("primary") ? p.primary : undefined,
            primaryText: has("primaryText") ? p.primaryText : (has("onPrimary") ? p.onPrimary : undefined),
            surface: has("surface") ? p.surface : undefined,
            surfaceText: has("surfaceText") ? p.surfaceText : (has("onSurface") ? p.onSurface : undefined),
            surfaceVariant: has("surfaceVariant") ? p.surfaceVariant : undefined,
            surfaceContainer: has("surfaceContainer") ? p.surfaceContainer : undefined,
            background: has("background") ? p.background : undefined,
            outline: has("outline") ? p.outline : undefined,
            tertiary: has("tertiary") ? p.tertiary : undefined
        }
    }

    function _pushHover() {
        if (!state._hoverActive)
            return
        var key = state.hoverKey
        if (state._bool(state._livePreview)) {
            if (key) {
                Daemon.call("palette.preview", { key: key }, function(result, error) {
                    if (!state._hoverActive || !state._bool(state._livePreview) || state.hoverKey !== key)
                        return
                    Theme.previewPalette = (!error && result) ? state._chromePalette(result) : null
                })
                // The desktop previews the hovered still beside its palette;
                // a video or a scene has no still for the daemon to paint.
                if (state.hoverType === "static")
                    Daemon.call("wall.preview", { key: key, outputs: state.applyTargets() })
                else
                    Daemon.call("wall.preview.clear", {})
            } else {
                Theme.previewPalette = null
                Daemon.call("wall.preview.clear", {})
            }
        }
        if (state._bool(state._shellHover) && !state._bool(state._livePreview))
            Daemon.call("palette.hover", key ? { key: key } : ({}))
    }

    onShownChanged: {
        if (state.shown && state.away) {
            state.away = false
        } else if (state.shown) {
            state.filterBarOverride = null
            state.applyStartPosition()
            state.openInitialSearch()
        } else {
            state._startPending = false
            state.previewRow = -1
            state._hoverDwell.stop()
            if (Theme.previewPalette)
                Theme.previewPalette = null
            Daemon.call("wall.preview.clear", {})
            if (state._bool(state._shellHover))
                Daemon.call("palette.hover", ({}))
            Settings.flush()
            state.closeSheet()
            state.multipickerOpen = false
            state.helpOpen = false
            state.searchOpen = false
            state.themeBarOpen = false
            state.riceWorkshopOpen = false
            if (!state.away)
                state.closeRiceShare()
        }
    }

    property Connections _daemonConn: Connections {
        target: Daemon
        function onEvent(name, data) {
            if (name === "ryogami.wall.applied") {
                var k = (data && data.key) ? data.key : ""
                if (k)
                    Settings.set("components.wallpaperSelector.lastAppliedKey", k)
            }
        }
    }
}
