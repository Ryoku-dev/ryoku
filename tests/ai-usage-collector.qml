import QtQuick
import Quickshell
import Quickshell.Io
import shell.services

// The AI usage pill must start its collector only while a pill wants it, and
// say when no collector is installed instead of freezing on old numbers.
// tests/ai-usage-collector.sh puts a ryoku-host shim on PATH that logs each
// start and exits with the code in $PROBE_CODE_FILE.
ShellRoot {
    id: probe

    readonly property string calls: Quickshell.env("PROBE_CALLS")
    readonly property string codeFile: Quickshell.env("PROBE_CODE_FILE")
    readonly property string pillFile: Quickshell.env("PROBE_PILL")
    property var pill: null
    property int step: 0
    property int ticks: 0

    function log(message) { console.log("PROBE: " + message) }
    function fail(message) { probe.log("FAIL: " + message); Qt.quit() }

    FileView { id: callLog; path: probe.calls; blockLoading: true; printErrors: false }
    FileView { id: code; path: probe.codeFile; blockLoading: true; printErrors: false }

    function started() {
        callLog.reload();
        return callLog.text().split("\n").filter(line => line.length > 0).length;
    }

    Timer {
        interval: 200
        repeat: true
        running: true
        onTriggered: {
            probe.ticks += 1;
            if (probe.ticks > 100)
                return probe.fail("step " + probe.step + " timed out");
            switch (probe.step) {
            case 0:
                // nobody shows a pill: nothing may run, not even once
                if (probe.ticks < 8)
                    return;
                if (probe.started() !== 0)
                    return probe.fail("the collector ran with no pill shown");
                code.setText("4");
                // the Orpheus AI pill itself, so it has to count itself in
                const made = Qt.createComponent(probe.pillFile);
                if (made.status !== Component.Ready)
                    return probe.fail("the pill did not load: " + made.errorString());
                probe.pill = made.createObject(null, { scene: { autoHidden: false }, lane: "right" });
                probe.step = 1;
                probe.ticks = 0;
                return;
            case 1:
                // a pill appears with no collector installed
                if (probe.started() < 1 || AiUsage.refreshing)
                    return;
                if (!AiUsage.collectorMissing)
                    return probe.fail("a missing collector was not reported");
                probe.log("missing collector reported");
                code.setText("0");
                AiUsage.refresh();
                probe.step = 2;
                probe.ticks = 0;
                return;
            case 2:
                // the collector is back and wrote fresh numbers
                if (probe.started() < 2 || AiUsage.refreshing || !AiUsage.tool("claude").has)
                    return;
                if (AiUsage.collectorMissing)
                    return probe.fail("the missing-collector note outlived the collector");
                if (!AiUsage.tool("claude").fresh)
                    return probe.fail("fresh numbers read as stale");
                probe.pill.destroy();
                probe.step = 3;
                probe.ticks = 0;
                return;
            case 3:
                // a removed pill counts itself out
                if (AiUsage.consumers !== 0)
                    return probe.fail("a removed pill still counts as shown");
                probe.log("PASS: the collector runs only for a shown pill and is reported when missing");
                Qt.quit();
            }
        }
    }
}
