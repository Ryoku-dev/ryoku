import QtQuick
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
            anchors.fill: parent
            Shells.ShellGallery { id: gallery; width: parent.width; catalog: choices }
            Shells.ScreenshotGallery {
                id: pictures
                width: 600
                screenshots: choices.card("subshells/paper/paper-dock")?.screenshots || []
                title: "Paper Dock"
                showCover: false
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
                if (!pictures.modalOpen || !pictures.modalImageReady) return;
                pictures.actualPixels = true;
                root.check(pictures.modalImageReady, "actual-size view keeps the loaded image");
                pictures.step(1);
                root.check(pictures.currentIndex === 1, "modal next image");
                root.check(!pictures.actualPixels, "next image resets fitted view");
                pictures.step(1);
                root.check(pictures.currentIndex === 0, "modal wraps images");
                choices.install("subshells/new-shell/new-dock", "install");
                root.phase = 4;
                return;
            }
            if (root.phase === 4) {
                if (choices.busyId !== "") return;
                if (!choices.card("subshells/new-shell/new-dock").installed) return;
                root.check(HubState.Changes.undoStack.every(c => c.bind.key === "dock.design"), "install never applies a preset");
                rawCatalogue.catalogueCards("broken-json", "subshells");
                root.check(rawCatalogue.catalogError !== "", "malformed response exposes retry message");
                rawCatalogue.catalogueCards('{"categories":[{"id":"subshells"}],"items":[]}', "subshells");
                root.check(rawCatalogue.catalogError === "", "valid response clears catalogue error");
                console.log("HUB-CATALOGUE-PASS search, independent use, owner installation, paused gate and screenshot modal");
                Qt.quit();
            }
        }
    }
}
