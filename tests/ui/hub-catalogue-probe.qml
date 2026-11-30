import QtQuick
import QtQuick.Controls as C
import Quickshell
import "components/shells" as Shells
import "Singletons" as HubState

ShellRoot {
    id: root
    property int phase: 0
    property int attempts: 0
    readonly property var fullSceneSettings: ({id: "paper", settings: {ipc: "paper", call: "settings", requiresSubshell: true}})
    Shells.ComponentCatalog { id: choices; kind: "dock" }
    Shells.ShellCatalog { id: rawCatalogue }
    FloatingWindow {
        id: window
        implicitWidth: 1180
        implicitHeight: 760
        Column {
            id: stage
            anchors.fill: parent
            readonly property Item windowOverlay: C.Overlay.overlay
            Shells.ShellGallery { id: gallery; width: parent.width; catalog: choices }
            Shells.ScreenshotGallery {
                id: pictures
                width: 600
                images: choices.card("subshells/paper/paper-dock")?.screenshots || []
                title: "Paper Dock"
                showCover: false
                onEnlarge: index => viewer.view(index)
            }
            Shells.PictureDialog {
                id: viewer
                parent: stage
                heading: pictures.title
                images: pictures.images
            }
        }
    }
    function check(value, reason) { if (!value) throw new Error("HUB-CATALOGUE-FAIL " + reason); }
    Timer {
        interval: 70
        repeat: true
        running: true
        onTriggered: {
            if (++root.attempts > 200) { running = false; throw new Error("HUB-CATALOGUE-FAIL timeout phase " + root.phase); }
            if (root.phase === 0) {
                if (choices.cards.length !== 3 || choices.loading) return;
                const local = choices.card("subshells/paper/paper-dock");
                const offered = choices.card("subshells/new-shell/new-dock");
                const paused = choices.card("subshells/paused/paused-dock");
                root.check(local.componentInstalled && choices.actionOf(local) === "use", "installed component is independently selectable");
                root.check(choices.actionOf(offered) === "install", "offered component installs owner");
                root.check(choices.actionOf(paused) === "" && choices.blockedReason(paused) !== "", "paused component exposes its gate");
                root.check(pictures.images.length === 2, "component-specific screenshot group");
                root.check(!rawCatalogue.hasOwnWindow(root.fullSceneSettings), "full-scene settings are unavailable with a bar alone");
                root.check(rawCatalogue.hasOwnWindow({id: "paper", settings: {ipc: "paper", call: "settings"}}), "independent settings remain available");
                HubState.Settings.data = {subshell: "paper"};
                HubState.Settings.revision++;
                gallery.query = "paper";
                root.phase = 1;
                return;
            }
            if (root.phase === 1) {
                root.check(rawCatalogue.hasOwnWindow(root.fullSceneSettings), "full-scene settings are available with the selected subshell");
                root.check(gallery.tiles.length === 1, "search filters designs");
                gallery.query = "missing design";
                root.phase = 2;
                return;
            }
            if (root.phase === 2) {
                root.check(gallery.tiles.length === 0 && gallery.selectedId === "", "empty search clears selection");
                gallery.query = "";
                choices.use("subshells/paper/paper-dock");
                const change = HubState.Changes.undoStack[0];
                root.check(change.bind.store === "settings" && change.bind.key === "dock.design"
                    && change.after === "paper-dock", "use writes only dock selection");
                pictures.show(0);
                root.phase = 3;
                return;
            }
            if (root.phase === 3) {
                if (!viewer.opened || !viewer.viewer.imageReady) return;
                const shown = viewer.viewer;
                root.check(viewer.viewing, "a thumbnail opens the viewer");
                root.check(viewer.height <= stage.height * 0.9 + 1, "the dialog fits the window");
                root.check(shown.fitted && shown.zoomPercent > 0, "a picture opens fitted");
                shown.zoomAt(shown.goalZoom * 2, 10, 10, false);
                root.check(!shown.fitted && Math.abs(shown.goalZoom - shown.fitScale * 2) < 0.001, "zoom doubles at the pointer");
                shown.zoomAt(100, 10, 10, false);
                root.check(shown.goalZoom === shown.maxScale, "zoom stops at its largest");
                shown.fit(false);
                root.check(shown.fitted && shown.goalZoom === shown.fitScale, "Fit goes back");
                shown.step(1);
                root.check(shown.currentIndex === 1, "viewer next image");
                root.check(shown.fitted, "next image opens fitted");
                shown.step(1);
                root.check(shown.currentIndex === 0, "viewer wraps images");
                pictures.show(1);
                root.check(viewer.opened && shown.currentIndex === 1, "another thumbnail moves the open viewer");
                viewer.close();
                root.phase = 4;
                return;
            }
            if (root.phase === 4) {
                if (viewer.visible) return;
                root.check(!stage.windowOverlay.visible, "a closed dialog leaves the window's overlay empty, so clicks reach the page");
                choices.install("subshells/new-shell/new-dock", "install");
                root.phase = 5;
                return;
            }
            if (root.phase === 5) {
                if (choices.busyId !== "") return;
                if (!choices.card("subshells/new-shell/new-dock").installed) return;
                root.check(HubState.Changes.undoStack.every(c => c.bind.key === "dock.design"), "install never applies a preset");
                rawCatalogue.catalogueCards("broken-json", "subshells");
                root.check(rawCatalogue.catalogError !== "", "malformed response exposes retry message");
                rawCatalogue.catalogueCards('{"categories":[{"id":"subshells"}],"items":[]}', "subshells");
                root.check(rawCatalogue.catalogError === "", "valid response clears catalogue error");
                console.log("HUB-CATALOGUE-PASS search, independent use, owner installation, paused gate and picture viewer");
                Qt.quit();
            }
        }
    }
}
