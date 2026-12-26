import QtQuick
import QtQuick.Controls
import Quickshell
import Lithic
import Probe
import shell.services
import Ryoku.Ui.Singletons
import "style-faults.js" as Faults
import "modules/sidebar"
import "modules/kit" as Kit
import "modules/gamebar"
import "modules/power"
import "modules/polkit"
import "modules/confirm"
import "modules/ask"
import "modules/clipboard"
import "modules/dictation"
import "modules/osd"
import "modules/notifications"
import "modules/desktop"
import "modules/stage"
import "modules/stage/Singletons"
import "ryoshot" as Shot
import "modules/dock" as Docks
import "modules/launcher" as Launchers
import "modules/overview" as Overviews
import "subshells/orpheus/qml" as Orpheus
import "subshells/orpheus/qml/settings" as OrpheusSettings
import "subshells/kairos/qml" as Kairos
import "subshells/kairos/qml/settings" as KairosSettings

// Opens the shell's own surfaces one after another in the style the environment names and
// reports words that overlap, spill or leave their shape.
ShellRoot {
    id: probe

    readonly property var screen: Quickshell.screens[0]
    readonly property string wallpaper: Quickshell.env("HOME") + "/Pictures/Screenshots/david-hand.jpg"
    readonly property string pictures: Quickshell.env("SHELL_STYLE_PICTURES") || ""
    readonly property var only: (Quickshell.env("SHELL_STYLE_ONLY") || "").split(",").filter(name => name !== "")
    property int at: -1
    property int found: 0
    readonly property var note: ({ id: 1, appName: "Ryofiles", summary: "Copy finished",
        body: "42 pictures are in Backup.",
        urgency: 1, actions: [{ identifier: "open", text: "Open folder" }, { identifier: "undo", text: "Undo" }] })

    component Kitted: Kit.Kit { screen: probe.screen; active: true; requestSerial: 1 }
    component Level: ProbeWindow {
        id: level
        property string kind: "volume"
        property string words: ""
        property string icon: "audio-volume-high"
        property real level: 0.62
        implicitWidth: 480
        implicitHeight: 300
        OsdLook { anchors.centerIn: parent; kind: level.kind; shown: true; value: level.level
            iconName: level.icon; label: level.words }
    }

    Component { id: sidebar; Sidebar { screen: probe.screen; active: true } }
    Component { id: kitDownloads; Kitted { requestSection: "downloads" } }
    Component { id: kitBots; Kitted { requestSection: "bots" } }
    Component { id: kitKeys; Kitted { requestSection: "keys" } }
    Component { id: kitCommands; Kitted { requestSection: "commands" } }
    Component { id: kitPhone; Kitted { requestSection: "phone" } }
    Component { id: kitDevtools; Kitted { requestSection: "devtools" } }
    Component { id: kitTyping; Kitted { requestSection: "typing" } }
    Component { id: gamebar; GameBar { modelData: probe.screen } }
    Component { id: power; PowerMenu { Component.onCompleted: show("") } }
    Component { id: polkit; PolkitPrompt {} }
    Component { id: confirm; RyokuConfirmationDialog { modelData: probe.screen; action: "shutdown"
        message: ShellState.sessionCopy.shutdown.message; positiveLabel: ShellState.sessionCopy.shutdown.positive } }
    Component { id: ask; AskBar { screen: probe.screen; active: true } }
    Component { id: web; AskBar { screen: probe.screen; active: true; mode: "web" } }
    Component { id: clipboard; ClipboardPanel { screen: probe.screen; active: true } }
    Component { id: dictation; DictationSurface {} }
    Component { id: wakeMark; WakeMark {} }
    Component { id: voiceNumbers; VoiceMarks { marks: ({ output: "", marks: [
        { n: 1, x: 40, y: 40, w: 120, h: 40 }, { n: 12, x: 180, y: 40, w: 160, h: 40 }, { n: 104, x: 40, y: 120, w: 24, h: 24 }] }) } }
    Component { id: voiceGrid; VoiceMarks { marks: ({ output: "", grid: true, marks: [1, 2, 3, 4, 5, 6, 7, 8, 9].map(n => (
        { n: n, x: ((n - 1) % 3) * 480, y: Math.floor((n - 1) / 3) * 300, w: 480, h: 300 })) }) } }
    Component { id: agentWorking; AgentPresence { Component.onCompleted: {
        setStatus({ state: "working", title: "Post about Ryoni on X", detail: "Typing the post" });
        cursor({ output: "", x: 300, y: 200, action: "click", label: "Click" }); } } }
    Component { id: agentPaused; AgentPresence { Component.onCompleted: setStatus({ state: "paused",
        title: "Check my YouTube Studio and make a spreadsheet of the best videos with new ideas",
        detail: "Paused. Say keep going, or tell me what to change." }) } }
    Component { id: osdVolume; Level {} }
    Component { id: osdLayout; Level { kind: "keyboard"; words: "English (US, international)"; icon: "input-keyboard" } }
    Component {
        id: notes
        ProbeWindow {
            implicitWidth: 520
            implicitHeight: 700
            Column {
                anchors.centerIn: parent
                spacing: 24
                Repeater {
                    model: 3
                    NotificationLook {
                        required property int index
                        width: 380
                        height: targetImplicitHeight
                        notif: index === 1 ? Object.assign({}, probe.note, { actions: [], summary: "Battery low", body: "", urgency: 2 }) : probe.note
                        compact: index !== 2
                        timeText: "now"
                        lifespanMs: 8000
                    }
                }
            }
        }
    }
    Component {
        id: desktopMenu
        ProbeWindow {
            DesktopPopupMenu {
                id: menu
                Component.onCompleted: menu.openAt([
                    { label: "Edit desktop", glyph: "dashboard_customize", shortcut: "Super+Shift+D" }, { divider: true },
                    { label: "New folder", glyph: "create_new_folder" },
                    { label: "Sort icons", glyph: "sort", shortcut: "›", sub: [{ label: "Name", checked: true }] },
                    { label: "Show desktop icons", glyph: "visibility", checked: true },
                    { label: "Remove from desktop", glyph: "remove_circle_outline", danger: true }], 200, 120)
            }
        }
    }
    Component { id: inspector; ProbeWindow { WidgetInspector { anchors.fill: parent; Component.onCompleted: openFor("clock", null) } } }
    Component { id: inspectorMusic; ProbeWindow { WidgetInspector { anchors.fill: parent; Component.onCompleted: openFor("music", null) } } }

    Component {
        id: shot
        ProbeWindow {
            id: shotWindow
            property string menu: ""
            Shot.CaptureBar {
                anchors.fill: parent
                active: true
                menu: shotWindow.menu
                actions: [{ id: "shot", icon: "camera", label: "Shot" }, { id: "record", icon: "video", label: "Record", short: "Rec" }]
            }
            Shot.SettingsPanel { open: shotWindow.menu === ""; anchorRect: Qt.rect(620, 160, 200, 40); preferAbove: false; defaultChord: "Print" }
        }
    }
    Component {
        id: shotTools
        ProbeWindow {
            Shot.Toolbar { sel: ({ x: 300, y: 600, w: 700, h: 200 }); hasFill: true; canUndo: true
                tools: ["select", "rect", "ellipse", "arrow", "pen", "text", "blur"].map(name => ({ id: name, icon: name, label: name, key: "x" })) }
        }
    }
    Component {
        id: shotKeys
        ProbeWindow {
            Shot.ShortcutSheet { anchors.fill: parent; open: true; tools: [{ id: "rect", icon: "rect", label: "Rectangle", key: "r" }, { id: "pen", icon: "pen", label: "Pen", key: "p" }] }
        }
    }
    Component { id: barOrpheus; Orpheus.Scene { modelData: probe.screen } }
    Component { id: orpheusSettings; OrpheusSettings.SettingsWindow { targetScreen: probe.screen; open: true } }
    Component { id: orpheusModules; OrpheusSettings.SettingsWindow { targetScreen: probe.screen; page: "modules"; open: true } }
    Component { id: kairosSettings; KairosSettings.SettingsWindow { targetScreen: probe.screen; open: true } }
    Component { id: barKairos; Kairos.Scene { modelData: probe.screen } }
    Component { id: dock; Docks.DockSurface { screen: probe.screen } }
    Component { id: launcher; Launchers.Launcher { screen: probe.screen; active: true } }
    Component { id: overview; ProbeWindow { Overviews.Overview { anchors.fill: parent; screenName: probe.screen.name; active: true; dataReady: true } } }
    component Edited: StageEditorHost {
        property string section: "widgets"
        readonly property alias scene: provider.scene
        Component.onCompleted: {
            StageBackend.apply({});
            StageSession.enterWidgets(probe.screen.name, section);
        }
        StageWidgetProvider {
            id: provider
            monitor: probe.screen.name
            wallpaperPath: probe.wallpaper
            slotFor: () => null
            rows: [{ id: "clock", label: "Clock", icon: "schedule", enabled: true, group: "" },
                { id: "weather", label: "Weather", icon: "partly_cloudy_day", enabled: false, group: "" }]
        }
    }
    Component { id: editWidgets; Edited {} }
    Component { id: editWallpaper; Edited { section: "wallpaper" } }
    Component { id: editStyle; Edited { section: "style" } }
    Component { id: editVisualizer; Edited { section: "visualizer" } }
    Component { id: editDepth; Edited { section: "depth" } }
    Component { id: editDock; Edited { section: "dock/appearance" } }
    Component { id: editDockSettings; Edited { section: "dock/settings" } }
    Component { id: editIcons; Edited { section: "widgets/desktopIcons" } }
    Component { id: editWidget; Edited { section: "widget"; Component.onCompleted: StageSession.inspecting = "clock" } }

    readonly property var surfaces: [
        { name: "sidebar", component: sidebar },
        { name: "sidebar-drawers", component: sidebar, act: root => { probe.each(root, /^ControlsLevels/, it => { it.volumeOpen = true; it.brightnessOpen = true; }); } },
        { name: "sidebar-settings", component: sidebar, act: root => probe.each(root, /^ControlsSettingsPopup/, it => it.open()) },
        { name: "sidebar-wifi", component: sidebar, act: () => SidebarState.selectTab(probe.screen, "wifi") },
        { name: "sidebar-bluetooth", component: sidebar, act: () => SidebarState.selectTab(probe.screen, "bluetooth") },
        { name: "kit-downloads", component: kitDownloads }, { name: "kit-bots", component: kitBots },
        { name: "kit-keys", component: kitKeys }, { name: "kit-commands", component: kitCommands },
        { name: "kit-phone", component: kitPhone }, { name: "kit-devtools", component: kitDevtools },
        { name: "kit-typing", component: kitTyping },
        { name: "gamebar", component: gamebar },
        { name: "gamebar-more", component: gamebar, act: () => GameBarStore.opened = ["tasks", "audio", "performance", "tactical", "session"] },
        { name: "power", component: power },
        { name: "polkit", component: polkit }, { name: "confirm", component: confirm },
        { name: "ask", component: ask }, { name: "ask-web", component: web },
        { name: "clipboard", component: clipboard }, { name: "dictation", component: dictation },
        { name: "dictation-working", component: dictation, act: () => Dictation.frame = { state: "idle", action: "control", working: true,
            text: "find the biggest files in my downloads folder and tell me what they are" } },
        { name: "dictation-reply", component: dictation, act: () => Dictation.frame = { state: "idle", action: "control", replyOk: true,
            reply: "Your Downloads folder holds 41 GB. The biggest files are two Fedora disk images and a 9 GB screen recording from Tuesday." } },
        { name: "dictation-follow-up", component: dictation, act: () => Dictation.frame = { state: "recording", action: "control",
            level: 0.2, replyOk: true, reply: "Volume is at 60 percent." } },
        { name: "dictation-caret", component: dictation, act: () => Dictation.frame = { state: "recording",
            model: "whisper/large-v3-turbo", level: 0.2, caret: { output: Quickshell.screens[0].name, x: 400, y: 300, h: 30 } } },
        { name: "wake-mark", component: wakeMark, least: 1,
            prepare: () => Dictation.frame = { state: "recording", action: "wake", wake: "computer" } },
        { name: "voice-numbers", component: voiceNumbers }, { name: "voice-grid", component: voiceGrid },
        { name: "agent-working", component: agentWorking }, { name: "agent-paused", component: agentPaused },
        { name: "osd-volume", component: osdVolume, least: 1 }, { name: "osd-layout", component: osdLayout, least: 1 },
        { name: "notifications", component: notes }, { name: "desktop-menu", component: desktopMenu },
        { name: "inspector", component: inspector }, { name: "inspector-music", component: inspectorMusic },
        { name: "ryoshot", component: shot }, { name: "ryoshot-menu", component: shot, act: () => Windows.open[0].menu = "more" },
        { name: "ryoshot-keys", component: shotKeys }, { name: "ryoshot-tools", component: shotTools },
        { name: "orpheus", component: barOrpheus }, { name: "kairos", component: barKairos, least: 1 }, { name: "dock", component: dock, least: 0 },
        { name: "launcher", component: launcher }, { name: "overview", component: overview },
        { name: "edit-widgets", component: editWidgets }, { name: "edit-wallpaper", component: editWallpaper },
        { name: "edit-style", component: editStyle }, { name: "edit-visualizer", component: editVisualizer },
        { name: "edit-visualizer-place", component: editVisualizer, act: root => probe.turn(root, /^StageVisualizerPage/, "Place") },
        { name: "edit-visualizer-colour", component: editVisualizer, act: root => probe.turn(root, /^StageVisualizerPage/, "Colour") },
        { name: "edit-visualizer-motion", component: editVisualizer, act: root => probe.turn(root, /^StageVisualizerPage/, "Motion") },
        { name: "edit-visualizer-shape", component: editVisualizer, act: root => probe.turn(root, /^StageVisualizerPage/, "Shape") },
        { name: "orpheus-settings", component: orpheusSettings },
        { name: "orpheus-settings-modules", component: orpheusModules },
        { name: "kairos-settings", component: kairosSettings },
        { name: "edit-depth", component: editDepth, effect: "depth", phase: "fresh" },
        { name: "edit-parallax", component: editDepth, effect: "parallax", phase: "needModel" },
        { name: "edit-spatial", component: editDepth, effect: "spatial", phase: "live" },
        { name: "edit-widget", component: editWidget },
        { name: "edit-dock", component: editDock, page: "EditDockDesignPicker" },
        { name: "edit-dock-settings", component: editDockSettings, page: "EditDockAppearancePage" },
        { name: "edit-icons", component: editIcons }
    ].filter(entry => probe.only.length === 0 || probe.only.indexOf(entry.name) >= 0)

    LazyLoader { id: stage; component: probe.at >= 0 && probe.at < probe.surfaces.length ? probe.surfaces[probe.at].component : null }

    // Feed the real editor a daemon frame after its initial catalogue checks.
    // The probe has no model files, so the same picture stands in for a ready map.
    function poseScene(effect) {
        const live = effect === "spatial";
        const cut = { step: "cut", state: "missing", want: "u2netp", wantMatting: false };
        const map = { step: "depth", state: live ? "ready" : "missing", want: "small" };
        const steps = live ? [map] : effect === "depth" ? [cut] : [cut, { step: "fill", state: "missing" }, map];
        StageBackend.models = [
            { id: cut.want, label: "U2Net Portable", size: "4.6 MB", licence: "Apache-2.0 (mirrored weights)", installed: effect === "depth" },
            { id: "isnet-anime", label: "ISNet Anime", size: "176 MB", licence: "Apache-2.0", installed: false }
        ];
        StageBackend.spatialModels = [
            { id: map.want, label: "Depth Anything V2 Small", size: "99 MB", licence: "Apache-2.0", installed: live }
        ];
        StageBackend.checked = true;
        StageBackend.apply({ current: probe.wallpaper,
            walls: { [probe.wallpaper]: { effect, steps, depth: live ? probe.wallpaper : "" } } });
    }

    function drawnPart(item, name) {
        if (!item.visible || item.opacity < 0.05)
            return false;
        if (String(item).startsWith(name))
            return true;
        return Array.from(item.children).some(child => probe.drawnPart(child, name));
    }

    function turn(root, name, tab) {
        each(root, name, page => page.tab = tab);
    }
    function each(root, name, act) {
        const seen = [];
        function visit(it) {
            if (!it || seen.indexOf(it) >= 0)
                return;
            seen.push(it);
            if (name.test(String(it)))
                act(it);
            const inside = it.data !== undefined ? it.data : it.children;
            for (let i = 0; inside && i < inside.length; i++)
                visit(inside[i]);
        }
        visit(root);
    }

    function fill() {
        Network.apply({ wifi: { present: true, enabled: true, connectivity: "Connected", ssid: "Kitsune House", strength: 82 },
            connection: { kind: "wifi", connectivity: "full", online: true },
            accessPoints: [
                { ssid: "Kitsune House", bssid: "a", strength: 82, band: "5", security: "WPA2", active: true, saved: true },
                { ssid: "Neighbour's network", bssid: "b", strength: 64, band: "2.4", security: "WPA2" },
                { ssid: "Cafe", bssid: "c", strength: 30, band: "2.4", security: "" }] });
        PowerProfiles.apply({ active_profile: "balanced", profiles: ["power-saver", "balanced", "performance"] });
        Devices.backlightPct = 70;
        Devices.displaysProbed = true;
        Devices.ddcMonitors = [{ bus: "1", label: "HDMI-A-1" }, { bus: "2", label: "DP-1" }, { bus: "3", label: "DP-2" }];
        const now = Date.now() / 1000;
        Clipboard.entries = [
            { id: "1", kind: "text", mime: "text/plain", preview: "A short note to keep", size: 20, time: now - 60, starred: true },
            { id: "2", kind: "text", mime: "text/plain", preview: "https://github.com/ryoku-dev/ryoku/pull/12", size: 44, time: now - 600 },
            { id: "3", kind: "text", mime: "text/plain", preview: "#ff8800", size: 7, time: now - 4000 },
            { id: "4", kind: "text", mime: "text/plain", preview: "#!/bin/bash\nset -euo pipefail\necho one two three", size: 48, time: now - 90000 }];
        Wm._wsResidue = [{ id: 1, index: 1, name: "1", active: true, windows: 1, output: probe.screen.name }, { id: 2, index: 2, name: "2", windows: 1, output: probe.screen.name }];
        Polkit.active = true;
        Polkit.message = "Authentication is required to install software packages on this computer";
        Polkit.prompt = "Password:";
        Dictation.frame = { state: "recording", model: "whisper/large-v3-turbo", level: 0.2 };
        Dictation.levels = [0.1, 0.3, 0.6, 0.9, 0.5, 0.3, 0.7, 0.2, 0.4, 0.6, 0.8, 0.3];
    }

    Component.onCompleted: {
        // the running shell hands the Lithic library the reader's language (ShellBody)
        Lithic.translator = s => I18n.tr(s);
        Lithic.reduceMotion = true;
        begin.start();
    }
    Timer { id: begin; interval: 1200; onTriggered: { probe.fill(); probe.next(); } }

    function next() {
        stage.active = false;
        probe.at++;
        if (probe.at >= probe.surfaces.length) {
            console.log("STYLE-FAULTS-DONE " + Lithic.design + " " + probe.surfaces.length + " surfaces " + probe.found + " faults");
            Qt.quit();
            return;
        }
        console.log("STYLE-SURFACE " + probe.surfaces[probe.at].name);
        SidebarState.selectTab(probe.screen, "controls");
        // a surface sized by its words needs them before its window opens
        if (probe.surfaces[probe.at].prepare)
            probe.surfaces[probe.at].prepare();
        stage.active = true;
        opened.start();
    }

    Timer {
        id: opened
        interval: 900
        onTriggered: {
            const entry = probe.surfaces[probe.at];
            if (entry.effect)
                probe.poseScene(entry.effect);
            const act = entry.act;
            if (act)
                Windows.open.forEach(window => act(window.page));
            settle.start();
        }
    }

    Timer {
        id: settle
        interval: 800
        onTriggered: {
            const entry = probe.surfaces[probe.at];
            const fault = words => { probe.found++; console.log("STYLE-FAULT " + [Lithic.design, entry.name].concat(words).join(" | ")); };
            // A toolbar alone has enough words to pass the ordinary minimum.
            const parts = entry.effect ? ["StageEffectStrip", "StageSceneStatus",
                entry.effect === "spatial" ? "StageCameraTab" : "StageModelPicker"]
                : entry.page ? ["EditDockStrip", entry.page] : [];
            for (const part of parts)
                if (!Windows.open.some(window => window.visible && probe.drawnPart(window.page, part)))
                    fault(["missing", part]);
            if (entry.effect) {
                const scene = stage.item.scene;
                if (scene.mode !== entry.effect || scene.phase !== entry.phase
                        || (entry.effect === "parallax" && scene.missing.length !== 2))
                    fault(["unexpected scene", scene.mode, scene.phase, scene.missing.length + " downloads"]);
            }
            let texts = 0, shots = 1, drawn = 0;
            Windows.open.filter(window => window.visible).forEach(window => {
                const over = window.page.Overlay.overlay;
                let words = 0;
                [window.page].concat(over && over.visible ? [over] : []).forEach(root => {
                    const report = Faults.faults(root);
                    words += report.texts;
                    if (Quickshell.env("STYLE_LANG") === "pseudo")
                        Faults.untranslated(root).forEach(left => console.log("STYLE-UNTRANSLATED | " + entry.name + " | " + left));
                    report.faults.forEach(each => fault([each.kind, each.words, each.at.join(","), each.where]));
                });
                texts += words;
                if (!probe.pictures || (words === 0 && entry.least !== 0))
                    return;
                shots++;
                window.posing = true;
                const file = probe.pictures + "/" + entry.name + (drawn++ || "") + ".png";
                window.view.grabToImage(shot => {
                    shot.saveToFile(file);
                    if (--shots === 0) probe.next();
                });
            });
            if (texts < (entry.least ?? 2))
                fault(["drew almost nothing", texts + " words"]);
            if (--shots === 0)
                Qt.callLater(probe.next);
        }
    }
}
