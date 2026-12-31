import QtQuick
import QtQuick.Effects
import Quickshell
import Quickshell.Wayland
import Quickshell.Io
import Quickshell.Widgets
import Ryoku.Ui
import Ryoku.Ui.Singletons
import Lithic as L
import shell.modules.desktop.Singletons
import "clock"
import "calendar"
import "music"
import "aio"
import "stats"
import "weather"
import "notes"
import "dayprogress"
import "shape"
import "ContributedWidgets.js" as ContributedWidgets
import "WindowPresence.js" as WindowPresence
import Ryoku.PluginKit
import shell.services as Services
import "../stage"
import "../stage/Singletons" as StageCfg
import stage as Stage
import stage.modules.ii.editMode as StageEdit
import stage.modules.ii.background as StageBg
import stage.modules.ii.background.shortcuts as StageShortcuts
import stage.modules.common as StageIsland
import stage.modules.common.widgets as StageWidgets
import stage.services as StageServices
import "../visualizer/Singletons" as VizCfg
import "../visualizer" as Viz
import "../wallpaper" as WallpaperMod

// desktop widgets layer: WlrLayer.Bottom (below windows), instantiated once per
// monitor by the main shell, carrying the clock. only clicks on bare wallpaper
// land here, so windows above keep their input. drag = move (snaps to the
// fade-in grid), right-click a widget = its menu, right-click empty = global
// menu. every knob is live from Config; drag, menus and Ryoku Settings all
// write the same file, so surfaces retune with no reload.
Scope {
    id: root

    // the monitor this instance renders on, bound by the main shell per screen.
    property var screen
    property bool surfaceReady: false
    // controller hook; the desktop layer defaults on.
    property bool active: true
    property bool widgetsEnabled: true
    // The active subshell or bar style draws its own desktop widgets, so
    // Ryoku's widgets and the deck frost stay off while it does.
    readonly property bool itemOwnsWidgets: Services.Shells.owns("widgets")
    readonly property bool widgetsShown: root.widgetsEnabled && !root.itemOwnsWidgets
    property string wallpaperUrl: ""
    property string wallpaperPath: ""
    property string wallpaperFit: "Cover"
    property var wallpaperTransition: null
    property var wallpaperLayout: null
    property string videoUrl: ""
    // The in-shell clip's audio, threaded from the wallpaper bridge to the
    // backdrop's player: muted by default, volume 0-100.
    property bool videoMuted: true
    property int videoVolume: 100
    property bool videoPaused: false
    // The ryogami-live yield flag (default "ryogami" engine): hide the painter
    // while the C player owns the background layer.
    property bool wallpaperLive: false
    property bool scenePointer: false

    // Stage z-ordering (docs/stage.md): behind-layers sit below the widgets
    // while front layers and explicit lifts sit above; video and live walls have no artifacts.
    // one picture fills this screen: no collage and no centred layout drawn over it
    readonly property bool wallpaperWhole: !root.wallpaperLayout || root.wallpaperLayout.mode === "off"
        || (root.wallpaperLayout.mode === "centered" && root.wallpaperLayout.onlyWhenLocked
            && !Services.Presence.locked)
    readonly property string stageMode: (root.videoUrl === "" && !root.wallpaperLive && root.wallpaperWhole)
        ? StageCfg.StageBackend.effectFor(root.wallpaperPath) : "off"
    readonly property bool stageOn: root.stageMode !== "off"
    readonly property bool stageCut: root.stageMode === "depth"
        || root.stageMode === "parallax"
    readonly property bool stageSpatial: root.stageOn
        && (root.wallpaperFit === "Cover" || root.wallpaperFit === "Fill")
        && StageCfg.StageBackend.spatialFor(root.wallpaperPath)
    function widgetZ(id) {
        if (!root.stageOn)
            return 0;
        return (StageCfg.Config.isFront(root.stageMode, id) ? 5 : 3)
            + root.widgetDepth(id) * 0.01;
    }
    function widgetDepth(id) {
        return Config.widgetDepth(id, root.monitorName);
    }
    readonly property var stageState: Services.ShellState.forScreen(root.screen)
    // Cut layers and Stage composing keep the visualizer inside the frosted content.
    readonly property bool hostsVisualizer: VizCfg.Config.enabled
        && (root.stageComposing
            || (root.stageOn && !(root.stageState && root.stageState.visualizerOverlay)))
    readonly property bool plainVisualizer: VizCfg.Config.enabled
        && !root.hostsVisualizer
        && !(root.stageState && root.stageState.visualizerOverlay)
    readonly property string monitorName: root.screen ? root.screen.name : ""
    readonly property var contributedWidgetSets: Services.Shells.contributions("desktopWidgets")
    readonly property var contributedRecords: ContributedWidgets.records(root.contributedWidgetSets)
    // The store reads widgets.json to decide what to unpack, so a selected
    // widget whose item is still packed asks for a sync once the file is written.
    function requestContributedSync() {
        if (ContributedWidgets.needsSync(root.contributedWidgetSets,
                prefix => root.widgetValue(prefix, "Enabled") === true))
            Services.Shells.requestSync();
    }
    Connections {
        target: Config
        function onSaved() { root.requestContributedSync(); }
    }
    // Edit widgets lifts this desktop above open windows. Per-widget locks stay
    // authoritative and can be toggled from the canvas.
    readonly property bool stageComposing: StageCfg.StageSession.onMonitor(root.monitorName)
    // The editor grid the bar drives; slots snap to it while composing.
    readonly property real editGridSize: StageCfg.Config.editGridSize
    readonly property bool editGridSnap: StageCfg.Config.editGridSnap
    // The Stage Editor's shrink: when the ported chrome is framing THIS
    // monitor, the desktop is drawn as the card the toolbar frames (a scale +
    // translate about the usable area's centre), on the mode's one animated
    // scalar, so the desktop and the chrome shrink as one rectangle across two
    // scene graphs. Off the edited screen it stays the identity. Both the
    // frosted content and its plain visualizer use this matrix.
    readonly property bool stageEditing: Stage.GlobalStates.editModeMonitor === root.monitorName
        && (Stage.GlobalStates.editMode || Stage.GlobalStates.editProgress > 0)
    readonly property bool stageFramingHere: root.stageEditing
        && StageServices.WallpaperLayout.liveScreen === root.monitorName
    property real stageFramingDim: root.stageFramingHere ? 1 : 0
    Behavior on stageFramingDim {
        NumberAnimation {
            duration: Tokens.dur(180)
            easing.type: Easing.OutCubic
        }
    }
    // Typing in a widget brings the desktop forward, so it clears then too.
    // The frost is a desktop-wide effect, so skip even the workspace count when
    // its user switch is off or its strength is zero.
    readonly property bool deckFrostEnabled: Services.Config.deckFrostEnabled !== false
        && Number(Services.Config.deckFrost) > 0
    readonly property int deckFrostCount: (root.deckFrostEnabled && !root.itemOwnsWidgets
        && win.kbWanted === 0
        && !root.stageComposing && !root.stageEditing)
        ? WindowPresence.countOnActiveWorkspace(Wm.windows, Wm.workspaces, root.monitorName)
        : 0
    property real deckFrost: root.deckFrostCount > 0
        ? Services.Config.deckFrostIntensity(root.deckFrostCount)
        : 0
    Behavior on deckFrost {
        NumberAnimation {
            duration: Tokens.dur(180)
            easing.type: Easing.OutCubic
        }
    }
    // Blur stays flat while video or a visualizer inside the frosted content
    // would force every moving frame through another full-output FBO pass.
    readonly property bool deckFrostHasMotion:
        (root.videoUrl !== "" && !root.videoPaused)
        || root.wallpaperLive || root.hostsVisualizer
    readonly property real deckFrostBlur: (Performance.blurDisabled
        || root.deckFrostHasMotion) ? 0 : Math.min(1, root.deckFrost)
    // Once the glass has shown, its layer stays while the glass is possible, so
    // a workspace switch moves only `blur` instead of rebuilding a full-output
    // FBO.
    readonly property bool deckFrostGlassPossible: root.deckFrostEnabled
        && !root.itemOwnsWidgets && !root.stageComposing && !root.stageEditing
        && !Performance.blurDisabled && !root.deckFrostHasMotion
    property bool deckFrostLayered: false
    readonly property bool deckFrostGlass: root.deckFrostLayered && root.deckFrostGlassPossible
    readonly property int deckFrostBlurMax: 24
    onDeckFrostBlurChanged: if (root.deckFrostGlassPossible && root.deckFrostBlur > 0.01)
        root.deckFrostLayered = true
    onDeckFrostGlassPossibleChanged: if (!root.deckFrostGlassPossible) root.deckFrostLayered = false
    Component.onCompleted: {
        root.deckFrostLayered = root.deckFrostBlur > 0.01;
        root.requestContributedSync();
        Stage.GlobalStates.setDesktopLifted(root.monitorName, root.layerLifted);
    }
    // The wallpaper surface lifts to Top for text entry. A layer change re-maps
    // it to the top of its layer, so dropping back to Bottom lands it over the
    // dock. Publish the lift so the dock stays above it (see DockSurface).
    readonly property bool layerLifted: root.stageComposing || win.kbWanted > 0
    onLayerLiftedChanged: Stage.GlobalStates.setDesktopLifted(root.monitorName, layerLifted)
    Component.onDestruction: Stage.GlobalStates.setDesktopLifted(root.monitorName, false)
    readonly property real deckFrostFloor: Math.max(0, Math.min(0.6,
        root.deckFrost - 1))
    readonly property rect deckFocusRect: {
        const w = Wm.focusedWindow;
        const output = Wm.outputByName(root.monitorName);
        if (!w || w.output !== root.monitorName || w.width <= 0 || w.height <= 0
                || !output)
            return Qt.rect(0, 0, win.width, win.height);

        // Tiled windows on a provider without general geometry may carry their
        // size with a placeholder 0,0 position. Floating geometry is still
        // authoritative there.
        if (Wm.caps.windowGeometry !== true && w.floating !== true)
            return Qt.rect(0, 0, win.width, win.height);
        return Qt.rect(w.x - output.x, w.y - output.y, w.width, w.height);
    }
    readonly property matrix4x4 stageMatrix: root.stageEditing
        ? StageEdit.EditModeInsets.editMatrixFor(root.monitorName,
            win.width, win.height,
            Stage.GlobalStates.editProgress, Stage.GlobalStates.editDrawerProgress)
        : Qt.matrix4x4(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
    // Human titles for every framed widget come from the built-in and contributed rosters.
    function widgetTitle(w) {
        const n = { clock: I18n.tr("Clock"), calendar: I18n.tr("Calendar"), music: I18n.tr("Music"), aio: I18n.tr("All-in-one"), stats: I18n.tr("System stats"), weather: I18n.tr("Weather"), notes: I18n.tr("Notes"), dayprogress: I18n.tr("Day Progress"), shape: I18n.tr("Shape"), visualizer: I18n.tr("Visualizer") };
        if (n[w])
            return n[w];
        const contributed = ContributedWidgets.find(root.contributedWidgetSets, w);
        return contributed ? contributed.record.label : w;
    }
    function widgetValue(widget, suffix) {
        return Config.get(widget + suffix, root.monitorName);
    }
    // The Add drop-down's model (docs/stage.md, "Edit widgets"): every widget
    // with its current on/off state and the group it belongs to. The built-ins
    // and the visualizer are the shell's own widgets (group ""); store-installed
    // plugin widgets carry the group from their manifest's `set`, so a whole
    // installed suite lands under one caption and any future set groups itself
    // with no change here. A plugin whose manifest names no set falls under a
    // generic Plugins group. The array stays flat: built-ins first (visualizer
    // last), then each set contiguously in the order its first widget appeared.
    readonly property var addItems: {
        const bi = [
            { id: "clock", label: I18n.tr("Clock"), icon: "schedule", enabled: root.widgetValue("clock", "Enabled"), group: "" },
            { id: "calendar", label: I18n.tr("Calendar"), icon: "calendar_month", enabled: root.widgetValue("calendar", "Enabled"), group: "" },
            { id: "music", label: I18n.tr("Music"), icon: "music_note", enabled: root.widgetValue("music", "Enabled"), group: "" },
            { id: "aio", label: I18n.tr("All-in-one"), icon: "dashboard", enabled: root.widgetValue("aio", "Enabled"), group: "" },
            { id: "stats", label: I18n.tr("System stats"), icon: "monitor_heart", enabled: root.widgetValue("stats", "Enabled"), group: "" },
            { id: "weather", label: I18n.tr("Weather"), icon: "partly_cloudy_day", enabled: root.widgetValue("weather", "Enabled"), group: "" },
            { id: "notes", label: I18n.tr("Notes"), icon: "sticky_note_2", enabled: root.widgetValue("notes", "Enabled"), group: "" },
            { id: "dayprogress", label: I18n.tr("Day Progress"), icon: "donut_large", enabled: root.widgetValue("dayprogress", "Enabled"), group: "" },
            { id: "shape", label: I18n.tr("Shape"), icon: "category", enabled: root.widgetValue("shape", "Enabled"), group: "" },
            { id: "visualizer", label: I18n.tr("Visualizer"), icon: "graphic_eq", enabled: VizCfg.Config.enabled, group: "" }
        ];
        // Fallback group name for a plugin whose manifest names no set. Plain
        // like the built-in labels above; the Hub translates its own copy.
        const other = I18n.tr("Plugins");
        const order = [];
        const byGroup = {};
        // The installed desktop-capable set, enabled or not (discover.sh --all),
        // so a hidden plugin keeps its row and the switch can bring it back.
        // The switch reads the live placed set, the same list the tiles render
        // from, so the row can never disagree with the desktop.
        const placed = win.desktopPluginIds || [];
        const installed = (Registry.allPlugins || []).filter(p => {
            const hosts = (p.manifest && Array.isArray(p.manifest.hosts)) ? p.manifest.hosts : [];
            return (p.placement && p.placement.host === "desktopWidget") || hosts.indexOf("desktopWidget") >= 0;
        });
        for (var i = 0; i < installed.length; i++) {
            const e = installed[i];
            const pid = e.id;
            const set = (e.manifest && typeof e.manifest.set === "string" && e.manifest.set.length > 0)
                ? e.manifest.set : other;
            if (!byGroup.hasOwnProperty(set)) {
                byGroup[set] = [];
                order.push(set);
            }
            byGroup[set].push({
                id: "plugin:" + pid,
                label: (e.manifest && e.manifest.name) ? e.manifest.name : pid,
                icon: (e.manifest && e.manifest.defaults && e.manifest.defaults.icon)
                    ? e.manifest.defaults.icon : "widgets",
                enabled: placed.indexOf(pid) >= 0,
                group: set
            });
        }
        const out = bi.slice();
        const contributed = root.contributedRecords;
        for (var k = 0; k < contributed.length; k++) {
            const entry = contributed[k];
            const f = entry.record;
            out.push({
                id: f.prefix,
                label: f.label,
                icon: f.icon,
                enabled: root.widgetValue(f.prefix, "Enabled") === true,
                group: entry.set.name
            });
        }
        for (var g = 0; g < order.length; g++) {
            const rows = byGroup[order[g]];
            for (var r = 0; r < rows.length; r++)
                out.push(rows[r]);
        }
        return out;
    }
    // The live WidgetSlot for a built-in or hosted scope. Every slot rides a
    // full-screen host, so its x/y/width/height are already monitor pixels the
    // inspector can dock beside.
    function _outerFor(w) {
        switch (w) {
        case "clock": return clockLoader.item;
        case "calendar": return calendarLoader.item;
        case "music": return musicLoader.item;
        case "aio": return aioLoader.item;
        case "stats": return statsLoader.item;
        case "weather": return weatherLoader.item;
        case "notes": return notesLoader.item;
        case "dayprogress": return dayprogressLoader.item;
        case "shape": return shapeLoader.item;
        }
        for (var i = 0; i < contributedRepeater.count; i++) {
            const ld = contributedRepeater.itemAt(i);
            if (ld && ld.item && ld.prefix === w)
                return ld.item;
        }
        return null;
    }
    function slotFor(w) {
        // Every visualizer instance has its own grip and footprint.
        const visualizerId = "" + w;
        if (visualizerId === "visualizer" || visualizerId.indexOf("visualizer:") === 0) {
            const index = visualizerId === "visualizer"
                ? VizCfg.Config.active
                : VizCfg.Config.indexOfId(visualizerId.slice(11));
            const grip = index >= 0 ? vizGripRepeater.itemAt(index) : null;
            return VizCfg.Config.enabled && grip ? grip.boxItem : null;
        }
        if (String(w).indexOf("plugin:") === 0) {
            const pluginId = String(w).slice(7);
            for (var p = 0; p < pluginRepeater.count; p++) {
                const plugin = pluginRepeater.itemAt(p);
                if (plugin && plugin.pid === pluginId)
                    return plugin;
            }
            return null;
        }
        const outer = root._outerFor(w);
        if (!outer)
            return null;
        const kids = outer.children;
        for (var i = 0; i < kids.length; i++)
            if (kids[i] && kids[i].widget === w)
                return kids[i];
        return null;
    }
    // A part may leave for its own small window only while nothing moves the
    // desktop as a whole, no overlay is up, the compositor's overview is closed
    // (it may leave these windows out), and no window is blurred from a kept copy
    // of the desktop, which would miss the part moving (docs/stage.md).
    readonly property bool partsDetachable: root.active && root.surfaceReady
        && !root.stageComposing && !root.stageEditing && win.kbWanted === 0
        && !depthPick.visible && !Wm.overviewOpen && !Services.WindowBlur.cached
    // How far a widget's shadow falls outside it, at the furthest.
    readonly property int widgetShadowReach: 44
    // Whether a widget or icon the desktop paints over this look reaches it,
    // wherever the scene puts the widget. Some write past their slot.
    function visualizerCovered(instanceId, area) {
        const front = root.visualizerFront(instanceId);
        const ids = root.addItems.filter(row => row.enabled && row.id !== "visualizer");
        for (let i = 0; i < ids.length; i++) {
            const slot = root.slotFor(ids[i].id);
            if (!slot || (front && slot.z < 5))
                continue;
            const boxes = slot.sceneBoxes.concat(slot.drawnBoxes ?? []);
            if (boxes.some(box => PlaceMath.meet(area, box, root.widgetShadowReach)))
                return true;
        }
        return !front && !!desktopIcons.item && desktopIcons.item.covers(area);
    }
    // Whether something the desktop paints over this widget reaches it: another
    // widget, by its shadow at the furthest, or a look in front of the widgets.
    // `boxes` and a slot's sceneBoxes list the same pointer places, so two widgets
    // that drift together keep their distance.
    function widgetCovered(slot, boxes) {
        const near = (others, i) => PlaceMath.meet(boxes[i], others[Math.min(i, others.length - 1)], root.widgetShadowReach);
        const rows = root.addItems.filter(row => row.enabled && row.id !== "visualizer"
            && row.id !== slot.widget);
        for (let i = 0; i < rows.length; i++) {
            const other = root.slotFor(rows[i].id);
            if (other && root.paintedOver(other, slot)
                    && boxes.some((box, at) => near(other.sceneBoxes, at)))
                return true;
        }
        const looks = root.hostsVisualizer ? stagedLooks : plainLooks.item;
        for (let i = 0; looks && i < looks.count; i++) {
            const look = looks.itemAt(i);
            if (look && (root.plainVisualizer || root.visualizerFront(look.instanceId))
                    && boxes.some((box, at) => near([look.paintRect], at)))
                return true;
        }
        return false;
    }
    // Widgets at one height paint in the order their hosts were declared.
    function paintedOver(other, slot) {
        if (other.z !== slot.z)
            return other.z > slot.z;
        const hosts = Array.from(desktopContent.children);
        const host = item => {
            while (item && item.parent !== desktopContent)
                item = item.parent;
            return hosts.indexOf(item);
        };
        return host(other) > host(slot);
    }
    function visualizerFront(instanceId) {
        return root.stageCut
            && StageCfg.Config.isFront(root.stageMode, "visualizer:" + instanceId);
    }
    // The bare-wallpaper and widget right-click menus share one Lithic host on
    // the menu surface below. While this monitor is being composed the
    // wallpaper offers no menu; a widget's menu opens over the editor at the
    // pointer, already mapped out of the card into window coordinates.
    property var pendingInspector: null
    property var pendingMenu: null
    function openWidgetMenu(widget, x, y) {
        if (widget === "desktop") {
            root.openDesktopMenu(x, y);
            return;
        }
        root.releaseHostedWidgetTyping();
        Config.selectMonitor(root.monitorName, false);
        root.showMenu(widgetMenuRows.items(widget), x, y);
    }
    function showMenu(items, x, y) {
        if (menuLoader.item)
            menuLoader.item.openAt(items, x, y);
        else
            root.pendingMenu = [items, x, y];
    }
    function closeMenu() {
        root.pendingMenu = null;
        if (menuLoader.item)
            menuLoader.item.close();
    }
    function newDesktopFolder(x, y) {
        const folderId = StageShortcuts.DesktopShortcuts.newFolder(
            root.monitorName, "", x, y);
        if (!folderId)
            return;
        Qt.callLater(() => {
            if (desktopIcons.item)
                desktopIcons.item.openContext(folderId, x, y, "rename");
        });
    }
    // Outside Edit Mode a widget's Settings… opens its lightweight floating
    // sheet. Inside the mode the drawer owns this content and retargets in place.
    function openInspector(widget) {
        if (widget === "desktop")
            return;
        root.releaseHostedWidgetTyping();
        if (root.stageComposing) {
            root.stageOpenSettings(widget);
            return;
        }
        Config.selectMonitor(root.monitorName, false);
        if (inspectorLoader.item) {
            inspectorLoader.item.openFor(widget, root.slotFor(widget));
            return;
        }
        root.pendingInspector = widget;
        inspectorLoader.active = true;
    }
    function openDesktopMenu(x, y) {
        if (root.stageComposing)
            return;
        root.releaseHostedWidgetTyping();
        root.showMenu(desktopMenuRows.items(x, y), x, y);
    }
    function openPluginMenu(pid, x, y) {
        Config.selectMonitor(root.monitorName, false);
        root.showMenu(widgetMenuRows.items("plugin:" + pid), x, y);
    }
    // The menu's plugin writes: a partial change rides the tile's persisted
    // block so its position never drops.
    function pluginPlacement(pid) {
        return win.placementOf(pid);
    }
    function placePlugin(pid, scale, locked) {
        const dw = win.placementOf(pid);
        pluginPlace.command = [root.placeTool, pid, "desktopWidget",
            "" + (dw.x !== undefined ? dw.x : 80), "" + (dw.y !== undefined ? dw.y : 80),
            "" + scale, "" + locked];
        pluginPlace.running = true;
    }
    function hidePlugin(pid) {
        hide.command = [root.placeTool, pid, "enabled", "false"];
        hide.running = true;
    }
    DesktopContextMenu {
        id: desktopMenuRows
        desktop: root
    }
    WidgetMenu {
        id: widgetMenuRows
        desktop: root
    }

    // The desktop's right-click menu (or the dialog it opened) is on screen:
    // drives the dedicated menu surface below so it is mapped and takes
    // keyboard only while it shows.
    readonly property bool menusShowing: !!menuLoader.item && menuLoader.item.showing === true

    // The inspector sheet currently on screen; drives its own Overlay surface so
    // it is mapped and takes keyboard only while it shows.
    readonly property bool inspectorShowing:
        inspectorLoader.item && inspectorLoader.item.showing === true
    function releaseHostedWidgetTyping() {
        const owner = String(Stage.GlobalStates.widgetTypingOwner || "");
        if (root.monitorName !== "" && owner.indexOf(root.monitorName + "|") === 0)
            Stage.GlobalStates.widgetTypingOwner = "";
    }
    onMenusShowingChanged: if (!menusShowing) root.releaseHostedWidgetTyping()
    onInspectorShowingChanged: if (!inspectorShowing) root.releaseHostedWidgetTyping()

    // Off-surface open of a widget's right-click menu from the desktop IPC.
    // Lands near the top-left of this monitor's canvas.
    Connections {
        target: Services.ShellState
        function onWidgetMenuRequested(mon, widget) {
            if (mon !== "" && mon !== root.monitorName)
                return;
            root.openWidgetMenu(widget, 180, 140);
        }
        function onWidgetCustomizeRequested(mon, widget) {
            if (mon !== "" && mon !== root.monitorName)
                return;
            root.openInspector(widget);
        }
    }
    // A widget frame's Settings action hands the selection to the drawer. The
    // hidden widget page remembers which catalogue called it; visualizer
    // instances keep their own gallery and only retarget its active instance.
    function stageOpenSettings(id) {
        const value = String(id || "");
        if (value === "")
            return;
        Config.selectMonitor(root.monitorName, true);
        StageCfg.StageSession.select(value);
        if (value === "visualizer" || value.indexOf("visualizer:") === 0) {
            if (value.indexOf("visualizer:") === 0)
                VizCfg.Config.setActive(value.slice(11));
            StageCfg.StageSession.inspecting = "";
            StageCfg.StageSession.openSection("visualizer");
            return;
        }
        const current = Stage.GlobalStates.editDrawerSection;
        if (current !== "widget")
            StageCfg.StageSession.inspectingBack = current || "widgets";
        StageCfg.StageSession.inspecting = value;
        StageCfg.StageSession.openSection("widget");
        root.closeMenu();
        if (inspectorLoader.item)
            inspectorLoader.item.close();
    }
    // The provider while the chrome frames this screen, else null: the
    // walk-back of a desktop edit is the provider's to record, since it owns
    // the snapshot/restore vocabulary for every widget kind.
    function stageProvider() {
        return (root.stageComposing && Stage.GlobalStates.editMode)
            ? StageIsland.Config.widgetProvider : null;
    }
    // A widget frame's Remove button: hide the built-in and drop any
    // selection, recorded so the chrome's undo brings it back.
    function stageRemoveWidget(id) {
        const p = root.stageProvider();
        if (p) {
            p.takeOff(id);
            return;
        }
        if (String(id).indexOf("visualizer:") === 0) {
            const instanceId = String(id).slice(11);
            if (instanceId !== "")
                VizCfg.Config.removeVisualizer(instanceId);
        } else {
            Config.setFor(root.monitorName, id + "Enabled", false);
        }
        StageCfg.StageSession.remove(id);
    }
    // The Stage Editor's walk-back covers Ryoku's own gestures too: a slot
    // records the placement a drag or resize started from
    // (WidgetSlot.gestureBefore) and the desktop turns the commit into one
    // undo entry, so Ctrl+Z in the chrome steps a widget back exactly like the
    // reference's canvas steps its own. Placement and lock state are the whole
    // document for a built-in or a hosted face; plugin tiles go through the
    // provider's snapshot/restore, since their write is the place tool's.
    function stageRecordGesture(s) {
        // Consumed even outside the editor: a snapshot left from a desktop
        // drag would otherwise become the walk-back of the next edit.
        const before = s.gestureBefore;
        s.gestureBefore = null;
        if (!root.stageComposing || before === null)
            return;
        const w = s.widget;
        const after = {
            Anchor: root.widgetValue(w, "Anchor"), X: root.widgetValue(w, "X"),
            Y: root.widgetValue(w, "Y"), Scale: root.widgetValue(w, "Scale"),
            Locked: root.widgetValue(w, "Locked")
        };
        if (JSON.stringify(before) === JSON.stringify(after))
            return;
        Stage.GlobalStates.editHistoryPush({
            undo: () => root._stageApplyPlacement(w, before),
            redo: () => root._stageApplyPlacement(w, after)
        });
    }
    function _stageApplyPlacement(w, p) {
        const patch = {};
        patch[w + "Anchor"] = p.Anchor;
        patch[w + "X"] = p.X;
        patch[w + "Y"] = p.Y;
        patch[w + "Scale"] = p.Scale;
        if (p.Locked !== undefined)
            patch[w + "Locked"] = p.Locked;
        Config.setManyFor(root.monitorName, patch);
    }
    // Each grip snapshots its own complete instance. The map keeps wheel and
    // easing settle timers independent when two instances are touched quickly.
    property var vizGestureBefore: ({})
    function stageVizGestureStart(instanceId) {
        const p = root.stageProvider();
        const id = "visualizer:" + instanceId;
        const next = Object.assign({}, root.vizGestureBefore);
        next[id] = p ? p.snapshot(id) : null;
        root.vizGestureBefore = next;
    }
    function stageVizGestureFinish(instanceId) {
        const p = root.stageProvider();
        const id = "visualizer:" + instanceId;
        const before = root.vizGestureBefore[id];
        const next = Object.assign({}, root.vizGestureBefore);
        delete next[id];
        root.vizGestureBefore = next;
        if (p)
            p.recordVisualizer(id, before);
    }
    // A plugin gesture commits through the place tool, which is asynchronous:
    // the Registry still holds the old placement the moment the gesture
    // releases, and that is the before-state. Undo restores it; redo queues
    // the same command back through the provider's serial queue.
    function stageRecordPluginGesture(pid, cmd) {
        const p = root.stageProvider();
        if (!p)
            return;
        const before = p.snapshot("plugin:" + pid);
        if (!before)
            return;
        Stage.GlobalStates.editHistoryPush({
            undo: () => p.restore("plugin:" + pid, before),
            redo: () => p.enqueue(cmd)
        });
    }
    // Gate every widget's visibility on the layer being sized and Config +
    // Registry loaded, so nothing flashes at its default before the real
    // enabled flags arrive. An undefined here would short-circuit the visible
    // bindings to undefined and leave them at their `true` default, rendering
    // disabled widgets.
    readonly property bool reloadReady: readiness.ready

    ReloadReadiness {
        id: readiness
        width: win.width
        height: win.height
        configReady: Config.ready
        registryReady: Registry.ready
    }

    // Resolve the placement helper the way Registry resolves discover.sh: in a
    // dev run RYOKU_SHELL_DIR points at the shell tree and the tool is NOT on
    // PATH, so a bare "ryoku-plugins-place" Process silently no-ops and every
    // drag / resize / lock / hide / settings write is lost. Packaged installs
    // (no RYOKU_SHELL_DIR) ship it to /usr/bin, where the bare name resolves.
    readonly property string _shellDir: Quickshell.env("RYOKU_SHELL_DIR")
    readonly property string placeTool: (root._shellDir && root._shellDir.length > 0)
        ? root._shellDir + "/quickshell/plugins/ryoku-plugins-place"
        : "ryoku-plugins-place"

    // hand the keyboard back after a widget text field releases its grab. the
    // widget layer never unmaps, and dropping an exclusive grab on a mapped
    // layer strands the keyboard (the focused app can't type). this 1x1 helper
    // takes the grab and unmaps, which hands the keyboard to a real window.
    // same mechanism as the pill's kbBounce.
    property bool kbBounce: false
    function kbRestore() {
        root.kbBounce = true;
        kbBounceT.restart();
    }
    Timer {
        id: kbBounceT
        interval: 90
        onTriggered: root.kbBounce = false
    }
    PanelWindow {
        visible: root.kbBounce
        screen: root.screen
        implicitWidth: 1
        implicitHeight: 1
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "widgets-kbbounce"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive
        anchors { top: true; left: true }
    }

    PanelWindow {
        id: win

        screen: root.screen
        visible: root.active
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        // Editing and desktop text entry lift above ordinary windows. A
        // compositor may ignore an exclusive keyboard request on a bottom
        // surface, so the lift lasts exactly as long as a hosted field needs it.
        WlrLayershell.layer: (root.stageComposing || win.kbWanted > 0)
            ? WlrLayer.Top : WlrLayer.Bottom
        WlrLayershell.namespace: "ryoku-widgets"
        Services.AgentHold { name: "desktop-" + (root.screen ? root.screen.name : ""); held: root.active && (win.WlrLayershell.keyboardFocus === WlrKeyboardFocus.Exclusive || root.stageComposing || root.menusShowing || root.inspectorShowing === true) }
        Connections {
            target: win.contentItem?.Window.window ?? null
            enabled: !root.surfaceReady
            function onFrameSwapped() { root.surfaceReady = true }
        }
        // Text fields and icon dialogs keep their existing exclusive counter.
        // A selected shortcut takes keys only while the pointer remains over
        // the icon grid. Moving toward another app releases the grab before
        // that app is clicked; moving back restores shortcut key navigation.
        property int kbWanted: 0
        readonly property bool shortcutKeyboardWanted: !!desktopIcons.item
            && desktopIcons.item.hasSelection && desktopIcons.item.pointerOverShortcut
            && !desktopIcons.item.dialogOpen && !root.stageComposing
        onShortcutKeyboardWantedChanged: if (shortcutKeyboardWanted) {
            Qt.callLater(() => {
                if (shortcutKeyboardWanted && desktopIcons.item)
                    desktopIcons.item.forceActiveFocus();
            });
        }
        readonly property bool hostedWidgetTyping: {
            const owner = String(Stage.GlobalStates.widgetTypingOwner || "");
            return root.monitorName !== "" && owner.indexOf(root.monitorName + "|") === 0;
        }
        onHostedWidgetTypingChanged: kbWanted += hostedWidgetTyping ? 1 : -1
        Component.onDestruction: if (hostedWidgetTyping) kbWanted -= 1
        readonly property bool stageKeyboardWanted: root.stageComposing
            && kbWanted === 0
            && !root.menusShowing
            && !root.inspectorShowing
            && !Stage.GlobalStates.editSearchFocused
        onKbWantedChanged: if (kbWanted === 0 && !stageKeyboardWanted) root.kbRestore()
        onStageKeyboardWantedChanged: if (!stageKeyboardWanted && kbWanted === 0) root.kbRestore()
        WlrLayershell.keyboardFocus: kbWanted > 0 ? WlrKeyboardFocus.Exclusive
            : stageKeyboardWanted
                ? (Wm.caps.keyboardGrabSharesPointer === true
                    ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.OnDemand)
            : shortcutKeyboardWanted ? WlrKeyboardFocus.Exclusive
            : WlrKeyboardFocus.None

        anchors { top: true; left: true; right: true; bottom: true }


        // enabled desktopWidget-hosted plugins, filtered from the shared
        // Registry. drives the Repeater below so plugin tiles ride the
        // SAME wallpaper layer as the clock: one layer, one input
        // model, no second full-screen surface fighting for input.
        readonly property var desktopPlugins: Registry.plugins.filter(p => p.placement && p.placement.host === "desktopWidget")

        // current persisted desktopWidget block by id. menu handlers use
        // it to round-trip a partial change (lock/scale) without dropping
        // the other coordinates.
        function placementOf(id) {
            const p = win.desktopPlugins.find(pp => pp.id === id);
            return (p && p.placement && p.placement.desktopWidget) || {};
        }

        // the Repeater below is keyed by this id list, not by `desktopPlugins`
        // directly: any placement write (drag, resize, settings) rewrites
        // plugins.json and Registry reparses to a brand-new array, so binding
        // the Repeater to that array would tear down and rebuild every tile -
        // and its service - on every move, throwing away the open search and
        // page. the id list only changes when a plugin is enabled or
        // disabled, so moving a tile keeps its delegate and its live service.
        property var desktopPluginIds: []
        function syncDesktopIds() {
            const ids = win.desktopPlugins.map(p => p.id);
            const same = ids.length === win.desktopPluginIds.length
                && ids.every((id, i) => id === win.desktopPluginIds[i]);
            if (!same)
                win.desktopPluginIds = ids;
        }
        Component.onCompleted: win.syncDesktopIds()
        Connections {
            target: Registry
            function onPluginsChanged() { win.syncDesktopIds(); }
        }

        // The editor card's rectangle, computed once: the card scale, and its
        // inverse that keeps every piece of edit chrome at native pixels.
        readonly property rect cardRect: StageEdit.EditModeInsets.cardRectFor(root.monitorName,
            win.width, win.height,
            Stage.GlobalStates.editProgress, Stage.GlobalStates.editDrawerProgress)
        readonly property real cardScale: win.cardRect.width / Math.max(1, win.width)
        readonly property real chromeScale: 1 / Math.max(0.05, win.cardScale)

        // on release, flash the slot's four edges plus the centre line it snapped
        // to (centre within half a grid step, the window the guides light up).
        function flashDrop(box) {
            const v = [box.x, box.x + box.width];
            const h = [box.y, box.y + box.height];
            const gs = guides.gridSize;
            if (Math.abs(box.x + box.width / 2 - guides.width / 2) < gs / 2)
                v.push(guides.width / 2);
            if (Math.abs(box.y + box.height / 2 - guides.height / 2) < gs / 2)
                h.push(guides.height / 2);
            guides.flash(v, h);
        }

        // The Stage Editor's card: wallpaper, stage, widgets and editor frames
        // carry the same matrix as the plain visualizer above the frost.
        Item {
            id: desktopContent
            anchors.fill: parent
            transform: Matrix4x4 { matrix: root.stageMatrix }

            // The frost's glass: the wallpaper and the widgets under the scrim
            // blur together while a window owns the workspace, scaled by the
            // same depth. Until the glass first shows, a bare desktop pays no
            // texture or blur pass.
            layer.enabled: root.deckFrostGlass
            layer.effect: MultiEffect {
                blurEnabled: true
                blur: root.deckFrostBlur
                blurMax: root.deckFrostBlurMax
                autoPaddingEnabled: false
            }

        // The base wallpaper painter: the reveal backdrop composites each new
        // frame over the old one through the preset the daemon attached to the
        // frame (a GPU mask shader), decoding capped at surface resolution.
        // Live clips play inside this same surface (QtMultimedia + optional
        // interpolation), so the backdrop no longer yields to a second Wayland
        // client: it keeps the still decoded and swaps to the video itself.
        WallpaperMod.Backdrop {
            id: backdrop
            anchors.fill: parent
            // The base wallpaper draws under the stage (Parallax's StageBackdrop
            // covers its baked subject, Depth locks the still cut over it), and
            // yields to the ryogami-live player on its own `live` rule: forcing
            // it visible painted the still over every video wallpaper.
            // the window's ratio: a screen's is rounded up on Wayland, 2 at scale 1.25
            readonly property real screenDpr: win.devicePixelRatio
            screenName: root.monitorName
            wallpaperPath: root.wallpaperPath
            dpr: screenDpr
            // The provider frame is authoritative per output; its poster stays
            // decoded while video plays so the next reveal has a valid base.
            url: root.wallpaperUrl
            fit: root.wallpaperFit
            transition: root.wallpaperTransition
            layout: root.wallpaperLayout
            locked: Services.Presence.locked
            videoUrl: root.videoUrl
            live: root.wallpaperLive
            framed: root.stageEditing
            videoMuted: root.videoMuted
            videoVolume: root.videoVolume
            videoPaused: root.videoPaused
        }
        WallpaperOverlay {
            anchors.fill: backdrop
            overlay: Services.Shells.wallpaperOverlay
            url: root.wallpaperUrl
            fit: root.wallpaperFit
            screenName: root.monitorName
            allowed: root.videoUrl === "" && !root.wallpaperLive && !root.stageOn && root.wallpaperWhole
        }
        WallpaperMod.ScenePointer {
            anchors.fill: parent
            output: root.monitorName
            active: root.scenePointer && root.wallpaperLive
        }

        // Night sky stars sit above StageBackdrop (z: 1) in Stage modes and
        // behind the calendar, subject layers and widgets in every desktop mode.
        Viz.InlineVisualizer {
            id: starLooks
            filter: "stars"
            active: root.hostsVisualizer || root.plainVisualizer
            demo: root.stageComposing
            viewOpacity: 1 - 0.75 * root.stageFramingDim
            depthFor: _ => root.stageOn ? 1.2 : 0
        }

        // The active item's own widgets paint beside the wallpaper, below
        // ordinary windows, so an item never needs a second Bottom surface.
        Loader {
            id: itemCanvas
            z: 3
            anchors.fill: parent
            readonly property var controller: Services.Shells.desktopCanvas
            active: root.itemOwnsWidgets && controller !== null && controller !== undefined
                && controller.ready === true
                && controller.widgetOutput === root.monitorName
                && (controller.widgetCount > 0 || controller.editing === true)
            sourceComponent: controller ? controller.desktopCanvasComponent : null
        }

        StageBackdrop {
            z: 1
            screen: root.screen
            wallpaperPath: root.wallpaperPath
            wallpaperFit: root.wallpaperFit
            spatialEnabled: root.stageSpatial
            layered: root.deckFrostGlass
            visible: root.stageOn
        }

        Viz.InlineVisualizer {
            id: stagedLooks
            filter: "other"
            active: root.hostsVisualizer
            demo: root.stageComposing
            viewOpacity: 1 - 0.75 * root.stageFramingDim
            depthFor: instanceId => root.visualizerFront(instanceId) ? 5 : 1.5
            dpr: win.devicePixelRatio
            detachable: root.partsDetachable && !itemCanvas.active
            coveredAt: (instanceId, area) => root.visualizerCovered(instanceId, area)
            coverFor: instanceId => root.visualizerFront(instanceId)
                ? frostCover : sceneCover
        }
        Component {
            id: frostCover
            SceneCover { desktop: root }
        }
        Component {
            id: sceneCover
            SceneCover { desktop: root; layers: stageLayers }
        }
        Component {
            id: widgetCover
            SceneCover { desktop: root; layers: stageLayers; above: 3.5 }
        }

        // One grip and one frame per rendered instance. Selecting either makes
        // that instance the catalogue target before any gesture writes.
        Repeater {
            id: vizGripRepeater
            model: VizCfg.Config.enabled ? VizCfg.Config.count : 0
            delegate: Viz.VisualizerGrip {
                id: vizGrip
                required property int index
                z: 5.6
                instanceId: VizCfg.Config.idAt(vizGrip.index)
                composing: root.stageComposing
                    && (Stage.GlobalStates.editDrawerSection === "widgets"
                        || Stage.GlobalStates.editDrawerSection === "visualizer")
                stageController: stageSelection
                enabled: !root.stageFramingHere
                opacity: 1 - 0.75 * root.stageFramingDim
                onActivated: {
                    VizCfg.Config.setActive(vizGrip.instanceId);
                    StageCfg.StageSession.select("visualizer:" + vizGrip.instanceId);
                }
                onGestureStarted: root.stageVizGestureStart(vizGrip.instanceId)
                onGestureFinished: root.stageVizGestureFinish(vizGrip.instanceId)
                onMenuRequested: (x, y) => {
                    const at = vizGrip.mapToItem(null, x, y);
                    root.openWidgetMenu("visualizer:" + vizGrip.instanceId, at.x, at.y);
                }
            }
        }

        Repeater {
            model: VizCfg.Config.enabled ? VizCfg.Config.count : 0
            delegate: StageOutline {
                id: vizFrame
                required property int index
                readonly property string instanceId: "visualizer:" + VizCfg.Config.idAt(index)
                // Both repeaters follow the same model, in no guaranteed order:
                // re-resolve when the grips' count changes, not once at creation.
                readonly property var gripItem: vizGripRepeater.count > index
                    ? vizGripRepeater.itemAt(index) : null
                readonly property var slotItem: gripItem ? gripItem.boxItem : null
                z: 60
                opacity: 1 - 0.75 * root.stageFramingDim
                visible: root.stageComposing && slotItem !== null
                    && (Stage.GlobalStates.editDrawerSection === "widgets"
                        || Stage.GlobalStates.editDrawerSection === "visualizer")
                box: slotItem ? Qt.rect(slotItem.x, slotItem.y,
                    slotItem.width, slotItem.height) : Qt.rect(0, 0, 0, 0)
                title: I18n.tr("Visualizer") + " " + VizCfg.Config.labelAt(index)
                selected: StageCfg.StageSession.contains(instanceId)
                primary: StageCfg.StageSession.selected === instanceId
                targetItem: gripItem
                itemId: instanceId
                provider: stageProviderLoader.item
                inputBlocked: root.stageFramingHere
                chromeScale: win.chromeScale
                selection: stageSelection
                host: composeOverlay
                onPicked: modifiers => {
                    VizCfg.Config.setActive(VizCfg.Config.idAt(index));
                    stageSelection.pick(instanceId, modifiers);
                }
                onSettings: root.stageOpenSettings(instanceId)
                onRemove: root.stageRemoveWidget(instanceId)
                onMenuRequested: (x, y) => root.openWidgetMenu(vizFrame.instanceId, x, y)
                onBoxChanged: root.stagePublish(instanceId, box)
            }
        }

        // Glass only needs colour and broad wallpaper structure, so it samples
        // the backdrop already on screen at quarter size rather than decoding
        // the file a second time (~10 MB). A hidden backdrop (ryogami-live)
        // still renders into the sample, so the glass keeps its still.
        readonly property bool glassWanted: root.widgetsShown && root.videoUrl === ""
            && ((calendarLoader.active && calendarLoader.visible
                    && calendarLoader.item !== null && Config.calendarStyle === "glass")
                || (musicLoader.active && musicLoader.visible
                    && musicLoader.item !== null && Config.musicStyle === "glass"))
        ShaderEffectSource {
            id: glassBackdrop
            anchors.fill: parent
            sourceItem: desktopContent.glassWanted ? backdrop : null
            textureSize: Qt.size(Math.max(1, Math.ceil(width * backdrop.screenDpr / 4)),
                Math.max(1, Math.ceil(height * backdrop.screenDpr / 4)))
            hideSource: false
            smooth: true
            visible: false
        }

        StageSelection {
            id: stageSelection
            anchors.fill: parent
            active: root.stageComposing
            keyboardEnabled: win.stageKeyboardWanted
            framingDim: root.stageFramingDim
            inputBlocked: root.stageFramingHere
            monitor: root.monitorName
            gridSize: root.editGridSize
            snapEnabled: root.editGridSnap
            widgetIds: root.addItems.filter(row => row.enabled
                && row.id !== "visualizer").map(row => row.id).concat(
                    VizCfg.Config.enabled
                        ? Array.from({ length: VizCfg.Config.count },
                            (_, i) => "visualizer:" + VizCfg.Config.idAt(i)) : [])
            itemFor: id => root.slotFor(id)
            provider: StageIsland.Config.widgetProvider
            onRemoveRequested: id => root.stageRemoveWidget(id)
            onDropped: box => win.flashDrop(box)
            onSettingsRequested: id => root.stageOpenSettings(id)
        }


        // right-click empty desktop = the desktop menu. sits behind the widgets
        // (which own their own right-click). A left press only drops the icon
        // selection and is passed on, so nothing on wallpaper is silently
        // swallowed. Off while composing: the editor's toolbar owns the canvas.
        MouseArea {
            anchors.fill: parent
            enabled: !root.stageComposing
            acceptedButtons: Qt.LeftButton | Qt.RightButton
            onPressed: mouse => {
                if (mouse.button === Qt.LeftButton) {
                    desktopIcons.item?.clickAway(mouse.x, mouse.y);
                    mouse.accepted = false;
                    return;
                }
                if (desktopIcons.item
                    && desktopIcons.item.openContextAt(mouse.x, mouse.y))
                    return;
                root.openDesktopMenu(mouse.x, mouse.y);
            }
        }
        // A settled band replaces both selections; Shift/Ctrl preserves their
        // existing members. A zero-size plain band is the click-away deselect.
        MouseArea {
            id: widgetMarquee
            anchors.fill: parent
            enabled: stageSelection.selectionEnabled && !root.stageFramingHere
            acceptedButtons: Qt.LeftButton
            onPressed: mouse => {
                if (stageSelection.widgetPressActive) {
                    mouse.accepted = false;
                    return;
                }
                StageCfg.StageSession.closePanel();
                stageSelection.beginMarquee(mouse.x, mouse.y, mouse.modifiers);
            }
            onPositionChanged: mouse =>
                stageSelection.updateMarquee(mouse.x, mouse.y)
            onReleased: mouse => stageSelection.finishMarquee(mouse.modifiers)
            onCanceled: stageSelection.cancelMarquee()

        }

        // click-off for the notes pad: while it holds the keyboard, a press on
        // the bare wallpaper must drop its focus (and the layer's exclusive
        // grab). taking active focus here blurs the pad; it sits above the
        // right-click catcher but below every widget, so a press on a widget
        // still reaches that widget, and it passes the event on (accepted =
        // false) so the right-click desktop menu still opens.
        MouseArea {
            id: notesBlur
            anchors.fill: parent
            enabled: notesLoader.item ? notesLoader.item.editing : false
            acceptedButtons: Qt.LeftButton | Qt.RightButton
            onPressed: (mouse) => { notesBlur.forceActiveFocus(); mouse.accepted = false; }
        }

        DesktopGuides {
            id: guides
            anchors.fill: parent
            active: stageSelection.moving && !root.stageFramingHere
            showGrid: root.editGridSnap
            gridSize: root.editGridSize
            verticals: stageSelection.guideVerticals
            horizontals: stageSelection.guideHorizontals
            lineWidth: Tokens.border * win.chromeScale
        }

        Loader {
            id: clockLoader
            anchors.fill: parent
            z: root.widgetZ("clock")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("clock", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: clockSlot
                widget: "clock"
                monitor: root.monitorName
                depthV: root.widgetDepth("clock")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("clock")
                visible: true
                anchor: root.widgetValue("clock", "Anchor")
                freeX: root.widgetValue("clock", "X")
                freeY: root.widgetValue("clock", "Y")
                locked: root.widgetValue("clock", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: Config.clockBg
                radius: Config.clockRadius
                scaleCfg: root.widgetValue("clock", "Scale")
                pad: Config.clockBg === "none"
                    ? 0 : Math.round(24 * root.widgetValue("clock", "Scale"))
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(clockSlot); }
                onResized: root.stageRecordGesture(clockSlot)
                Clock { s: root.widgetValue("clock", "Scale") }
            }
            }
            }
        }

        Loader {
            id: calendarLoader
            anchors.fill: parent
            z: root.widgetZ("calendar")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("calendar", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: calendarSlot
                widget: "calendar"
                monitor: root.monitorName
                depthV: root.widgetDepth("calendar")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("calendar")
                visible: true
                anchor: root.widgetValue("calendar", "Anchor")
                freeX: root.widgetValue("calendar", "X")
                freeY: root.widgetValue("calendar", "Y")
                locked: root.widgetValue("calendar", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("calendar", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(calendarSlot); }
                onResized: root.stageRecordGesture(calendarSlot)
                CalendarWidget {
                    style: Config.calendarStyle
                    weeks: Config.calendarWeeks
                    showWeekNumbers: Config.calendarWeekNumbers
                    holidayRegion: Config.calendarHolidayRegion
                    active: calendarSlot.visible
                    s: root.widgetValue("calendar", "Scale")
                    wallpaperSource: glassBackdrop
                    wallpaperRect: Qt.rect(calendarSlot.x, calendarSlot.y,
                        calendarSlot.width, calendarSlot.height)
                }
            }
            }
            }
        }

        Loader {
            id: musicLoader
            anchors.fill: parent
            z: root.widgetZ("music")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("music", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: musicSlot
                widget: "music"
                monitor: root.monitorName
                depthV: root.widgetDepth("music")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("music")
                visible: true
                anchor: root.widgetValue("music", "Anchor")
                freeX: root.widgetValue("music", "X")
                freeY: root.widgetValue("music", "Y")
                locked: root.widgetValue("music", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("music", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(musicSlot); }
                onResized: root.stageRecordGesture(musicSlot)
                MusicWidget {
                    style: Config.musicStyle
                    showLyrics: Config.musicLyrics
                    viz: Config.musicViz
                    active: musicSlot.visible
                    musicApp: Config.musicApp
                    shape: Config.musicShape
                    videoMode: Config.musicVideo
                    videoFile: Config.musicVideoFile
                    s: root.widgetValue("music", "Scale")
                    wallpaperSource: glassBackdrop
                    wallpaperRect: Qt.rect(musicSlot.x, musicSlot.y,
                        musicSlot.width, musicSlot.height)
                }
            }
            }
            }
        }

        Loader {
            id: aioLoader
            anchors.fill: parent
            z: root.widgetZ("aio")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("aio", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: aioSlot
                widget: "aio"
                monitor: root.monitorName
                depthV: root.widgetDepth("aio")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("aio")
                visible: true
                anchor: root.widgetValue("aio", "Anchor")
                freeX: root.widgetValue("aio", "X")
                freeY: root.widgetValue("aio", "Y")
                locked: root.widgetValue("aio", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("aio", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(aioSlot); }
                onResized: root.stageRecordGesture(aioSlot)
                AioWidget {
                    id: aioFace
                    style: Config.aioStyle
                    s: root.widgetValue("aio", "Scale")
                    active: aioSlot.visible
                }
            }
            WidgetSeat {
                slot: aioSlot
                dpr: win.devicePixelRatio
                allowed: root.partsDetachable && !itemCanvas.active
                    && !root.widgetCovered(aioSlot, boxes)
                inkRect: aioFace.inkRect
                blurred: root.deckFrostGlass
                blur: root.deckFrostBlur
                blurMax: root.deckFrostBlurMax
                cover: aioSlot.z >= 5 ? frostCover : widgetCover
                twin: Component {
                    AioWidget {
                        style: Config.aioStyle
                        s: root.widgetValue("aio", "Scale")
                    }
                }
            }
            }
            }
        }

        Loader {
            id: statsLoader
            anchors.fill: parent
            z: root.widgetZ("stats")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("stats", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: statsSlot
                widget: "stats"
                monitor: root.monitorName
                depthV: root.widgetDepth("stats")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("stats")
                visible: true
                anchor: root.widgetValue("stats", "Anchor")
                freeX: root.widgetValue("stats", "X")
                freeY: root.widgetValue("stats", "Y")
                locked: root.widgetValue("stats", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("stats", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(statsSlot); }
                onResized: root.stageRecordGesture(statsSlot)
                StatsWidget {
                    s: root.widgetValue("stats", "Scale")
                    active: statsSlot.visible
                }
            }
            }
            }
        }

        Loader {
            id: weatherLoader
            anchors.fill: parent
            z: root.widgetZ("weather")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("weather", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: weatherSlot
                widget: "weather"
                monitor: root.monitorName
                depthV: root.widgetDepth("weather")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("weather")
                visible: true
                anchor: root.widgetValue("weather", "Anchor")
                freeX: root.widgetValue("weather", "X")
                freeY: root.widgetValue("weather", "Y")
                locked: root.widgetValue("weather", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("weather", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(weatherSlot); }
                onResized: root.stageRecordGesture(weatherSlot)
                WeatherWidget {
                    design: Config.weatherDesign
                    s: root.widgetValue("weather", "Scale")
                    active: weatherSlot.visible
                }
            }
            }
            }
        }

        Loader {
            id: notesLoader
            anchors.fill: parent
            z: root.widgetZ("notes")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("notes", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: notesSlot
                widget: "notes"
                monitor: root.monitorName
                depthV: root.widgetDepth("notes")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("notes")
                visible: true
                anchor: root.widgetValue("notes", "Anchor")
                freeX: root.widgetValue("notes", "X")
                freeY: root.widgetValue("notes", "Y")
                locked: root.widgetValue("notes", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("notes", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(notesSlot); }
                onResized: root.stageRecordGesture(notesSlot)
                // notes is the first built-in editable widget: while its pad holds
                // focus the layer must grab the keyboard (bump kbWanted), and drop
                // the grab the instant it blurs, or the desktop is stranded.
                onEditingChanged: win.kbWanted += editing ? 1 : -1
                Component.onDestruction: if (editing) win.kbWanted -= 1
                NotesWidget {
                    s: root.widgetValue("notes", "Scale")
                    active: notesSlot.visible
                    wLogical: root.widgetValue("notes", "Width")
                    hLogical: root.widgetValue("notes", "Height")
                }
            }
            }
            }
        }

        Loader {
            id: dayprogressLoader
            anchors.fill: parent
            z: root.widgetZ("dayprogress")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("dayprogress", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: dayprogressSlot
                widget: "dayprogress"
                monitor: root.monitorName
                depthV: root.widgetDepth("dayprogress")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("dayprogress")
                visible: true
                anchor: root.widgetValue("dayprogress", "Anchor")
                freeX: root.widgetValue("dayprogress", "X")
                freeY: root.widgetValue("dayprogress", "Y")
                locked: root.widgetValue("dayprogress", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("dayprogress", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(dayprogressSlot); }
                onResized: root.stageRecordGesture(dayprogressSlot)
                DayProgressWidget {
                    s: root.widgetValue("dayprogress", "Scale")
                }
            }
            }
            }
        }

        Loader {
            id: shapeLoader
            anchors.fill: parent
            z: root.widgetZ("shape")
            active: root.widgetsShown && root.reloadReady && root.widgetValue("shape", "Enabled")
            sourceComponent: Component {
            Item {
                anchors.fill: parent
            WidgetSlot {
                id: shapeSlot
                widget: "shape"
                monitor: root.monitorName
                depthV: root.widgetDepth("shape")
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                z: root.widgetZ("shape")
                visible: true
                anchor: root.widgetValue("shape", "Anchor")
                freeX: root.widgetValue("shape", "X")
                freeY: root.widgetValue("shape", "Y")
                locked: root.widgetValue("shape", "Locked")
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSize
                snapEnabled: root.editGridSnap
                bg: "none"
                scaleCfg: root.widgetValue("shape", "Scale")
                onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                onDropped: (box) => { win.flashDrop(box); root.stageRecordGesture(shapeSlot); }
                onResized: root.stageRecordGesture(shapeSlot)
                ShapeWidget {
                    s: root.widgetValue("shape", "Scale")
                }
            }
            }
            }
        }

        Repeater {
            id: contributedRepeater
            // A count, not the records: a Repeater deep-copies a JS array, and every
            // record points at its whole set, so 200 installed widgets held 130 MB a
            // monitor with none of them shown.
            model: root.contributedRecords.length
            delegate: Loader {
                id: contributedLoader
                required property int index
                anchors.fill: parent
                readonly property var entry: root.contributedRecords[index] ?? null
                readonly property var set: entry?.set ?? ({})
                readonly property var record: entry?.record ?? ({})
                readonly property string prefix: String(record.prefix || "")
                readonly property string defaultSize: Array.isArray(record.sizes)
                    && record.sizes.length > 0 ? String(record.sizes[0]) : ""
                z: root.widgetZ(prefix)
                active: root.widgetsShown && root.reloadReady && set.prepared === true
                    && String(set.widgetUrl || "").length > 0
                    && root.widgetValue(prefix, "Enabled") === true

                sourceComponent: Component {
                    Item {
                        anchors.fill: parent
                        WidgetSlot {
                            id: contributedSlot
                            widget: contributedLoader.prefix
                            monitor: root.monitorName
                            depthV: root.widgetDepth(contributedLoader.prefix)
                            spatial: root.stageSpatial
                            mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                            mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                            z: root.widgetZ(contributedLoader.prefix)
                            // A face may leave on its own (slotHidden); the slot fades
                            // out with it, and stays while the desktop is being
                            // arranged so it can still be moved.
                            faceHidden: contributedWidget.item?.slotHidden === true
                                && !root.stageComposing && !root.stageEditing
                            visible: !contributedSlot.faceHidden || contributedSlot.opacity > 0
                            anchor: root.widgetValue(contributedLoader.prefix, "Anchor")
                            freeX: root.widgetValue(contributedLoader.prefix, "X")
                            freeY: root.widgetValue(contributedLoader.prefix, "Y")
                            locked: root.widgetValue(contributedLoader.prefix, "Locked")
                            composing: root.stageComposing
                            stageController: stageSelection
                            gridSize: root.editGridSize
                            snapEnabled: root.editGridSnap
                            readonly property bool ryokuStyle:
                                root.widgetValue(contributedLoader.prefix, "Style") === "ryoku"
                            bg: ryokuStyle
                                ? root.widgetValue(contributedLoader.prefix, "Bg") : "none"
                            scaleCfg: root.widgetValue(contributedLoader.prefix, "Scale")
                            radiusOverride: root.widgetValue(contributedLoader.prefix, "Radius")
                            pad: root.widgetValue(contributedLoader.prefix, "Pad") >= 0
                                ? root.widgetValue(contributedLoader.prefix, "Pad") : 0
                            borderWidth: root.widgetValue(contributedLoader.prefix, "Border")
                            borderOpacity: root.widgetValue(contributedLoader.prefix, "BorderOpacity")
                            backingOpacity: root.widgetValue(contributedLoader.prefix, "BackingOpacity")
                            onMenuRequested: (x, y, w) => root.openWidgetMenu(w, x, y)
                            onDropped: box => {
                                win.flashDrop(box);
                                root.stageRecordGesture(contributedSlot);
                            }
                            onResized: root.stageRecordGesture(contributedSlot)
                            onEditingChanged: win.kbWanted += editing ? 1 : -1
                            Component.onDestruction: if (editing) win.kbWanted -= 1

                            Loader {
                                id: contributedWidget
                                property string inkColorA: ""
                                // A widget that draws its own cards and effects says so, as
                                // a built-in does, so the slot never flattens it into its layer.
                                readonly property bool managesOwnEffects: item?.managesOwnEffects === true
                                readonly property bool editing: item?.editing === true
                                function tapped(x, y) { item?.tapped?.(x, y); }
                                source: contributedLoader.set.widgetUrl
                            }
                            Binding { target: contributedWidget.item; property: "faceId"; value: contributedLoader.record.id; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "kind"; value: contributedLoader.record.kind; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "prefix"; value: contributedLoader.prefix; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "screen"; value: root.screen; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "hostX"; value: contributedSlot.x; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "hostY"; value: contributedSlot.y; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "scaleCfg"; value: root.widgetValue(contributedLoader.prefix, "Scale"); when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "sizeCfg"; value: root.widgetValue(contributedLoader.prefix, "Size") || contributedLoader.defaultSize; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "inkColorA"; value: contributedWidget.inkColorA; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "ryokuStyle"; value: contributedSlot.ryokuStyle; when: contributedWidget.item !== null }
                            Binding { target: contributedWidget.item; property: "radiusCfg"; value: root.widgetValue(contributedLoader.prefix, "Radius"); when: contributedWidget.item !== null }
                            Binding {
                                target: contributedWidget.item
                                property: "optionOverrides"
                                value: ContributedWidgets.options(
                                    root.widgetValue(contributedLoader.prefix, "Opts"))
                                when: contributedWidget.item !== null
                            }
                        }
                    }
                }
            }
        }

        // one draggable PluginDesktopSlot per enabled desktopWidget plugin.
        // drag = write free pos. resize bracket = write scale. right-click
        // = per-tile menu. each commit goes through its own Process so a
        // Lock right after a drag can't stomp an in-flight write on
        // `persist`.
        Repeater {
            id: pluginRepeater
            model: root.widgetsShown ? win.desktopPluginIds : []
            delegate: PluginDesktopSlot {
                id: slot
                required property string modelData
                readonly property string pid: modelData
                readonly property string stageId: "plugin:" + slot.pid
                // Depth lift: a lifted tile rises above the in-front cut-outs
                // the way a lifted built-in does (docs/stage.md).
                z: root.widgetZ(slot.pid)
                // live registry entry for this id, re-resolved whenever
                // Registry reloads. placement (x/y/scale/bg) updates here
                // without rebuilding the delegate, because the model is the
                // stable id list, not the per-write plugin array.
                readonly property var entry: Registry.plugins.find(p => p.id === slot.pid) || null
                readonly property var dw: (entry && entry.placement && entry.placement.desktopWidget) || ({})
                readonly property bool stagePreviewSettled:
                    stageSelection.hasPluginPreview(slot.stageId)
                    && Math.round(slot.dw.x) === Math.round(stageSelection.pluginPreview(slot.stageId).x)
                    && Math.round(slot.dw.y) === Math.round(stageSelection.pluginPreview(slot.stageId).y)
                // host-supplied accent (the matugen parity): a plugin that
                // declares capabilities.colors gets an accent pushed in the way
                // built-ins do -- Auto (the palette accent), a pinned hex, or off
                // (its own palette). settings.colorAuto (default true) and
                // settings.color ("" = auto) choose; the props land on the
                // content by Binding, since a settings write reparses Registry
                // without rebuilding the content.
                readonly property var pset: (entry && entry.placement && entry.placement.settings) || ({})
                readonly property bool colorsCap: !!(entry && entry.manifest && entry.manifest.capabilities
                    && entry.manifest.capabilities.colors === true)
                readonly property bool colorAuto: slot.pset.colorAuto !== false
                readonly property string pinnedColor: (typeof slot.pset.color === "string") ? slot.pset.color : ""
                readonly property color hostAccent: (!slot.colorAuto && slot.pinnedColor.length > 0)
                    ? slot.pinnedColor : Scheme.accent
                readonly property bool hostAccentOn: slot.colorsCap && (slot.colorAuto || slot.pinnedColor.length > 0)
                readonly property string dir: entry ? entry.dir : ""
                readonly property string versionQuery: entry && entry.version
                    ? "?v=" + encodeURIComponent(entry.version) : ""

                pluginId: slot.pid
                monitor: root.monitorName
                visible: root.reloadReady
                locked: slot.dw.locked === true
                composing: root.stageComposing
                stageController: stageSelection
                gridSize: root.editGridSnap ? root.editGridSize : 1
                scaleCfg: slot.dw.scale || 0.85
                opacityCfg: slot.dw.opacity !== undefined ? slot.dw.opacity : 1
                freeX: slot.dw.x !== undefined ? slot.dw.x : 80
                freeY: slot.dw.y !== undefined ? slot.dw.y : 80
                bg: slot.dw.bg ? slot.dw.bg : ((entry && entry.manifest && entry.manifest.defaults && entry.manifest.defaults.desktopWidget && entry.manifest.defaults.desktopWidget.bg) || "card")
                radiusOverride: slot.dw.radius !== undefined ? slot.dw.radius : -1
                depthV: (slot.dw && slot.dw.depth !== undefined)
                    ? Math.max(0, Math.min(1, slot.dw.depth)) : 0.5
                spatial: root.stageSpatial
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)

                onMoved: (x, y) => {
                    const cmd = [root.placeTool, slot.pid, "desktopWidget",
                        "" + x, "" + y];
                    root.stageRecordPluginGesture(slot.pid, cmd);
                    persist.command = cmd;
                    persist.running = true;
                }
                onResized: (sc) => {
                    const x = slot.resizing ? Math.round(slot.dragX)
                        : (slot.dw.x !== undefined) ? slot.dw.x : Math.round(slot.x);
                    const y = slot.resizing ? Math.round(slot.dragY)
                        : (slot.dw.y !== undefined) ? slot.dw.y : Math.round(slot.y);
                    const lk = slot.dw.locked === true;
                    const cmd = [root.placeTool, slot.pid, "desktopWidget",
                        "" + x, "" + y, "" + sc, "" + lk];
                    root.stageRecordPluginGesture(slot.pid, cmd);
                    persist.command = cmd;
                    persist.running = true;
                }
                onLockRequested: (locked) => {
                    const x = slot.dw.x !== undefined ? slot.dw.x : Math.round(slot.x);
                    const y = slot.dw.y !== undefined ? slot.dw.y : Math.round(slot.y);
                    const cmd = [root.placeTool, slot.pid, "desktopWidget",
                        "" + x, "" + y, "" + slot.effectiveScale, "" + locked];
                    root.stageRecordPluginGesture(slot.pid, cmd);
                    persist.command = cmd;
                    persist.running = true;
                }
                onMenuRequested: (mx, my, id) => root.openPluginMenu(id, mx, my)
                onSettingsRequested: root.stageOpenSettings(slot.stageId)

                // when the content exposes `editing` (a focused text field),
                // the wallpaper layer grabs the keyboard for as long as it
                // stays true. the flag falls back to false if the content is
                // ever torn down, so the grab can't leak.
                readonly property bool editing: slot.visible && !!(item && item.editing)
                onEditingChanged: win.kbWanted += editing ? 1 : -1
                Component.onDestruction: if (editing) win.kbWanted -= 1

                property var api: QtObject {
                    property var mainInstance: svc.item
                    property var pluginSettings: (slot.entry && slot.entry.placement && slot.entry.placement.settings) ? slot.entry.placement.settings : ({})
                    property string pluginDir: slot.dir
                    function saveSettings() {}
                    // host image viewer: a real click on a photo tile calls
                    // this to open a dimmed, full-desktop enlarged view of the
                    // image (see photoViewer). Closed by click-away or Esc.
                    function expandImage(url) { photoViewer.open(url); }
                }

                PluginObjectSlot {
                    id: svc
                    source: slot.dir.length > 0 ? "file://" + slot.dir + "/service/Main.qml" + slot.versionQuery : ""
                    configure: (service) => { service.pluginApi = slot.api; }
                }

                contentUrl: slot.dir.length > 0 ? "file://" + slot.dir + "/content/Widget.qml" + slot.versionQuery : ""
                configure: (it) => {
                    it.pluginApi = slot.api;
                    it.screen = win.screen;
                    it.density = "compact";
                    it.s = 1;
                    it.widthBudget = 360;
                    it.active = true;
                }

                // push the host accent into the content live. accentColor is
                // always a real colour (never ""), and accentFromHost gates
                // whether the plugin honours it, so "off" = the plugin's own
                // palette. both apply only to a content that declares the props.
                Binding {
                    target: slot.item
                    property: "accentColor"
                    value: slot.hostAccent
                    when: slot.item !== null && slot.colorsCap && slot.item.accentColor !== undefined
                }
                Binding {
                    target: slot.item
                    property: "accentFromHost"
                    value: slot.hostAccentOn
                    when: slot.item !== null && slot.colorsCap && slot.item.accentFromHost !== undefined
                }
                Binding {
                    target: slot
                    property: "x"
                    value: stageSelection.pluginPreview(slot.stageId).x
                    when: stageSelection.hasPluginPreview(slot.stageId)
                        && !slot.stagePreviewSettled && !slot.dragging
                    restoreMode: Binding.RestoreBinding
                }
                Binding {
                    target: slot
                    property: "y"
                    value: stageSelection.pluginPreview(slot.stageId).y
                    when: stageSelection.hasPluginPreview(slot.stageId)
                        && !slot.stagePreviewSettled && !slot.dragging
                    restoreMode: Binding.RestoreBinding
                }


                // Edit-session frame, reparented to the overlay so it sits above
                // the tile and its chrome is always placed.
                StageOutline {
                    parent: composeOverlay
                    visible: root.stageComposing
                    box: slot.stageBox
                    radius: slot.radius
                    design: Theme.design
                    title: (slot.entry && slot.entry.manifest
                        && slot.entry.manifest.name)
                        ? slot.entry.manifest.name : slot.pid
                    selected: StageCfg.StageSession.contains(slot.stageId)
                    primary: StageCfg.StageSession.selected === slot.stageId
                    targetItem: slot
                    itemId: slot.stageId
                    provider: stageProviderLoader.item
                    inputBlocked: root.stageFramingHere
                    chromeScale: win.chromeScale
                    selection: stageSelection
                    host: composeOverlay
                    onPicked: modifiers =>
                        stageSelection.pick(slot.stageId, modifiers)
                    onSettings: root.stageOpenSettings(slot.stageId)
                    onRemove: root.stageRemoveWidget(slot.stageId)
                    onMenuRequested: (x, y) => root.openPluginMenu(slot.pid, x, y)
                    onBoxChanged: root.stagePublish(slot.stageId, box)
                }
            }
        }
        // The one place a stage layer is drawn (docs/stage.md): every cut layer,
        // each at its own z by its `front` flag -- behind the widgets (z 2) or in
        // front of them (z 4). Depth renders this stack still (motion off, no
        // backdrop); Parallax adds drift. Gated off for video/live walls.
        Repeater {
            id: stageLayers
            model: root.stageCut
                ? StageCfg.StageBackend.layerCountFor(root.wallpaperPath) : 0
            delegate: StageLayer {
                required property int index
                layerIndex: index + 1
                screenName: root.monitorName
                wallPath: root.wallpaperPath
                mode: root.stageMode
                url: StageCfg.StageBackend.layerUrlFor(root.wallpaperPath, index)
                fit: root.wallpaperFit
                z: StageCfg.StageBackend.layerFront(root.wallpaperPath, index) ? 4 : 2
                mouseNX: StageCfg.StageBackend.cursorNXFor(root.screen.name)
                mouseNY: StageCfg.StageBackend.cursorNYFor(root.screen.name)
                energy: VizCfg.Spectrum.energy
                spatial: root.stageSpatial
            }
        }

        // A normal wallpaper and the widgets both use their implicit z of 0.
        // Give the base painter a private floor so shortcuts can remain below
        // widgets without disappearing behind the opaque wallpaper.
        Binding {
            target: backdrop
            property: "z"
            value: -2
        }


        Loader {
            id: desktopIcons
            anchors.fill: parent
            // Keep the layer alive after the persistent adapter loads. Gating
            // the Loader on an initial empty itemsFor() result left it dormant
            // when states.json populated a moment later.
            active: StageIsland.Persistent.ready
            z: root.stageOn ? 2.5 : -1
            opacity: 1 - 0.75 * root.stageFramingDim
            enabled: !root.stageFramingHere
            readonly property bool keyboardNeeded: !!item && item.dialogOpen
            onKeyboardNeededChanged: win.kbWanted += keyboardNeeded ? 1 : -1
            Component.onDestruction: if (keyboardNeeded) win.kbWanted -= 1
            sourceComponent: StageShortcuts.DesktopShortcutsLayer {
                anchors.fill: parent
                screenName: root.monitorName
                wallpaperLight: Scheme.wallLstar >= 50
                surfaceScale: win.cardScale
                canvas: stageSelection
                overlayParent: desktopIconsOverlay
            }
        }
        // Modal shortcut cards rise independently; lifting the Loader would
        // also lift every tile over the desktop widgets.
        Item {
            id: desktopIconsOverlay
            anchors.fill: parent
            z: 1000
            visible: !!desktopIcons.item && desktopIcons.item.dialogOpen
            enabled: visible && !root.stageFramingHere
            opacity: 1 - 0.75 * root.stageFramingDim
        }


        StageShortcuts.DesktopShortcutDropArea {
            anchors.fill: parent
            z: root.stageOn ? 2.5 : -1
            screenName: root.monitorName
            iconsLayer: desktopIcons.item
            available: StageIsland.Persistent.ready && !root.stageFramingHere
        }

        // ── Edit widgets overlay (docs/stage.md, "Edit widgets") ──────
        // Hover and selection frames observe presses without stealing a drag;
        // only their action strip and corner handles take the pointer.
        Item {
            id: composeOverlay
            anchors.fill: parent
            z: 60
            visible: root.stageComposing
            enabled: !root.stageFramingHere
            opacity: 1 - 0.75 * root.stageFramingDim
            Behavior on opacity {
                NumberAnimation {
                    duration: Tokens.dur(180)
                    easing.type: Easing.OutCubic
                }
            }
            // The frame the one context bar rides; frames claim it themselves.
            property StageOutline primaryFrame: null

            L.CutRect {
                x: Math.min(stageSelection.marqueeAnchorX, stageSelection.marqueeX)
                y: Math.min(stageSelection.marqueeAnchorY, stageSelection.marqueeY)
                width: Math.abs(stageSelection.marqueeX - stageSelection.marqueeAnchorX)
                height: Math.abs(stageSelection.marqueeY - stageSelection.marqueeAnchorY)
                visible: stageSelection.marqueeActive && (width > 3 || height > 3)
                fill: L.Lithic.alpha(L.Lithic.sel, 0.08)
                strokeColor: L.Lithic.sel
                strokeWidth: Tokens.border * win.chromeScale
            }
            component WidgetFrame: StageOutline {
                id: wf
                property string wid: ""
                // Re-resolves as the widget's loader and slot come and go.
                readonly property var slotItem: root.slotFor(wf.wid)
                visible: wf.slotItem !== null
                box: wf.slotItem ? wf.slotItem.stageBox : Qt.rect(0, 0, 0, 0)
                radius: wf.slotItem ? wf.slotItem.radius : 0
                design: Theme.design
                title: root.widgetTitle(wf.wid)
                selected: StageCfg.StageSession.contains(wf.wid)
                primary: StageCfg.StageSession.selected === wf.wid
                targetItem: wf.slotItem
                itemId: wf.wid
                provider: stageProviderLoader.item
                inputBlocked: root.stageFramingHere
                chromeScale: win.chromeScale
                selection: stageSelection
                host: composeOverlay
                onPicked: modifiers => stageSelection.pick(wf.wid, modifiers)
                onSettings: root.stageOpenSettings(wf.wid)
                onRemove: root.stageRemoveWidget(wf.wid)
                onMenuRequested: (x, y) => root.openWidgetMenu(wf.wid, x, y)
                onBoxChanged: root.stagePublish(wf.wid, box)
            }
            Repeater {
                model: root.addItems.filter(row => row.enabled
                    && row.id !== "visualizer"
                    && String(row.id).indexOf("plugin:") !== 0)
                    .map(row => row.id)
                delegate: WidgetFrame {
                    required property string modelData
                    wid: modelData
                }
            }

            StageContextBar {
                anchors.fill: parent
                z: 150
                frame: composeOverlay.primaryFrame
                chromeScale: win.chromeScale
                groupMoving: stageSelection.moving
            }

            Loader {
                id: alignBar
                z: 200
                active: StageCfg.StageSession.selection.filter(id =>
                    String(id).indexOf("visualizer") !== 0).length >= 2
                    && !stageSelection.moving && !root.stageFramingHere
                readonly property rect selection: stageSelection.selectionRect
                readonly property real gap: Tokens.s3 * win.chromeScale
                readonly property bool below: alignBar.selection.y - alignBar.gap
                    - alignBar.height * win.chromeScale < 0
                // Scaled about its edge nearest the selection, so the gap holds.
                x: alignBar.selection.x + (alignBar.selection.width - width) / 2
                y: alignBar.below
                    ? alignBar.selection.y + alignBar.selection.height + alignBar.gap
                    : alignBar.selection.y - alignBar.gap - alignBar.height
                transformOrigin: alignBar.below ? Item.Top : Item.Bottom
                scale: win.chromeScale
                sourceComponent: StageEdit.EditAlignBar {
                    count: StageCfg.StageSession.selection.filter(id =>
                        String(id).indexOf("visualizer") !== 0).length
                    onRequested: mode => stageSelection.alignSelection(mode)
                }
            }
        }
        // While the Wallpaper catalogue owns this monitor, the card itself is
        // the gesture surface. It shares the transformed desktop coordinates,
        // then counter-scales its controls back to native pixels.
        StageWidgets.FadeLoader {
            id: wallpaperFramingOverlay
            anchors.fill: parent
            z: 300
            shown: root.stageEditing
                && StageServices.WallpaperLayout.liveScreen !== ""
                && StageServices.WallpaperLayout.liveScreen === root.monitorName
            active: wallpaperFramingOverlay.shown || wallpaperFramingOverlay.opacity > 0
            // The fading tail is visual only. Once another editor section
            // opens, widget presses must reach the widget layer immediately.
            enabled: wallpaperFramingOverlay.shown
            sourceComponent: StageEdit.EditWallpaperFramingOverlay {
                screenName: root.monitorName
                contentScale: win.cardScale
                shown: wallpaperFramingOverlay.shown
                cardRadius: StageIsland.Appearance.rounding.verylarge
                    * Stage.GlobalStates.editProgress
            }
        }
        }

        // The radial haze is evaluated per pixel by the scene graph. Focus
        // geometry only updates uniforms; it never rasterises and uploads a
        // full-output Canvas texture while a window moves.
        DeckFrost {
            anchors.fill: parent
            focusRect: root.deckFocusRect
            floorAlpha: root.deckFrostFloor
            strength: root.deckFrost
        }

        // The plain look shares the desktop surface but stays outside its blur.
        Item {
            anchors.fill: parent
            transform: Matrix4x4 { matrix: root.stageMatrix }
            visible: root.plainVisualizer
            opacity: 1 - 0.75 * root.stageFramingDim
            Loader {
                id: plainLooks
                anchors.fill: parent
                active: root.plainVisualizer
                sourceComponent: Viz.InlineVisualizer {
                    filter: "other"
                    anchors.fill: parent
                    demo: root.stageComposing
                    dpr: win.devicePixelRatio
                    detachable: root.partsDetachable
                }
            }
        }

        // The Stage Editor's card: the reference's EditModeCard (the live
        // wallpaper blurred and dimmed around the shrunk desktop, its rounded
        // corner and its shadow), drawn over the desktop and cut out to the
        // card the matrix above draws it into. Built only while the mode is
        // on or animating on this monitor; non-interactive.
        Loader {
            anchors.fill: parent
            z: 1
            enabled: false
            active: root.stageEditing && Stage.GlobalStates.editProgress > 0
            opacity: Math.max(0, Math.min(1, Stage.GlobalStates.editProgress))
            sourceComponent: StageBg.EditModeCard {
                wallpaperLayer: backdrop
                card: win.cardRect
                cardRadius: StageIsland.Appearance.rounding.verylarge * Stage.GlobalStates.editProgress
            }
        }

        Process { id: paletteProc }

        // Shared image viewer for desktop plugin tiles. A tile (e.g. Photo
        // Frame) calls pluginApi.expandImage(url) on a real click; this dims the
        // whole desktop and shows that image large + centered
        // (PreserveAspectFit, capped per axis at min(85% of the screen, the
        // image's own size) so small photos never upscale). Any click on the
        // scrim or the photo, or Esc, closes it. It rides this same wallpaper
        // layer, so it sits above the tiles as a full-desktop overlay.
        Item {
            id: photoViewer
            anchors.fill: parent
            z: 100

            // the image being shown; empty = closed.
            property url src: ""
            // `src` is a url: `src !== ""` is always true for an empty url (strict
            // type mismatch against a string), which opened the viewer on boot and
            // stranded kbWanted (an exclusive keyboard grab). Test length, as open() does.
            readonly property bool shown: String(photoViewer.src).length > 0

            visible: opacity > 0
            opacity: photoViewer.shown ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Theme.quick; easing.type: Theme.ease } }

            function open(url) { if (url && String(url).length > 0) photoViewer.src = url; }
            function close() { photoViewer.src = ""; }

            // Esc closes. The wallpaper layer only holds the keyboard while
            // something wants it (kbWanted), so bump it exactly like a focused
            // plugin text field and take active focus while shown.
            Keys.onEscapePressed: photoViewer.close()
            onShownChanged: {
                win.kbWanted += photoViewer.shown ? 1 : -1;
                if (photoViewer.shown)
                    photoViewer.forceActiveFocus();
            }
            Component.onDestruction: if (photoViewer.shown) win.kbWanted -= 1

            // dim scrim + click-away. Accepts both buttons so a click or
            // right-click anywhere closes, instead of falling through to a tile
            // or the global desktop menu behind it.
            Rectangle {
                anchors.fill: parent
                color: Qt.rgba(0, 0, 0, 0.78)
            }
            MouseArea {
                anchors.fill: parent
                enabled: photoViewer.shown
                acceptedButtons: Qt.LeftButton | Qt.RightButton
                onClicked: photoViewer.close()
            }

            // the enlarged print: rounded-clipped to match the tile aesthetic.
            // clicks fall through it to the MouseArea above, so tapping the photo
            // closes too.
            ClippingRectangle {
                anchors.centerIn: parent
                radius: Theme.radiusWidget
                color: "transparent"
                width: big.paintedWidth
                height: big.paintedHeight

                Image {
                    id: big
                    anchors.centerIn: parent
                    source: photoViewer.src
                    fillMode: Image.PreserveAspectFit
                    asynchronous: true
                    cache: true
                    smooth: true
                    width: implicitWidth > 0 ? Math.min(photoViewer.width * 0.85, implicitWidth) : photoViewer.width * 0.85
                    height: implicitHeight > 0 ? Math.min(photoViewer.height * 0.85, implicitHeight) : photoViewer.height * 0.85
                }
            }
        }

        // position/scale writeback for plugin tiles. ryoku-plugins-place
        // merges free x/y (+ optional scale/locked) into plugins.json;
        // Registry's file-watch then retunes every surface.
        Process { id: persist }

        StageDepthPick {
            id: depthPick
            z: 80
            wallPath: root.wallpaperPath
            monitor: root.monitorName
            placeTool: root.placeTool
            cover: root.wallpaperFit !== "Fill"
        }
        // the menu's plugin writes, apart from `persist` so a Remove or Lock
        // right after a drag doesn't trample its in-flight command.
        Process { id: hide }
        Process { id: pluginPlace }
    }

    // The desktop's right-click menu lives on its own Overlay layer-shell
    // surface, not inside the Bottom-layer widget window, so an open menu
    // always draws above every window instead of being buried under whatever
    // overlaps the click. It spans the whole output like the widget window
    // whose click opened it, so both measure the pointer from the same corner;
    // inside the work area the menu opened a bar's height away. It is mapped
    // only while the menu shows, so it never blocks the desktop's own input;
    // while shown a press anywhere outside the menu dismisses it, and it takes
    // keyboard on demand for the menu's keys. The host is built once the
    // desktop is ready, so the first right-click is not a synchronous build.
    PanelWindow {
        id: menuWin
        screen: root.screen
        visible: root.menusShowing
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        // A closing menu lets go at once, so the next press is not lost to it.
        mask: menuLoader.item && menuLoader.item.leaving ? noInput : null
        Region { id: noInput }
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "ryoku-desktop-menu"
        WlrLayershell.keyboardFocus: root.menusShowing ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
        anchors { top: true; left: true; right: true; bottom: true }

        Loader {
            id: menuLoader
            anchors.fill: parent
            active: root.reloadReady
            asynchronous: true
            onLoaded: if (root.pendingMenu) {
                const p = root.pendingMenu;
                root.pendingMenu = null;
                root.showMenu(p[0], p[1], p[2]);
            }
            sourceComponent: Component {
                DesktopPopupMenu {}
            }
        }
    }

    // The widget inspector (Customize sheet) rides its own Overlay surface next
    // to the menu one: exclusiveZone 0 keeps it inside the work area, clear of
    // the bars, dock and frame. Unlike the menu it never dismisses on an outside
    // click -- the surface masks to the sheet, so a press off it falls through to
    // the widgets and the user watches the widget retune live. Esc and the close
    // button dismiss; keyboard is taken on demand for the text fields.
    PanelWindow {
        id: inspectorWin
        screen: root.screen
        visible: root.inspectorShowing
        color: "transparent"
        exclusiveZone: 0
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "ryoku-desktop-inspector"
        WlrLayershell.keyboardFocus: root.inspectorShowing ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
        anchors { top: true; left: true; right: true; bottom: true }
        // Masked to the sheet so an outside press reaches the widgets; the video
        // picker draws full-surface, so drop the mask while it is open.
        mask: (root.inspectorShowing && !(inspectorLoader.item && inspectorLoader.item.pickerOpen === true)) ? inspectorMask : null
        Region { id: inspectorMask; item: inspectorLoader.item ? inspectorLoader.item.sheetItem : null }

        Loader {
            id: inspectorLoader
            anchors.fill: parent
            z: 90
            active: false
            onItemChanged: if (item && root.pendingInspector) {
                const p = root.pendingInspector;
                root.pendingInspector = null;
                root.openInspector(p);
            }
            sourceComponent: Component {
                WidgetInspector {}
            }
        }
    }

    Connections {
        target: root
        function onStageComposingChanged() {
            if (!root.stageComposing)
                return;
            root.closeMenu();
            if (inspectorLoader.item)
                inspectorLoader.item.close();
        }
    }

    // X-ray and the stage strip draw widgets that live on this surface from
    // their rectangles. Frames report every move; the reports gather and
    // reach the provider once per event, however many widgets a gesture moves.
    property var _publishPending: ({})
    function stagePublish(id, box) {
        if (!(box.width > 1 && box.height > 1))
            return;
        root._publishPending[id] = { x: box.x, y: box.y, width: box.width, height: box.height };
        Qt.callLater(root._flushPublish);
    }
    function _flushPublish() {
        const pending = root._publishPending;
        root._publishPending = ({});
        const provider = stageProviderLoader.item;
        if (provider)
            provider.publishRects(pending);
    }
    function stagePublishAll() {
        for (const row of root.addItems) {
            if (!row.enabled || row.id === "visualizer")
                continue;
            const item = root.slotFor(row.id);
            if (item)
                root.stagePublish(row.id, Qt.rect(item.x, item.y, item.width, item.height));
        }
        for (let i = 0; i < (VizCfg.Config.enabled ? VizCfg.Config.count : 0); ++i) {
            const id = "visualizer:" + VizCfg.Config.idAt(i);
            const item = root.slotFor(id);
            if (item)
                root.stagePublish(id, Qt.rect(item.x, item.y, item.width, item.height));
        }
    }

    // The Stage Editor's store bridge, mounted while the chrome frames this
    // screen: the ported drawer then lists and edits Ryoku's real widgets
    // (widgets.json, plugins.json, the visualizer) instead of the island's own
    // copy of the reference's store (docs/stage.md). It also lists the RyoStore
    // widget sets this desktop does not have yet, beside rather than inside
    // addItems: those rows cannot be placed until their set is installed.
    Loader {
        id: stageProviderLoader
        active: root.stageComposing
        onLoaded: Qt.callLater(root.stagePublishAll)
        sourceComponent: StageWidgetProvider {
            monitor: root.monitorName
            slotFor: id => root.slotFor(id)
            rows: root.addItems
            installedSets: root.contributedWidgetSets
            placeTool: root.placeTool
            wallpaperPath: root.wallpaperPath
        }
    }
}
