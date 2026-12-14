import QtQuick
import Quickshell
import "modules/stage"
import "modules/stage/Singletons"

ShellRoot {
    id: probe
    readonly property string scenario: Quickshell.env("SCENARIO")
    property bool started: false
    readonly property var scene: editor.item
    Loader {
        id: editor
        sourceComponent: StageScene { wall: "/tmp/probe wall.png" }
    }

    function check(condition, message) {
        if (!condition) {
            console.error(message, scene?.phase);
            Qt.quit();
            throw new Error(message);
        }
    }

    Timer {
        interval: 30
        running: true
        repeat: true
        onTriggered: {
            if (!StageBackend.checked || StageBackend.spatialChecking || StageBackend.installing || StageBackend.spatialInstalling)
                return;
            if (!probe.started) {
                probe.started = true;
                const redo = probe.scenario === "refresh";
                const state = redo ? "ready" : "missing";
                const steps = [{step: "cut", state, want: "u2netp", wantMatting: false},
                    {step: "fill", state}, {step: "depth", state, want: "small"}];
                const walls = {};
                walls[scene.wall] = {effect: "parallax", steps};
                // A previous failure from a different model cannot claim this run.
                const last = {kind: "scene", mode: "parallax", wall: scene.wall, state: "failed",
                    step: "cut", error: "runtime-missing", model: probe.scenario === "repair" ? "u2netp" : "silueta"};
                StageBackend.apply({current: scene.wall, walls, last});
                probe.check(scene.repair === (probe.scenario === "repair"), "Wrong repair state");
                probe.check(scene.phase === (redo ? "live" : "needModel"), "Unexpected initial phase");
                probe.check(scene.missingModels(redo).length === 2, "Expected two downloads");
                scene.act(scene.action.verb);
                StageBackend.advanceQueue("spatial", "other", true);
                probe.check(StageBackend.pending && StageBackend.installing, "Lost the request");
                if (probe.scenario === "switch")
                    scene.wall = "/tmp/other.png";
                if (probe.scenario === "cancel")
                    scene.act("cancelDownload");
                if (probe.scenario === "close")
                    editor.active = false;
                if (probe.scenario === "model")
                    scene.cfg.setSpatialModel("base");
                return;
            }
            probe.check(!StageBackend.pending, "Left a queued request");
            if (probe.scenario === "unverified")
                probe.check(scene.phase === "needModel" && StageBackend.installError !== "", "Missing install error");
            console.log("SCENE-PASS");
            Qt.quit();
        }
    }
}
