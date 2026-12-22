import QtQuick
import Quickshell
import stage
import shell.modules.desktop.Singletons as WidgetStore
import shell.modules.stage

ShellRoot {
    id: root

    property int failures: 0
    readonly property var store: WidgetStore.Config

    function check(name, ok) {
        console.log((ok ? "ok  " : "FAIL ") + name);
        if (!ok)
            failures++;
    }

    StageWidgetProvider {
        id: provider
        monitor: "DP-1"
        slotFor: id => null
        rows: []
        installedSets: []
        placeTool: "true"
        wallpaperPath: ""
    }

    property var steps: [
        () => {
            GlobalStates.editMode = true;
            root.store.setLive("clockRadius", 5);
            root.store.setLive("clockRadius", 9);
            root.store.set("clockRadius", 9);
        },
        () => {
            root.check("a scrub is one step", GlobalStates.editUndoStack.length === 1);
            GlobalStates.editUndo();
            root.check("undo returns to where the scrub started", root.store.get("clockRadius", "") === root.radius);
            GlobalStates.editRedo();
            root.check("redo brings it back", root.store.get("clockRadius", "") === 9);
        },
        () => {
            root.store.set("clockAccent", "mono");
            root.store.set("clockSeconds", !root.store.get("clockSeconds", ""));
        },
        () => {
            root.check("one choice that sets two keys is one step", GlobalStates.editUndoStack.length === 2);
            root.store.set("clockScale", 1.5);
        },
        () => {
            root.check("size belongs to the edited output", root.store.get("clockScale", "DP-1") === 1.5
                && root.store.get("clockScale", "DP-2") === root.scale);
            GlobalStates.editUndo();
            root.check("undo restores the size", root.store.get("clockScale", "DP-1") === root.scale);
            root.store.set("clockRadius", 9);
        },
        () => root.check("an unchanged value is no step", GlobalStates.editUndoStack.length === 2)
    ]
    property real radius: 0
    property real scale: 0

    Timer {
        interval: 50
        running: true
        repeat: true
        property int at: 0
        onTriggered: {
            if (!root.store.ready)
                return;
            if (at === 0) {
                root.radius = root.store.get("clockRadius", "");
                root.scale = root.store.get("clockScale", "");
            }
            if (at < root.steps.length) {
                root.steps[at++]();
                return;
            }
            console.log("WIDGET-SETTINGS-UNDO-PROBE-" + (root.failures === 0 ? "PASS" : "FAIL"));
            Qt.exit(root.failures);
        }
    }
}
