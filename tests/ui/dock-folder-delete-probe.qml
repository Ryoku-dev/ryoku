import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import stage
import stage.modules.common as Common
import stage.modules.ii.background.shortcuts as SC
import "modules/desktop" as DesktopMod
import "modules/dock" as DockMod

// #1164 (dock half): creating then deleting a desktop folder opens and closes the
// rename dialog, which lifts the desktop's whole wallpaper surface to the Top
// layer and back to Bottom. A layer change re-maps a surface to the TOP of its
// layer (Hyprland LayerSurface.cpp onCommit does emplace_back into the new
// layer's list, and surfaces render in list order), so the desktop lands above
// the dock and its opaque wallpaper hides the dock even though it is enabled.
//
// Each surface's layer is observed on its OWN change, polled every tick, not
// noted in a fixed desktop-then-dock order. When both surfaces change layer in
// the SAME tick the compositor is free to commit them in either order, so the
// model tries the order that hurts the dock (dock first, desktop re-maps after
// it). A fix that drops the dock in the same tick as the desktop cannot survive
// that order; a fix that delays the dock's drop into a later tick separates the
// two commits and survives any intra-tick order. Runs under a private nested
// weston (see the .sh).
ShellRoot {
    id: root
    property var screen: null
    property string screenName: ""
    property var desktop: null
    property var dockHost: null
    property string folderId: ""
    property int phase: 0
    property bool seeded: false
    // One list per layer, as the compositor keeps them; a layer change moves the
    // surface to the END of the new layer's list. Render order: 0,1,2,3.
    property var lists: ({ "0": [], "1": [], "2": [], "3": [] })
    property var lastLayer: ({})
    function noteLayer(id, layer) {
        const key = String(layer);
        if (root.lastLayer[id] === key) return;
        const prev = root.lastLayer[id];
        const next = {};
        for (const k in root.lists) next[k] = root.lists[k].slice();
        if (prev !== undefined) {
            const i = next[prev].indexOf(id);
            if (i >= 0) next[prev].splice(i, 1);
        }
        next[key].push(id);           // emplace_back
        root.lists = next;
        root.lastLayer = Object.assign({}, root.lastLayer, { [id]: key });
    }
    // The dock is hidden when the desktop draws above it: a higher layer, or the
    // same layer but later in the list.
    function dockAboveDesktop() {
        const dl = parseInt(root.lastLayer["desktop"] ?? "1");
        const kl = parseInt(root.lastLayer["dock"] ?? "1");
        if (kl > dl) return true;
        if (kl < dl) return false;
        const b = root.lists[String(dl)];
        return b.indexOf("dock") > b.indexOf("desktop");
    }
    function fail(msg) { console.log("DOCK-FOLDER-DELETE-PROBE-FAIL " + msg); Qt.quit(); }

    Component { id: desktopComp; DesktopMod.Desktop { active: true } }
    Component { id: dockComp; DockMod.UniversalDockHost {} }

    Timer {
        interval: 120; running: true; repeat: true
        property int ticks: 0
        onTriggered: {
            ticks++;
            if (ticks > 250) return fail("timeout at phase " + root.phase);
            if (!root.screen) {
                if (Quickshell.screens.length === 0) return;
                root.screen = Quickshell.screens[0];
                root.screenName = root.screen.name;
                root.desktop = desktopComp.createObject(root, { screen: root.screen });
                root.dockHost = dockComp.createObject(root, { screen: root.screen, surfaceVisible: true });
                return;
            }
            const desk = root.desktop, host = root.dockHost;
            if (!desk || !host) return;
            const surf = host.item;
            // Each surface's own layer. The desktop window's layer is driven by
            // layerLifted (Top while lifted, Bottom otherwise); the dock's is its
            // WlrLayershell.layer. WlrLayer: Bottom=1, Top=2, Overlay=3.
            const deskLayer = desk.layerLifted ? 2 : 1;
            const dockLayer = surf ? surf.WlrLayershell.layer : undefined;
            const deskChanged = root.lastLayer["desktop"] !== String(deskLayer);
            const dockChanged = surf && root.lastLayer["dock"] !== String(dockLayer);
            if (root.seeded) {
                // Both changed this tick: the compositor may commit dock first,
                // letting the desktop re-map above it. Try that worst order.
                if (deskChanged && dockChanged) {
                    noteLayer("dock", dockLayer);
                    noteLayer("desktop", deskLayer);
                } else {
                    if (dockChanged) noteLayer("dock", dockLayer);
                    if (deskChanged) noteLayer("desktop", deskLayer);
                }
            }
            switch (root.phase) {
            case 0:
                if (!surf || !Common.Persistent.ready) return;
                if (!Dock.cfg("enabled", false)) return fail("dock not enabled");
                if (desk.layerLifted) return;
                if (!root.seeded) {
                    // Rest order is a setup fact, not the race: dock above desktop.
                    noteLayer("desktop", deskLayer);
                    noteLayer("dock", dockLayer);
                    root.seeded = true;
                }
                if (!dockAboveDesktop()) return fail("dock must start above the desktop");
                desk.newDesktopFolder(200, 200);
                root.phase = 1;
                break;
            case 1: {
                const folder = SC.DesktopShortcuts.itemsFor(root.screenName).find(it => it.type === "group");
                if (!folder) return;
                root.folderId = folder.id;
                if (desk.layerLifted) root.phase = 2;
                break;
            }
            case 2:
                if (!dockAboveDesktop()) return fail("dock covered while the rename dialog is open");
                SC.DesktopShortcuts.remove(root.screenName, root.folderId);
                root.phase = 3;
                break;
            case 3:
                if (desk.layerLifted) return;   // wait for the desktop to drop
                root.phase = 4;
                break;
            case 4:
                // Wait for the dock to drop back to its resting layer too, then
                // require it to still be above the desktop.
                if (dockLayer !== 1) return;
                if (!dockAboveDesktop())
                    return fail("dock covered after deleting the folder (desktop re-mapped above it)");
                console.log("DOCK-FOLDER-DELETE-PROBE-PASS");
                Qt.quit();
                break;
            }
        }
    }
}
