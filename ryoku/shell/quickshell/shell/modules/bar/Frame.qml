pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons
import shell.services

Scope {
    id: root

    property var modelData: null
    property url retainedEntry: ""
    property string retainedId: ""
    property bool retainedPrimaryHosted: false

    readonly property bool primaryScreen: root.modelData
        && ShellState.screens.length > 0
        && ShellState.screens[0].name === root.modelData.name
    // Ryoku Settings can turn the bar off per display. A primary-hosted item
    // fans out to every screen and filters them itself, so it still needs its
    // host on the primary screen even when that screen's bar is off.
    readonly property bool shouldHost: root.retainedPrimaryHosted
        ? root.primaryScreen
        : !root.modelData || Tokens.barEnabledFor(root.modelData.name)

    // Each scene field is set before retainedEntry: the entry change loads the
    // scene at once, and a load that fails right away must already see the id
    // it reports broken.
    function syncActiveScene() {
        if (Shells.activePending) {
            if (String(root.retainedEntry) !== "" || !Shells.pendingExpired || String(Shells.fallbackEntry) === "")
                return;
            root.retainedId = Shells.fallbackId;
            root.retainedPrimaryHosted = Shells.fallbackItem.frameHost === "primary";
            root.retainedEntry = Shells.fallbackEntry;
            return;
        }
        root.retainedId = Shells.active;
        root.retainedPrimaryHosted = Shells.primaryHosted;
        root.retainedEntry = Shells.activeEntry;
    }

    // modelData goes in as an initial property, so a scene may declare it
    // `required`. The same url again only refreshes that property, it does not
    // reload.
    function loadScene() {
        sceneLoader.setSource(root.retainedEntry, { modelData: root.modelData });
    }

    Component.onCompleted: root.syncActiveScene()
    onRetainedEntryChanged: root.loadScene()
    onModelDataChanged: {
        if (sceneLoader.item)
            sceneLoader.item.modelData = root.modelData;
        root.loadScene();
    }

    // A scene that fails is broken for this session: the Loader keeps the failed
    // component and the engine its failed compile, so loading the same file again
    // fails the same way. Its first error hands the screen to the fallback. An
    // item still being prepared never gets here; Shells holds its entry back
    // until it is.
    Loader {
        id: sceneLoader

        active: root.shouldHost && root.retainedEntry !== ""

        onStatusChanged: {
            if (status === Loader.Error && root.retainedId !== "")
                Qt.callLater(Shells.markBroken, root.retainedId);
        }
    }

    Connections {
        target: Shells

        function onActiveChanged() { root.syncActiveScene(); }
        function onActiveEntryChanged() { root.syncActiveScene(); }
        function onActivePendingChanged() { root.syncActiveScene(); }
        function onPendingExpiredChanged() { root.syncActiveScene(); }
        function onPrimaryHostedChanged() { root.syncActiveScene(); }
    }
}
