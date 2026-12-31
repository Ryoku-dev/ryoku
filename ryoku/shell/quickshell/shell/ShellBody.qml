pragma ComponentBehavior: Bound

import Quickshell
import shell.services
import Lithic
import "modules/visualizer/Singletons" as VizCfg
import "modules/stage/Singletons" as StageCfg
import "components"
import "modules/wallpaper"
import "modules/wallpaper/Singletons" as WallCfg
import "modules/desktop"
// qualified since an unqualified Motion.qml and Visualizer.qml shadow the shell.services singletons and fail to load
import "modules/visualizer" as Viz
import "modules/bar"
import "modules/dictation"
import "modules/polkit"
import "modules/sidebar"
import "modules/dock"
import "modules/launcher"
import "modules/overview"
import "modules/clipboard"
import "modules/power"
import "modules/kit" as Kit
import QtQuick
import Quickshell.Io
import Quickshell.Wayland
import "modules/osd"
import "modules/notifications"
import "modules/capture"
import "modules/ask"
import "modules/gamebar"
import "modules/confirm"
import Ryoku.Ui
import Ryoku.Ui.Singletons
import stage.modules.common as StageIsland
import stage as Stage

/**
 * The single resident Ryoku shell instance.
 *
 * One body for the whole desktop, loaded by shell.qml. It brings the shared
 * service singletons online, holds the per-monitor ShellState every surface
 * binds its visibility to, and registers the shell's in-QML global shortcuts.
 * Each monitor gets one Scope carrying that screen's ShellState slice (st);
 * every migrated surface is instantiated once inside it and binds its screen
 * and its visibility to the slice, so a keybind that flips a flag on the active
 * monitor reveals or hides exactly this monitor's copy in-process, where the
 * old shell spawned a ryoku-shell client per press across separate surface
 * processes.
 *
 * The ryoku-shell daemon launches this instance as `qs -c shell`, the live
 * desktop. Where the compositor offers a global-shortcuts protocol its binds
 * dispatch straight to the shortcuts registered here.
 */
import "modules/subshell" as Subshell

Scope {
    id: root
    // A store desktop starts once every screen's desktop layer has drawn.
    Subshell.Host {
        desktopPainted: root.docksMayMount
    }
    property var desktopLayersReady: ({})
    function markDesktopLayerReady(name) {
        const next = Object.assign({}, desktopLayersReady);
        next[name] = true;
        desktopLayersReady = next;
    }
    readonly property bool docksMayMount: {
        const screens = ShellState.screens;
        if (!screens.length) return false;
        for (const screen of screens)
            if (!desktopLayersReady[screen.name]) return false;
        return true;
    }
    // The active subshell or bar style may draw its own dock instead; a dock
    // contribution picked in Hub still runs in the dock host.
    readonly property bool itemOwnsDock: Shells.owns("dock") && Shells.selected("dock") === null
    // One deferred-build wave for the cheap event-driven surfaces (the OSDs and
    // the notification column), armed 1.5 s into boot so a keypress or an
    // arriving toast never waits on a component build. Everything heavier is
    // built on its own first open and torn down a grace period after every
    // close, so nothing parses, instantiates or commits for a surface nobody
    // asked for. The grace is what protects the animations: a surface is only
    // ever destroyed while it sits closed.
    property int warm: 0
    Timer { interval: 1500; running: true; repeat: false; onTriggered: root.warm = 1 }

    // Construct the shared services (ShellState's per-monitor state now, heavier
    // providers as surfaces migrate) at load rather than on the first keybind.
    ServiceLoader {
        services: [ShellState, ScreenTime, Keypresses, KeyboardLayout, BatteryAlerts, PluginBuilds, LockKeys]
    }

    // the phone bridge pulls in every phone service, so it's built on enable or on Kit's first call
    // and kept after that since it has to write the off state
    readonly property bool phoneOn: Config.phone?.enabled ?? false
    property bool phoneBuilt: false
    onPhoneOnChanged: if (root.phoneOn) root.buildPhone()
    function buildPhone(): var {
        if (!root.phoneBuilt) {
            // quickshell ignores a second handler for a target so the stand-in leaves first
            phoneStandIn.enabled = false;
            root.phoneBuilt = true;
        }
        return phoneLoader.item;
    }
    IpcHandler {
        id: phoneStandIn
        target: "phone"
        enabled: !root.phoneOn

        function refresh(): string {
            const bridge = root.buildPhone();
            return bridge ? bridge.refresh() : "err " + I18n.tr("The action failed");
        }
        function install(): string {
            const bridge = root.buildPhone();
            return bridge ? bridge.startInstallAction("install") : "err " + I18n.tr("The action failed");
        }
        function remove(): string {
            const bridge = root.buildPhone();
            return bridge ? bridge.startInstallAction("remove") : "err " + I18n.tr("The action failed");
        }
    }
    LazyLoader {
        id: phoneLoader
        component: root.phoneBuilt
            ? Qt.createComponent("shell.modules.phone", "PhoneBridge", Component.PreferSynchronous) : null
        active: root.phoneBuilt && phoneLoader.component !== null
        Component.onCompleted: if (root.phoneOn) root.buildPhone()
    }
    // Kit reads a missing state file as the shell not running, so a blank one says it's up
    FileView {
        id: phoneStateStandIn
        printErrors: false
        onLoadFailed: if (!root.phoneBuilt) setText("\n")
        // set once after startup, a path binding on phoneOn looped while the shell came up
        Component.onCompleted: Qt.callLater(() => {
            if (!root.phoneBuilt && !root.phoneOn)
                phoneStateStandIn.path = (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/ryoku/phone/state.json";
        })
    }

    readonly property string reloadStatePath: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/ryoku-reload-cover.json"
    readonly property string reloadCoverBin: Quickshell.env("RYOKU_SHELL_DIR")
        ? Quickshell.env("RYOKU_SHELL_DIR") + "/scripts/ryoku-reload-cover"
        : "ryoku-reload-cover"
    property string reloadToken: ""
    property bool reloadFinishSent: false
    property bool reloadReleaseArmed: false
    property var reloadScreens: ({})
    function setReloadScreenReady(name: string, ready: bool): void {
        var next = ({});
        for (var key in reloadScreens)
            next[key] = reloadScreens[key];
        next[name] = ready;
        reloadScreens = next;
        finishReloadCover();
    }
    function finishReloadCover(): void {
        if (!reloadToken || reloadFinishSent)
            return;
        for (var i = 0; i < Quickshell.screens.length; i++) {
            var screen = Quickshell.screens[i];
            if (!screen || !reloadScreens[screen.name])
                return;
        }
        if (!reloadReleaseArmed) {
            reloadReleaseArmed = true;
            reloadHold.restart();
        }
    }

    FileView {
        id: reloadState
        path: root.reloadStatePath
        blockLoading: true
        printErrors: false
        // One read at load, never again: a shell that was already up when a
        // reload armed the cover must not steal the next instance's finish by
        // re-reading the token mid-teardown.
        watchChanges: false
        onLoaded: {
            try {
                const token = JSON.parse(text() || "{}").token;
                root.reloadToken = typeof token === "string" && /^[0-9a-f]{32}$/.test(token) ? token : "";
            } catch (error) {
                root.reloadToken = "";
            }
            root.finishReloadCover();
        }
    }
    Timer {
        id: reloadHold
        interval: 1500
        onTriggered: {
            if (!root.reloadToken || root.reloadFinishSent)
                return;
            root.reloadFinishSent = true;
            reloadFinish.command = [root.reloadCoverBin, "finish", root.reloadToken];
            reloadFinish.running = true;
        }
    }

    Process {
        id: reloadFinish
    }

    // Power Saver strips compositor blur and shadow too (the heaviest present-time
    // GPU cost), reusing the decoration.lua path lowPowerMode already takes. Perf
    // folds the active power profile into its switches; mirror the profile-driven
    // "saver" flag to a cache the compositor reads, and reload it when it flips
    // so it re-reads the value live. Seeded once at load with no reload
    // (login already parsed the right value); only a later profile change reloads.
    FileView {
        id: hyprPerf
        path: (Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")) + "/ryoku/hypr-perf.json"
        printErrors: false
        property bool armed: false
        onSaved: if (hyprPerf.armed) Wm.reloadConfig("")
        JsonAdapter { id: hyprPerfA; property bool saver: false }
        Component.onCompleted: {
            hyprPerfA.saver = Perf.saver;
            hyprPerf.writeAdapter();
        }
    }
    Connections {
        target: Perf
        function onSaverChanged() {
            hyprPerf.armed = true;
            hyprPerfA.saver = Perf.saver;
            hyprPerf.writeAdapter();
        }
    }

    // One window follows focus rather than creating a copy on every output.
    LazyLoader {
        activeAsync: Dictation.active
        DictationSurface {}
    }
    LazyLoader {
        activeAsync: Dictation.wakeWord !== "" && !Dictation.active
        WakeMark {}
    }
    VoiceMarks { scanRoot: root }
    AgentPresence {}


    // The administrator password card: the selected polkit contribution, else
    // Ryoku's own for every style that neither owns polkit nor hosts it
    // through the surface bus.
    LazyLoader {
        activeAsync: Polkit.active && (Shells.selected("polkit") !== null
            || (!Polkit.foreign && ShellState.surfaceHosts === 0))
        PolkitHost {}
    }
    // The keyring's card under the same styles; the others grow the island.
    LazyLoader {
        activeAsync: Keyring.active && ShellState.surfaceHosts === 0 && !Shells.owns("keyring")
        KeyringPrompt {}
    }

    // Controllers with one instance for the whole desktop. Each costs nothing
    // until it opens, and runs the contribution selected for its kind or
    // Ryoku's own.
    PowerMenuHost {
        id: powerHost
    }
    WallpaperPickerHost {
        id: wallpaperPickerHost
    }
    Kit.CheatsheetHost {
        id: cheatsheetHost
    }
    // Super+.: the settings window of the subshell in use, else its Settings page
    Subshell.SettingsWindowHost {
        id: subshellSettingsHost
    }
    // `ryoku-shell plugin <id>` under a style with no frame menus
    PluginFloatHost {}

    // One per-monitor surface stack. Each screen gets a Scope carrying its
    // ShellState slice (st); every resident surface binds its screen and its
    // visibility to that slice, so flipping a flag on the active monitor reveals
    // or hides this monitor's copy. The order here reads top-to-bottom only; the
    // Wayland layer each surface maps on decides the real stacking.
    Variants {
        model: ShellState.screens

        Scope {
            id: perScreen
            required property var modelData
            readonly property var st: ShellState.forScreen(modelData)
            readonly property bool reloadReady: wallpaper.reloadReady && desktop.reloadReady
            onReloadReadyChanged: root.setReloadScreenReady(modelData.name, reloadReady)
            Component.onCompleted: root.setReloadScreenReady(modelData.name, reloadReady)

            // Always-on backdrop and desktop widget layer.
            Wallpaper {
                id: wallpaper
                screen: perScreen.modelData
            }
            Desktop {
                id: desktop
                screen: perScreen.modelData
                onSurfaceReadyChanged: if (surfaceReady) root.markDesktopLayerReady(perScreen.modelData.name)
                active: true
                widgetsEnabled: Tokens.widgetsEnabledFor(perScreen.modelData.name)
                wallpaperUrl: wallpaper.wallpaperUrl
                wallpaperPath: wallpaper.wallpaperPath
                wallpaperFit: wallpaper.fit
                wallpaperTransition: wallpaper.transition
                wallpaperLayout: wallpaper.layout
                videoUrl: wallpaper.videoUrl
                wallpaperLive: wallpaper.live
                scenePointer: wallpaper.scenePointer
                videoMuted: wallpaper.videoMuted
                videoVolume: wallpaper.videoVolume
                videoPaused: wallpaper.videoPaused
            }

            // A blurred copy of the wallpaper for the compositor's overview
            // backdrop, mapped below the desktop so it shows only in the
            // overview. Built only where the capability and the user's setting
            // both ask for it; a box with the backdrop off never pays for it.
            LazyLoader {
                id: backdropLoader
                activeAsync: Wm.caps.overviewBackdrop === true && WallCfg.OverviewBackdropConfig.enabled
                OverviewBackdrop {
                    screen: perScreen.modelData
                    available: Wm.caps.overviewBackdrop === true
                    overviewOpen: Wm.overviewOpen
                    wallpaperUrl: wallpaper.wallpaperUrl
                }
            }

            // Build the separate window only for the explicit Above windows
            // mode. Inferring it from the inline hosts races their bindings when
            // the ordinary toggle enables the visualizer.
            LazyLoader {
                id: vizLoader
                activeAsync: VizCfg.Config.enabled && Perf.visualizerResident
                    && perScreen.st && perScreen.st.visualizerOverlay
                    && !desktop.hostsVisualizer
                Viz.Visualizer {
                    id: perScreenViz
                    screen: perScreen.modelData
                    mode: "overlay"
                    suppressed: !wallpaper.reloadReady
                }
            }

            // The frame bar (Phase 2): reads its own reveal from this slice.
            Frame {
                modelData: perScreen.modelData
            }


            // nothing of the Game Bar exists while it is closed with no pins
            LazyLoader {
                id: gameBarLoader
                // the bar reports its own hold through this flag, reading item.holding here looped
                property bool held: false
                activeAsync: (Config.gamebar.enabled
                        && (GameBarStore.open || GameBarStore.asList(GameBarStore.pinned).length > 0))
                    || held
                GameBar {
                    modelData: perScreen.modelData
                    onHoldingChanged: gameBarLoader.held = holding
                    Component.onCompleted: gameBarLoader.held = holding
                }
            }

            LazyLoader {
                id: controlsLoader
                property bool open: SidebarState.isOpen(perScreen.modelData)
                property bool showNow: false
                activeAsync: open || controlsHold.running
                onItemChanged: if (item) Qt.callLater(() => controlsLoader.showNow = controlsLoader.open)
                onOpenChanged: {
                    showNow = open && item !== null;
                    if (!open && active) controlsHold.restart();
                }
                Sidebar {
                    screen: perScreen.modelData
                    active: controlsLoader.showNow
                }
            }
            // The controls tree is expensive to construct; keep it across ordinary
            // toggles while its active-gated probes and surfaces remain stopped.
            // and past that while the sidebar item's own window is still up
            Timer {
                id: controlsHold
                interval: 15000
                repeat: true
                onTriggered: if (!(controlsLoader.item?.holdsWindow ?? false)) stop()
            }


            LazyLoader {
                id: askLoader
                property bool open: perScreen.st ? perScreen.st.askOpen : false
                property bool showNow: false
                activeAsync: open || askHold.running
                onItemChanged: if (item) Qt.callLater(() => askLoader.showNow = askLoader.open)
                onOpenChanged: {
                    showNow = open && item !== null;
                    if (!open && active) askHold.restart();
                }
                AskBar {
                    screen: perScreen.modelData
                    active: askLoader.showNow
                    mode: perScreen.st ? perScreen.st.askMode : "ask"
                    onRequestClose: if (perScreen.st) perScreen.st.askOpen = false
                    onModeChangeRequested: mode => ShellState.setAskMode(perScreen.modelData, mode)
                }
            }
            Timer { id: askHold; interval: 15000 }

            // One cheap host per monitor loads only the selected dock design.
            // The surface itself remains independent of the active bar style.
            // The dock stays through the Stage Editor session (like the bar):
            // the dock catalogue edits it live inside the editor's card, and it
            // publishes the edge it occupies (GlobalStates.dockInsets).
            UniversalDockHost {
                id: dockLoader
                screen: perScreen.modelData
                surfaceVisible: desktop.surfaceReady && !root.itemOwnsDock
            }

            // The dock's right-click context menu: a full-screen overlay on the
            // monitor that owns the open menu (the thin dock strip cannot host it).
            // The Ryoku design and docks installed from RyoStore share it.
            LazyLoader {
                id: dockMenuLoader
                property bool open: !root.itemOwnsDock
                    && (Dock.design === "ryoku" || Dock.storeDesign)
                    && Dock.menuOpen && Dock.menuScreen === perScreen.modelData.name
                activeAsync: open || dockMenuHold.running
                onOpenChanged: if (!open && active) dockMenuHold.restart()
                DockMenuOverlay {
                    screen: perScreen.modelData
                }
            }
            Timer { id: dockMenuHold; interval: 2000 }

            // Toggle-driven overlays: built on first open (async, so the key
            // press never blocks on a component build) and destroyed 15 s after
            // every close, once the slide-out has long finished.
            // The inner surface must be BORN closed and opened one tick later:
            // its reveal is driven by an active-change, and an item created with
            // the flag already true would never animate (or show) at all.
            LazyLoader {
                id: launcherLoader
                property bool open: perScreen.st ? perScreen.st.launcherOpen : false
                property bool showNow: false
                activeAsync: open || launcherHold.running
                onItemChanged: if (launcherLoader.item) Qt.callLater(function() { launcherLoader.showNow = launcherLoader.open; })
                onActiveChanged: if (!active) launcherCollect.restart()
                onOpenChanged: {
                    if (launcherLoader.open) {
                        if (launcherLoader.item) launcherLoader.showNow = true;
                        return;
                    }
                    launcherLoader.showNow = false;
                    if (launcherLoader.active) launcherHold.restart();
                }
                Launcher {
                    screen: perScreen.modelData
                    active: launcherLoader.showNow
                    onRequestClose: if (perScreen.st) perScreen.st.launcherOpen = false
                }
            }
            Timer { id: launcherHold; interval: 15000 }
            Timer {
                id: launcherCollect
                interval: 1000
                onTriggered: if (!launcherLoader.active) gc()
            }
            LazyLoader {
                id: overviewLoader
                property bool open: perScreen.st ? perScreen.st.overviewOpen : false
                property bool showNow: false
                activeAsync: open || overviewHold.running
                onItemChanged: if (overviewLoader.item) Qt.callLater(function() { overviewLoader.showNow = overviewLoader.open; })
                onOpenChanged: {
                    if (overviewLoader.open) {
                        if (overviewLoader.item) overviewLoader.showNow = true;
                        return;
                    }
                    overviewLoader.showNow = false;
                    if (overviewLoader.active) overviewHold.restart();
                }
                OverviewSurface {
                    screen: perScreen.modelData
                    active: overviewLoader.showNow
                    onRequestClose: if (perScreen.st) perScreen.st.overviewOpen = false
                }
            }
            Timer { id: overviewHold; interval: 15000 }
            LazyLoader {
                id: clipboardLoader
                property bool open: perScreen.st ? perScreen.st.clipboardOpen : false
                property bool showNow: false
                activeAsync: open || clipboardHold.running
                onItemChanged: if (clipboardLoader.item) Qt.callLater(function() { clipboardLoader.showNow = clipboardLoader.open; })
                onOpenChanged: {
                    if (clipboardLoader.open) {
                        if (clipboardLoader.item) clipboardLoader.showNow = true;
                        return;
                    }
                    clipboardLoader.showNow = false;
                    if (clipboardLoader.active) clipboardHold.restart();
                }
                ClipboardSurface {
                    screen: perScreen.modelData
                    active: clipboardLoader.showNow
                    onRequestClose: if (perScreen.st) perScreen.st.clipboardOpen = false
                }
            }
            Timer { id: clipboardHold; interval: 15000 }
            // Shell-wide per-monitor surfaces. The OSDs and the popup column are
            // event-driven: their sources join the first wave and stay resident,
            // and each builds its window on a trigger and drops it once the exit
            // has finished, so an idle desktop maps and holds none of them.
            // The capture overlays are per-flow: built on the flow's first
            // signal, kept across the flow's pauses, dropped 20 s after it ends.
            LazyLoader {
                id: osdVolumeLoader
                activeAsync: root.warm >= 1
                OsdWindow {
                    modelData: perScreen.modelData
                    kind: "volume"
                }
            }
            LazyLoader {
                id: osdMicLoader
                activeAsync: root.warm >= 1
                OsdWindow {
                    modelData: perScreen.modelData
                    kind: "mic"
                }
            }
            LazyLoader {
                id: osdBrightnessLoader
                activeAsync: root.warm >= 1
                OsdWindow {
                    modelData: perScreen.modelData
                    kind: "brightness"
                }
            }
            LazyLoader {
                id: osdKeyboardLoader
                activeAsync: root.warm >= 1
                OsdWindow {
                    modelData: perScreen.modelData
                    kind: "keyboard"
                }
            }
            LazyLoader {
                id: osdLockLoader
                activeAsync: root.warm >= 1
                OsdWindow {
                    modelData: perScreen.modelData
                    kind: "lock"
                }
            }
            LazyLoader {
                id: notifsLoader
                activeAsync: root.warm >= 1 || Notifs.popups.length > 0
                NotificationPopups {
                    modelData: perScreen.modelData
                }
            }
            LazyLoader {
                id: regionLoader
                property bool open: Recorder.anyActive
                activeAsync: open || regionHold.running
                onOpenChanged: if (!open && active) regionHold.restart()
                RegionOverlay {
                    modelData: perScreen.modelData
                }
            }
            Timer { id: regionHold; interval: 20000 }
            LazyLoader {
                id: captureLoader
                property bool open: Capture.selecting !== ""
                activeAsync: open || captureHold.running
                onOpenChanged: if (!open && active) captureHold.restart()
                CaptureOverlay {
                    modelData: perScreen.modelData
                }
            }
            Timer { id: captureHold; interval: 20000 }
            LazyLoader {
                id: cameraLoader
                property bool open: Camera.active
                activeAsync: open || cameraHold.running
                onOpenChanged: if (!open && active) cameraHold.restart()
                CameraOverlay {
                    modelData: perScreen.modelData
                }
            }
            Timer { id: cameraHold; interval: 20000 }
            LazyLoader {
                id: keypressLoader
                property bool open: Keypresses.active
                activeAsync: open || keypressHold.running
                onOpenChanged: if (!open && active) keypressHold.restart()
                KeypressOverlay {
                    modelData: perScreen.modelData
                }
            }
            Timer { id: keypressHold; interval: 20000 }
            // The floating recording island: the one recording HUD on every bar
            // style, a standalone layer-shell surface rather than frame chrome. It
            // shows on the output being recorded -- the screen holding the region
            // box, else the focused output, else the first screen -- so a
            // multi-monitor setup gets one island on the right screen. A
            // recording contribution picked in Hub draws in its place. While the
            // active item owns "recording" it draws the status itself, so the
            // island stays closed, and closes at once if ownership arrives mid-capture.
            LazyLoader {
                id: recordIslandLoader
                readonly property bool isTarget: {
                    var s = perScreen.modelData;
                    var m = /^(\d+)x(\d+)\+(-?\d+)\+(-?\d+)$/.exec(Recorder.regionGeom);
                    if (m) {
                        var ox = parseInt(m[3]);
                        var oy = parseInt(m[4]);
                        return ox >= s.x && ox < s.x + s.width && oy >= s.y && oy < s.y + s.height;
                    }
                    if (Wm.focusedOutput && Wm.focusedOutput.length > 0)
                        return s.name === Wm.focusedOutput;
                    return ShellState.screens.length > 0 && ShellState.screens[0].name === s.name;
                }
                property bool open: isTarget && (Recorder.anyActive || Recorder.countingDown)
                    && (Shells.selected("recording") !== null || !Config.styleOwnsRecording)
                activeAsync: open || (recordIslandHold.running
                    && (Shells.selected("recording") !== null || !Config.styleOwnsRecording))
                onOpenChanged: if (!open && active) recordIslandHold.restart()
                RecordingHost {
                    modelData: perScreen.modelData
                    dockHost: dockLoader
                }
            }
            Timer { id: recordIslandHold; interval: 20000 }
            // Shown only on the monitor whose frame bar raised it; the positive
            // button runs the power action through the daemon, then clears.
            LazyLoader {
                id: confirmLoader
                property bool open: ShellState.sessionAction !== ""
                activeAsync: open || confirmHold.running
                onOpenChanged: if (!open && active) confirmHold.restart()
                RyokuConfirmationDialog {
                    modelData: perScreen.modelData
                    action: ShellState.sessionActionMonitor === perScreen.modelData.name ? ShellState.sessionAction : ""
                    message: ShellState.sessionMessage
                    positiveLabel: ShellState.sessionPositive
                    negativeLabel: I18n.tr("Cancel")
                    onConfirmed: a => { SessionActions.run(a); ShellState.clearSessionAction(); }
                    onCancelled: ShellState.clearSessionAction()
                }
            }
            Timer { id: confirmHold; interval: 5000 }
            LazyLoader {
                id: updatePromptLoader
                property bool open: UpdatePrompt.active
                    && (UpdatePrompt.mon === ""
                        ? (ShellState.screens.length > 0
                            && ShellState.screens[0].name === perScreen.modelData.name)
                        : UpdatePrompt.mon === perScreen.modelData.name)
                activeAsync: open
                RyokuConfirmationDialog {
                    modelData: perScreen.modelData
                    action: updatePromptLoader.open ? "update-prompt" : ""
                    eyebrow: UpdatePrompt.eyebrow !== "" ? UpdatePrompt.eyebrow : I18n.tr("Update")
                    eyebrowGloss: "更新"
                    title: UpdatePrompt.title
                    icon: UpdatePrompt.icon !== "" ? UpdatePrompt.icon : "system_update"
                    message: UpdatePrompt.detail
                    items: UpdatePrompt.items
                    positiveLabel: UpdatePrompt.positive
                    negativeLabel: UpdatePrompt.negative !== "" ? UpdatePrompt.negative : I18n.tr("Cancel")
                    onConfirmed: UpdatePrompt.answer("positive")
                    onCancelled: UpdatePrompt.answer("negative")
                }
            }
        }
    }

    // Keep the edit chrome alive through its closing transition, then release
    // its component graph until another edit session starts. Both hosts below
    // load by path: an inline component compiles its whole type graph at shell
    // start (~250 files, 15-20 MB) even when it never opens.
    LazyLoader {
        id: stageEditorLoader
        activeAsync: StageCfg.StageSession.widgets
            || Stage.GlobalStates.editMode
            || Stage.GlobalStates.editProgress > 0
        onItemChanged: {
            if (!item || !StageCfg.StageSession.widgets)
                return;
            Stage.GlobalStates.openEditMode(StageCfg.StageSession.monitor);
            item.showSection();
        }
        source: Qt.resolvedUrl("modules/stage/StageEditorHost.qml")
    }

    // The single surface-toggle mapping. Every shell surface id resolves to one
    // transition here: a per-monitor ShellState flip, a global config toggle, or
    // a request onto the shared surface bus. A CustomShortcut press and the
    // `ryoku-shell <id>` fallback both end at the same transition, whether the
    // surface is hosted by the frame or by a sidebar.
    function toggleSurface(id) {
        const st = ShellState.forActive();
        const mon = st && st.modelData ? st.modelData.name : "";
        switch (id) {
        case "barToggle":
            if (st)
                st.barRevealed = !st.barRevealed;
            break;
        case "launcher":
            if (st)
                st.launcherOpen = !st.launcherOpen;
            break;
        case "overview":
            // a selected overview component opens through the per-monitor flag;
            // without one the compositor's own overview wins where it has one
            if (Shells.selected("overview") !== null) {
                if (st)
                    st.overviewOpen = !st.overviewOpen;
            } else if (Wm.caps.nativeOverview) {
                Wm.toggleOverview();
            } else if (Wm.caps.windowGeometry && st) {
                st.overviewOpen = !st.overviewOpen;
            }
            break;
        case "visualizer":
            VizCfg.Config.setEnabled(!VizCfg.Config.enabled);
            break;
        case "visualizer-overlay":
            if (st)
                st.visualizerOverlay = !st.visualizerOverlay;
            break;
        case "visualizer-place":
            root.placeVisualizer(!StageCfg.StageSession.active);
            break;
        case "quicksettings":
            ShellState.requestSurfaceActive("sidebar-left", undefined);
            break;
        case "wallpaper-menu":
            ShellState.requestSurfaceActive("wallpaper", undefined);
            break;
        case "clipboard":
            if (st)
                st.clipboardOpen = !st.clipboardOpen;
            break;
        case "gamebar":
            if (Config.gamebar.enabled)
                GameBarStore.toggleBar(Wm.focusedOutput);
            break;
        case "settings":
            Bus.run("hub open");
            break;
        case "subshell-settings":
            subshellSettingsHost.toggle(mon);
            break;
        case "cheatsheet":
            cheatsheetHost.toggle(mon);
            break;
        case "power":
            powerHost.toggle(mon);
            break;
        case "wallpaper-picker":
            wallpaperPickerHost.toggle(mon);
            break;
        case "screenshot":
            Quickshell.execDetached(["ryoku-cmd-ryoshot"]);
            break;
        case "ask":
            ShellState.requestSurfaceActive("ask", undefined);
            break;
        }
    }

    // With no global-shortcuts protocol a keybind reaches the shell by spawning
    // `ryoku-shell <id>`. Shell-wide flag surfaces are handled here; frame menus
    // and sidebars consume the same surfaceRequested bus in their per-monitor
    // hosts, so each request still has exactly one owner.
    Connections {
        target: ShellState
        function onSurfaceRequested(id, mon, ctx) {
            switch (id) {
            case "launcher":
            case "clipboard":
            case "gamebar":
            case "settings":
                root.toggleSurface(id);
                break;
            case "cheatsheet":
                cheatsheetHost.toggle(mon);
                break;
            case "power":
                powerHost.toggle(mon);
                break;
            // "wallpaper" is the desktop menu's and `ryoku-shell wallpaper-menu`'s id
            case "wallpaper":
            case "wallpaper-picker":
                wallpaperPickerHost.toggle(mon);
                break;
            case "subshell-settings":
                subshellSettingsHost.toggle(mon);
                break;
            case "barToggle":
            case "overview":
            case "screenshot":
            case "visualizer":
            case "visualizer-overlay":
            case "visualizer-place":
                root.toggleSurface(id);
                break;
            }
        }
    }

    // In-process global shortcuts. Each dispatches to the one toggleSurface
    // mapping above, so the compositor's global-shortcut bind and a `ryoku-shell`
    // spawn drive the identical transition. Names match the compositor binds.
    CustomShortcut {
        name: "barToggle"
        description: I18n.tr("Toggle the Ryoku frame bar on the active monitor")
        onPressed: root.toggleSurface("barToggle")
    }
    CustomShortcut {
        name: "launcher"
        description: I18n.tr("Toggle the app launcher on the active monitor")
        onPressed: ShellState.requestSurfaceActive("launcher", undefined)
    }
    CustomShortcut {
        name: "overview"
        description: I18n.tr("Toggle the workspace overview on the active monitor")
        onPressed: root.toggleSurface("overview")
    }
    // On/off is the persisted key, so the keybind, the Hub switch and the next
    // restart all read the same answer. Only the layer is per-monitor memory.
    CustomShortcut {
        name: "visualizer"
        description: I18n.tr("Cycle the desktop audio visualiser off and on")
        onPressed: root.toggleSurface("visualizer")
    }
    CustomShortcut {
        name: "visualizer-overlay"
        description: I18n.tr("Toggle the audio visualiser overlay over windows")
        onPressed: root.toggleSurface("visualizer-overlay")
    }
    CustomShortcut {
        name: "visualizer-place"
        description: I18n.tr("Grab the audio visualiser's ring or orb and drag it into place")
        onPressed: root.toggleSurface("visualizer-place")
    }
    // Lock keys keep their xkb or firmware behaviour (the binds are
    // non-consuming); these only read the state the key just set.
    CustomShortcut {
        name: "caps-lock"
        description: I18n.tr("Show the Caps Lock state")
        onPressed: LockKeys.request("caps")
    }
    CustomShortcut {
        name: "num-lock"
        description: I18n.tr("Show the Num Lock state")
        onPressed: LockKeys.request("num")
    }
    CustomShortcut {
        name: "scroll-lock"
        description: I18n.tr("Show the Scroll Lock state")
        onPressed: LockKeys.request("scroll")
    }

    // Aiming a look happens in the Stage Editor now (docs/stage.md): the bind,
    // the desktop menu row and the Hub hand-off all enter the edit session on
    // the active monitor, where the look wears its placement grip like every
    // other widget. A hidden spectrum aims nothing, so placing it shows it
    // first. The editor's own Done/Escape leaves the session, so `off` only
    // unwinds a session that is open.
    function placeVisualizer(on) {
        const st = ShellState.forActive();
        if (!st)
            return;
        const mon = (st.modelData && st.modelData.name) ? st.modelData.name : "";
        if (!on) {
            if (StageCfg.StageSession.active)
                StageCfg.StageSession.leave();
            return;
        }
        if (!VizCfg.Config.enabled)
            VizCfg.Config.setEnabled(true);
        StageCfg.StageSession.enterWidgets(mon, "visualizer");
    }

    // --- Root machinery (ported from the reference pill root) --------------

    // Bring the durable services online and prewarm the slow scans so the first
    // open of each surface is instant. Ported from pill/shell.qml 170-194:
    // device restore + ddc prewarm and re-arming the persisted Keep-Awake /
    // Game Mode external inhibitors.
    Component.onCompleted: {
        Quickshell.watchFiles = !Quickshell.shellDir.startsWith(
            (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/quickshell/");
        Lithic.translator = s => I18n.tr(s);
        Devices.restore();
        BluetoothPower.publishPlayback();
        root.syncCaffeine(Flags.keepAwake ? "start" : "stop");
        if (Flags.gameMode)
            root.syncGameMode("start");
        Devices.probeDisplays();
    }

    // Keep-Awake's durable inhibitor lives outside the shell so it survives a
    // reload/restart: ryoku-cmd-caffeine runs systemd-inhibit independent of our
    // lifetime, while the Wayland IdleInhibitor below only gives compositor-level
    // effect. Every surface toggle just flips Flags.keepAwake. (pill 246-257)
    function syncCaffeine(action) {
        Quickshell.execDetached(["ryoku-cmd-caffeine", action]);
    }
    Connections {
        target: Flags
        function onKeepAwakeChanged() {
            root.syncCaffeine(Flags.keepAwake ? "start" : "stop");
        }
    }

    BusIpcHandler {
        target: "keep-awake"
        function toggle(): void { Toggles.toggleCaffeine(); }
    }

    // `ryoku-shell ipc call dnd set on|off`, for voice and agents
    BusIpcHandler {
        target: "dnd"
        function set(state: string): void { Flags.dnd = state === "on"; }
    }

    // Game mode's compositor and WiFi tuning lives outside the shell, same shape
    // as Keep-Awake: ryoku-cmd-game-mode (on PATH) drives it so the tuning
    // survives a reload. The deck toggle just flips Flags.gameMode. It is
    // compositor tuning though (Hyprland live config eval), so it only fires
    // where the window manager can run it -- the deck tile and the launcher
    // action hide it there, and this stands down to match instead of running a
    // script that would no-op.
    function syncGameMode(action) {
        if (Wm.caps.liveConfigEval !== true)
            return;
        Quickshell.execDetached(["ryoku-cmd-game-mode", action]);
    }
    Connections {
        target: Flags
        function onGameModeChanged() {
            root.syncGameMode(Flags.gameMode ? "start" : "stop");
        }
    }

    // Do-not-disturb: the notification server suppresses popups while the flag is
    // set, except a critical one outside Game Mode (the deck toggle owns the
    // flag). (pill 196-200)
    Binding {
        target: Notifs
        property: "dnd"
        value: Flags.dnd
    }
    Binding {
        target: Notifs
        property: "gameMode"
        value: Flags.gameMode
    }

    // Hosted desktop widgets that show the wallpaper (a photo widget with no
    // photo picked) read a still of it from the stage config: the daemon's
    // active picture, or a clip's live poster frame.
    Binding {
        target: StageIsland.Config
        property: "hostWallpaperStill"
        value: Session.wallIsVideo ? Session.livePoster : Session.wallpaper
    }

    // Compositor-level idle inhibitor, created only while Keep-Awake is on. It
    // dies with the shell; the external caffeine bridge above keeps the durable
    // one. (pill 202-214)
    LazyLoader {
        active: Flags.keepAwake
        PanelWindow {
            id: inhibitWin
            visible: true
            implicitWidth: 1
            implicitHeight: 1
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Background
            WlrLayershell.namespace: "ryoku-frame-inhibit"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            anchors { top: true; left: true }
            IdleInhibitor { window: inhibitWin; enabled: true }
        }
    }

    // keyboard-return bounce. The frame overlay never unmaps, and dropping an
    // Exclusive grab on a mapped layer strands the keyboard (the window looks
    // active but cannot type). This 1x1 helper takes the grab and unmaps, which
    // makes Hyprland hand the keyboard back. A per-monitor FrameSurfaceLifecycle
    // pulses it through ShellState.focusRestoreRequested when a keyboard surface
    // is dismissed, since the lifecycle is per-monitor but this window is single.
    // (pill 216-237, 304-308)
    property bool kbBounce: false
    Timer {
        id: kbBounceTimer
        interval: 90
        onTriggered: root.kbBounce = false
    }
    LazyLoader {
        active: root.kbBounce
        PanelWindow {
            visible: true
            implicitWidth: 1
            implicitHeight: 1
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-frame-kbfocus"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive
            anchors { top: true; left: true }
        }
    }
    Connections {
        target: ShellState
        function onFocusRestoreRequested() {
            root.kbBounce = true;
            kbBounceTimer.restart();
        }
    }

    // the self-view is a recording companion: when the last capture stops, clear
    // it so it does not linger. (pill 872-878)
    Connections {
        target: Recorder
        function onAnyActiveChanged() {
            if (!Recorder.anyActive)
                Camera.active = false;
        }
    }

    // The polkit agent streams its prompt on a topic rather than pushing a
    // surface, so a style that hosts surfaces on the bus gets the island raised
    // and dropped from the state itself. Any other style that does not draw its
    // own prompt gets PolkitPrompt above. (pill 321-329)
    Connections {
        target: Polkit
        function onActiveChanged() {
            if (Polkit.active && ShellState.surfaceHosts > 0 && !Polkit.foreign)
                ShellState.requestSurface("polkit", "", undefined);
            else
                ShellState.closeSurface("polkit", "");
        }
        // Another shell's own window knows no last card and would show a field
        // that takes no answer, so there the request ends as it always did.
        function onRefusedChanged() {
            if (Polkit.refused && Polkit.foreign)
                Polkit.cancel();
        }
    }

    // Daemon-facing surface channel. Target "shell" avoids the live pill's
    // "pill" target; each call maps onto the ShellState surface bus. The daemon
    // reaches it over its bus connection, `qs ipc` still works for scripts.
    BusIpcHandler {
        target: "shell"
        // An empty monitor means "wherever focus is": the daemon sends "" when
        // its focused-output cache is cold.
        function openSurface(mon: string, id: string): void {
            // these keys are Ryoku's under every style, so they skip the bus styles listen on, same as the Hyprland shortcuts
            if (id === "gamebar") {
                if (Config.gamebar.enabled)
                    GameBarStore.toggleBar(mon);
                return;
            }
            if (id === "launcher" || id === "clipboard" || id === "settings") {
                root.toggleSurface(id);
                return;
            }
            // quicksettings is the left sidebar's key; its host listens for "sidebar-left", as toggleSurface routes it
            const surface = id === "quicksettings" ? "sidebar-left" : id;
            if (mon && mon.length > 0)
                ShellState.requestSurface(surface, mon, undefined);
            else
                ShellState.requestSurfaceActive(surface, undefined);
        }
        function closeSurface(mon: string, id: string): void { ShellState.closeSurface(id === "quicksettings" ? "sidebar-left" : id, mon); }
        function keyringPrompt(payload: string): void {
            Keyring.apply(payload);
            ShellState.keyringPromptChanged(Keyring.promptId);
            ShellState.requestSurface("keyring", Keyring.mon !== "" ? Keyring.mon
                : (ShellState.screens.length > 0 ? ShellState.screens[0].name : ""),
                { promptId: Keyring.promptId });
        }
        function keyringHide(): void {
            Keyring.clear();
            ShellState.closeSurface("keyring", "");
        }
        // The updater's consent card: the daemon owns the question and the
        // answer, this only shows the pushed card and hides it once settled.
        function updatePrompt(payload: string): void { UpdatePrompt.apply(payload); }
        function hideUpdatePrompt(): void { UpdatePrompt.clear(); }
        function closeAllMenus(mon: string): void { ShellState.closeSurface("", mon); }
        // the file watches can miss the rename, so re-read on the daemon's push
        function reloadPalette(): void {
            Tokens.reloadPalette();
            Scheme.reload();
            Lithic.reload();
        }
    }

    // The Hub's "Place on the desktop" button lands here: a slider cannot let a
    // user drop a ring where they want it, so the shell hands them the shape.
    BusIpcHandler {
        target: "visualizer"
        function place(): string {
            const st = ShellState.forActive();
            if (!st)
                return "No active display is available";
            root.placeVisualizer(true);
            return "ok";
        }
        function done(): string {
            const st = ShellState.forActive();
            if (!st)
                return "No active display is available";
            root.placeVisualizer(false);
            return "ok";
        }
        function setEnabled(value: bool): string { VizCfg.Config.setEnabled(value); return "ok"; }
        function cycleStyle(direction: int): string {
            if (direction !== -1 && direction !== 1)
                return "Style direction must be -1 or 1";
            VizCfg.Config.cycleStyle(direction);
            return "ok";
        }
        function setFps(value: int): string {
            if ([30, 45, 60].indexOf(value) < 0)
                return "Frame rate must be 30, 45 or 60";
            VizCfg.Config.setFps(value);
            return "ok";
        }
        function setAdaptive(value: bool): string { VizCfg.Config.setAdaptive(value); return "ok"; }
        function setGain(value: real): string {
            if (!isFinite(value) || value < 0.5 || value > 2)
                return "Gain must be between 0.5 and 2";
            VizCfg.Config.setGain(value);
            return "ok";
        }
        function setSmoothing(value: real): string {
            if (!isFinite(value) || value < 0 || value > 1)
                return "Smoothing must be between 0 and 1";
            VizCfg.Config.setSmoothing(value);
            return "ok";
        }
    }

    // Ryoku Settings edits the Stage file through the shell's canonical typed
    // service. The Hub never becomes a second writer for stage.json.
    BusIpcHandler {
        target: "stage-settings"
        function setCutModel(mode: string, id: string): string {
            StageCfg.Config.setCutModel(mode, id);
            return "ok";
        }
        function setCutMatting(mode: string, value: bool): string {
            StageCfg.Config.setCutMatting(mode, value);
            return "ok";
        }
        function setEdge(mode: string, value: real): string {
            StageCfg.Config.setEdge(mode, value);
            return "ok";
        }
        function setShadow(mode: string, value: real): string {
            StageCfg.Config.setShadow(mode, value);
            return "ok";
        }
        function setShadowAngle(mode: string, value: real): string {
            StageCfg.Config.setShadowAngle(mode, value);
            return "ok";
        }
        function resetLook(mode: string): string {
            StageCfg.Config.resetLook(mode);
            return "ok";
        }
        function setMotion(mode: string, key: string, value: string): string {
            let typed = value;
            if (key === "mouse" || key === "music") {
                if (value !== "true" && value !== "false")
                    return "Motion switch must be true or false";
                typed = value === "true";
            } else if (key !== "amount" && key !== "idle") {
                if (value.trim() === "" || !isFinite(Number(value)))
                    return "Motion value must be a number";
                typed = Number(value);
            }
            return StageCfg.Config.setMotion(mode, key, typed) ? "ok" : "Invalid motion setting";
        }
        function resetMotion(mode: string): string {
            StageCfg.Config.resetMotion(mode);
            return "ok";
        }
        function applyPreset(name: string): string {
            StageCfg.Config.applyPreset(name);
            return "ok";
        }
        function setSpatialModel(id: string): string {
            StageCfg.Config.setSpatialModel(id);
            return "ok";
        }
        function setDepthBackdrop(value: bool): string {
            StageCfg.Config.setDepthBackdrop(value);
            return "ok";
        }
        function setVisualizerFront(mode: string, value: bool): string {
            StageCfg.Config.setFront(mode, "visualizer", value);
            return "ok";
        }
    }

    // Enter or leave the desktop-widget editor without the right-click menu, so
    // a keybind or the daemon can open it. niri has no global-shortcut protocol,
    // so every shell surface is driven this way; the editor is no exception.
    BusIpcHandler {
        id: desktopIpc
        target: "desktop"
        function editWidgets(mon: string): void {
            desktopIpc.editSection("widgets", mon);
        }
        // Open the Stage Editor straight on one catalogue (widgets, wallpaper,
        // style, visualizer, depth): the Hub's hand-offs and keybinds land on
        // the editor they mean. Already open, it switches catalogue in place.
        function editSection(section: string, mon: string): void {
            var m = mon;
            if (!m || m.length === 0) {
                const st = ShellState.forActive();
                m = (st && st.modelData) ? st.modelData.name : "";
            }
            // The editor targets one monitor by exact name; a cold focused-output
            // cache (niri via a keybind before a window is focused) yields "",
            // which matches no desktop, so fall back to the first output.
            if (!m || m.length === 0)
                m = ShellState.screens.length > 0 ? ShellState.screens[0].name : "";
            if (StageCfg.StageSession.onMonitor(m))
                StageCfg.StageSession.openSection(section);
            else
                StageCfg.StageSession.enterWidgets(m, section);
        }
        function editDone(): void { StageCfg.StageSession.leave(); }
        // Open a widget's right-click menu on a monitor (empty = focused).
        function menu(widget: string, mon: string): void {
            var m = mon;
            if (!m || m.length === 0) {
                const st = ShellState.forActive();
                m = (st && st.modelData) ? st.modelData.name : "";
            }
            ShellState.requestWidgetMenu(m, widget);
        }
        // Open a widget's inspector (Customize sheet) on a monitor (empty =
        // focused), the off-surface twin of the right-click Customize row.
        function customize(widget: string, mon: string): void {
            var m = mon;
            if (!m || m.length === 0) {
                const st = ShellState.forActive();
                m = (st && st.modelData) ? st.modelData.name : "";
            }
            ShellState.requestWidgetCustomize(m, widget);
        }
    }

    BusIpcHandler {
        target: "keypresses"
        readonly property bool active: Keypresses.active
        readonly property string status: Keypresses.backendStatus
        readonly property string lastEvent: Keypresses.lastEventSignature
        readonly property string theme: Keypresses.theme
        readonly property string mode: Keypresses.mode
        readonly property real revision: Keypresses.previewRevision
        function activate(theme: string, mode: string, revision: string): void {
            Keypresses.activatePreview(theme, mode, revision);
        }
        function deactivate(revision: string): void {
            Keypresses.deactivatePreview(revision);
        }
        function toggle(): void { Keypresses.toggle(); }
    }
    BusIpcHandler {
        target: "camera"
        readonly property bool active: Camera.active
        function toggle(): void { Camera.toggle(); }
    }
    // Surface global shortcuts dispatch through the mapping above so compositor
    // global shortcuts and the `ryoku-shell <id>` fallback behave identically.
    CustomShortcut {
        name: "quicksettings"
        description: I18n.tr("Open the left sidebar on the active monitor")
        onPressed: root.toggleSurface("quicksettings")
    }
    CustomShortcut {
        name: "wallpaper-menu"
        description: I18n.tr("Open the wallpaper and theme menu on the active monitor")
        onPressed: root.toggleSurface("wallpaper-menu")
    }
    CustomShortcut {
        name: "clipboard"
        description: I18n.tr("Open the clipboard history on the active monitor")
        onPressed: ShellState.requestSurfaceActive("clipboard", undefined)
    }
    CustomShortcut {
        name: "gamebar"
        description: I18n.tr("Toggle the Game Bar on the active monitor")
        onPressed: root.toggleSurface("gamebar")
    }
    CustomShortcut {
        name: "ask"
        description: I18n.tr("Open the search and downloads bar")
        onPressed: root.toggleSurface("ask")
    }

    Binding {
        target: Lithic
        property: "reduceMotion"
        value: Motion.reduce
    }

    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryoku/shell.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryoku/theme.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryoku/matugen.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }
    FileView {
        path: (Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")) + "/ryoku/colors.json"
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }

    Connections {
        target: ShellSettings
        function onChanged() {
            if (ShellSettings.touches("theme", ShellSettings.lastPaths)
                    || ShellSettings.touches("themePalette", ShellSettings.lastPaths))
                Lithic.reload();
        }
    }

}
