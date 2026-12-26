import QtQuick
import Quickshell
import "modules/stage"
import "modules/stage/Singletons"

// The real StageLayer beside a window that never changes: the idle float must move the
// cut-out without making that window draw, and pointer and music moves must stay smoothed.
ShellRoot {
    id: probe
    property bool counting: false
    property int otherFrames: 0
    property var trace: []
    property int round: -1
    property real start: 0
    property int pointerBetween: 0
    property int musicBetween: 0

    // every translate on the cut-out, however the layer splits them
    function offsetY() {
        const transforms = layer.children[0].transform;
        let y = 0;
        for (let i = 0; i < transforms.length; i++)
            y += transforms[i].y;
        return y;
    }

    function between(from, to) {
        const low = Math.min(from, to) + 1.5, high = Math.max(from, to) - 1.5;
        return probe.trace.filter(y => y > low && y < high).length;
    }

    function check(condition, message) {
        if (!condition)
            console.log("STAGE-FLOAT-FAULT " + message);
    }

    FloatingWindow {
        implicitWidth: 400
        implicitHeight: 300
        Item {
            id: host
            width: 400
            height: 300
            StageLayer {
                id: layer
                wallPath: "/tmp/wall.png"
                mode: "parallax"
                url: Quickshell.env("PROBE_IMAGE")
            }
        }
    }
    FloatingWindow {
        implicitWidth: 200
        implicitHeight: 200
        Rectangle { id: still; width: 50; height: 50; color: "blue" }
    }
    Connections {
        target: host.Window.window
        function onAfterAnimating() {
            if (probe.counting)
                probe.trace.push(probe.offsetY());
        }
    }
    Connections {
        target: still.Window.window
        function onAfterAnimating() {
            if (probe.counting)
                probe.otherFrames++;
        }
    }

    Timer {
        interval: 1500
        running: true
        onTriggered: {
            probe.check(layer.layerShown && layer.motion.idle === "float" && layer.motion.music, "the layer is not floating");
            probe.counting = true;
            floating.start();
        }
    }

    // 4 s holds more than one period of the float at speed 2
    Timer {
        id: floating
        interval: 4000
        onTriggered: {
            const range = Math.max(...probe.trace) - Math.min(...probe.trace);
            probe.check(range > 8, "the float moved only " + range.toFixed(2) + " px");
            probe.check(probe.otherFrames <= 4, "the still window drew " + probe.otherFrames + " times in 4 s of float");
            Config.setMotion("parallax", "idle", "none");
            steps.start();
        }
    }

    // several steps, because one is a handful of frames and frame pacing jitters
    Timer {
        id: steps
        interval: 250
        repeat: true
        onTriggered: {
            if (probe.round >= 0) {
                const count = probe.between(probe.start, probe.offsetY());
                if (probe.round < 10)
                    probe.pointerBetween += count;
                else
                    probe.musicBetween += count;
            }
            if (++probe.round === 20) {
                probe.check(probe.pointerBetween > 0, "pointer drift jumps instead of gliding");
                probe.check(probe.musicBetween > 0, "music lift jumps instead of gliding");
                console.log("STAGE-FLOAT-DONE");
                Qt.quit();
                return;
            }
            probe.trace = [];
            probe.start = probe.offsetY();
            if (probe.round < 10)
                layer.mouseNY = probe.round % 2 ? 0 : 1;
            else
                layer.energy = probe.round % 2 ? 0 : 1;
        }
    }
}
