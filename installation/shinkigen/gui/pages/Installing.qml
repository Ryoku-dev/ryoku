pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import "../core"
import "../parts"

// 築, the build. On the right (columns 7 to 12) two hands reach for Ryoku: a human hand from
// the top edge and a cyborg hand from the bottom, fingertips on one axis with the 力 mark
// between them. The gap closes slowly with the install's progress, and at its end they touch
// the mark and it shines (parts/Reach). The six steps read in a column at the right margin
// on straight leaders to a step scale. On the left (columns 1 to 5) an instrument: the
// chapter head at the top; on the floor of the band a mono odometer of the percentage, a
// ruled track with a tick per step, the step's name with a jasper "Hold to cancel", and
// readouts for the step count, the backend's latest line and the time it has taken; above
// it the places to find Ryoku, to scan while the install runs.
// When it stops, a block with jasper corners carries the real cause (the backend's own
// ERROR line), the step and the log file, with Retry, Show log, Change choices and Use the
// text installer; a cancel reads as a cancel, not a failure. On success it moves on to Done.
// Attach: a GUI that starts while another one's install still runs (Installer.installRunning)
// never starts a second one. It reads that install from its log file instead (steps, the
// latest line, the end), read-only, with the log open, and ends on Restart or Power off
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "築"
    property string title: T.tr("Installing Ryoku")
    property string lead: T.tr("This takes a few minutes.")
    property string nextLabel: ""
    property bool ownsNext: true
    property string art: "hands"

    readonly property real u: page.host.unit
    readonly property var stepNames: [T.tr("Partition"), T.tr("Filesystems"), T.tr("Mount"),
        T.tr("Packages"), T.tr("Configure"), T.tr("Boot")]

    // ───────────── where the state comes from ─────────────

    // another GUI's install holds the lock: read it from its log, latched so the end of that
    // install stays on screen even if the facts are read again. Only a GUI that never ran an
    // install of its own attaches: the lock this GUI's own install holds is no other install
    property bool _attach: false
    // this GUI started an install (Installer.phase leaves "idle" only through install())
    property bool _ownInstall: Installer.phase !== "idle"
    readonly property bool _lockHeld: Installer.installRunning === true
    readonly property bool attached: page._attach && !page._ownInstall
    on_LockHeldChanged: page._checkAttach()

    // what the log file says, in the attach state
    property int _aStep: -1
    property bool _aDone: false
    property real _aInside: 0
    property bool _aFailed: false
    property string _aStage: ""
    property string _aReason: ""
    property string _aError: ""
    property var _aLines: []

    readonly property string phase: page.attached
        ? (page._aDone ? "done" : page._aFailed ? "failed" : "running")
        : Installer.phase
    readonly property bool failed: page.phase === "failed"
    readonly property bool done: page.phase === "done"
    readonly property bool running: page.phase === "running"
    readonly property int stepIndex: page.attached ? page._aStep : Installer.stepIndex

    // ───────────── how far it is, honestly ─────────────

    // each step's usual share of an install's time, in parts of 100: the packages and the
    // configuration are nearly all of it, so the gauge no longer races to 50 % and stalls
    readonly property var stepWeights: [2, 2, 1, 55, 35, 5]
    readonly property real _weightSum: page.stepWeights.reduce((a, b) => a + b, 0)
    // the bridge's own measure inside a step ({event: "progress", step, fraction}), when it
    // sends one for the step that runs
    property int _fracStep: -1
    property real _frac: 0
    // how much of the running step is done: the bridge's measure, else the creep inside
    // Installer.progress; it never steps back
    readonly property real inside: {
        const i = page.stepIndex;
        if (page.done)
            return 1;
        if (i < 0)
            return 0;
        if (page.attached)
            return page._aInside;
        const creep = Math.max(0, Math.min(0.999, Installer.progress * Installer.stepCount - i));
        return page._fracStep === i ? Math.max(creep, page._frac) : creep;
    }
    readonly property real progress: page.done ? 1 : page._weighted(page.stepIndex, page.inside)

    function _weighted(i, f) {
        if (i < 0)
            return 0;
        let sum = 0;
        for (let k = 0; k < Math.min(i, page.stepWeights.length); k++)
            sum += page.stepWeights[k];
        if (i < page.stepWeights.length)
            sum += page.stepWeights[i] * Math.max(0, Math.min(1, f));
        return Math.max(0, Math.min(1, sum / page._weightSum));
    }

    // where each step starts along the whole install, for the gauge's ticks
    readonly property var stepStarts: {
        const out = [0];
        let sum = 0;
        for (let k = 0; k < page.stepWeights.length; k++) {
            sum += page.stepWeights[k];
            out.push(sum / page._weightSum);
        }
        return out;
    }

    Connections {
        target: Installer
        function onBridgeEvent(e) {
            if (!e || e.event !== "progress")
                return;
            const i = typeof e.index === "number" ? e.index
                : Installer.stepIds.indexOf(String(e.step || e.id || ""));
            const f = Number(e.fraction);
            if (i < 0 || !isFinite(f))
                return;
            page._frac = page._fracStep === i ? Math.max(page._frac, Math.max(0, Math.min(1, f))) : Math.max(0, Math.min(1, f));
            page._fracStep = i;
        }
    }

    readonly property string errorStage: page.attached ? page._aStage : Installer.errorStage
    readonly property string errorText: page.attached ? page._aError : Installer.error
    readonly property string reason: page.attached ? page._aReason : String(Installer.reason || "")
    readonly property var logTail: page.attached ? page._aLines : Installer.logTail
    readonly property string lastLine: page.attached
        ? (page._aLines.length > 0 ? page._aLines[page._aLines.length - 1] : "")
        : Installer.lastLine
    // the user asked for the stop: it reads as a cancel, not a failure
    property bool _cancelAsked: false
    readonly property bool cancelled: !page.attached && page.failed
        && (Installer.cancelled === true || page._cancelAsked)
    // where the backend's output is kept: what the bridge said, else its own rule
    readonly property string logPath: {
        const said = String(Installer.logPath || "");
        if (said.length > 0)
            return said;
        return Installer.dryRun
            ? (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/shinkigen-install.log"
            : "/var/log/ryoku-install.log";
    }

    // the steps finished: every one before the current, all of them once done
    readonly property int completed: page.done ? page.stepNames.length : Math.max(0, page.stepIndex)
    readonly property int failedStep: {
        if (!page.failed)
            return -1;
        const named = Installer.stepIds.indexOf(page.errorStage);
        return named >= 0 ? named : Math.max(0, page.stepIndex);
    }
    // the step on show: the running one, the failed one, or none
    readonly property int shownStep: page.failed ? page.failedStep
        : page.running && page.stepIndex >= 0 ? Math.min(page.stepIndex, page.stepNames.length - 1) : -1
    // per part, in install-step order (plinth, block, core, cloak, head, crown)
    readonly property var stepStates: {
        const out = [];
        for (let k = 0; k < page.stepNames.length; k++) {
            if (k === page.failedStep)
                // a cancel is no fault: that part only stops
                out.push(page.cancelled ? "wait" : "fail");
            else if (k < page.completed)
                out.push("done");
            else if (k === page.stepIndex && page.running)
                out.push("run");
            else
                out.push("wait");
        }
        return out;
    }
    // what the gauge and the hands show: the progress itself, or on a light machine its
    // reading at the last tick of the clock
    property real _liteProgress: 0
    readonly property real shownProgress: Look.lite && page.running ? page._liteProgress : page.progress
    readonly property int percent: Math.max(0, Math.min(100, Math.floor(page.shownProgress * 100)))

    // the block under the head: a stop, or the end of an install read from its log
    readonly property bool blockShown: page.failed || (page.attached && page.done)
    // the log: asked for under a block, always open while an install is read from its log
    property bool showLog: false
    readonly property bool logShown: (page.blockShown && page.showLog) || (page.attached && page.running)
    // the cards wait for the page's first entrance
    property bool revealed: false
    property string shownLine: ""
    // the install's clock: started when it starts running, frozen when it stops
    property real startedAt: 0
    property real now: Date.now()
    readonly property int elapsed: page.startedAt > 0 ? Math.max(0, Math.floor((page.now - page.startedAt) / 1000)) : 0

    readonly property string headTitle: {
        if (page.attached)
            return page.done ? T.tr("The install finished")
                : page.failed ? T.tr("The install stopped")
                : T.tr("An install is already running");
        if (page.cancelled)
            return T.tr("You cancelled the install");
        return page.failed ? T.tr("The install stopped") : page.title;
    }
    readonly property string headLead: {
        if (page.attached)
            return page.done ? T.tr("It finished while the installer restarted. Restart into Ryoku.")
                : page.failed ? T.tr("Read the cause and the log, then restart or use the text installer.")
                : T.tr("The installer restarted during the install. This is that install, read from its log; no new one was started.");
        if (Installer.nixos && page.failed)
            return T.tr("Confirm the disk again before retrying NixOS.");
        if (page.cancelled)
            return T.tr("Retry starts again on the same disk, or change your choices first.");
        return page.failed ? T.tr("Try again, read the log or change your choices.") : page.lead;
    }

    function enter() {
        head.enter();
        page.revealed = true;
        page._checkAttach();
        page.shownLine = page.lastLine;
        if (page.running && !page.attached && page.startedAt <= 0)
            page.startedAt = Date.now();
        page.now = Date.now();
        if (page.done && !page.attached && reach.touched && !reach.shining)
            moveOn.restart();
    }

    function leave() {
        moveOn.stop();
    }

    function retry() {
        page.showLog = false;
        if (Installer.nixos) {
            Installer.refreshFacts();
            page.host.go(page.host.pageIds.indexOf("disk"));
            return;
        }
        Installer.install();
    }

    function cancelInstall() {
        if (!page.running || page.attached)
            return;
        page._cancelAsked = true;
        Installer.cancel();
    }

    // hand over to ryoku-tui: the session runs the text installer on exit status 76. A dry
    // run has no session behind it, so it says so and leaves
    function useTextInstaller() {
        if (Installer.dryRun) {
            page.host.notify(T.tr("Dry run: the text installer would start now"));
            console.info("shinkigen: dry run: exit 76, the ISO session would start the text installer");
            textLater.restart();
            return;
        }
        Qt.exit(76);
    }

    function _checkAttach() {
        if (Installer.phase !== "idle")
            page._ownInstall = true;
        if (!page._attach && !page._ownInstall && page._lockHeld)
            page._attach = true;
    }

    // the log as the backend writes it: colour and cursor escapes, progress rewritten in place
    // with \r, and @@RYOKU_* markers between the lines. Escapes go (CSI, OSC and the short
    // two-byte ones), and a rewritten line keeps only what was last written to it
    function _cleanLog(text) {
        return String(text || "")
            .replace(/\x1b\[[0-?]*[ -\/]*[@-~]/g, "")
            .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, "")
            .replace(/\x1b[@-Z\\-_]/g, "");
    }

    function _lastSegment(line) {
        const parts = line.split("\r");
        for (let i = parts.length - 1; i >= 0; i--)
            if (parts[i].trim().length > 0)
                return parts[i];
        return "";
    }

    // what this page reads from it: the steps the backend announced, its end, its own ERROR
    // lines (the last one besides the stage line is the real cause), and its last lines with
    // the markers left out
    function _readLog(text) {
        const t = page._cleanLog(text);
        let step = -1;
        const marks = t.match(/@@RYOKU_STEP \S+/g) || [];
        for (let i = 0; i < marks.length; i++)
            step = Math.max(step, Installer.stepIds.indexOf(marks[i].slice(13)));
        // inside the packages, pacman's own count says how far it is
        let inside = 0;
        if (step >= 0 && Installer.stepIds[step] === "pacstrap") {
            const at = t.lastIndexOf("@@RYOKU_STEP pacstrap");
            const counts = t.slice(Math.max(0, at)).match(/\(\s*\d+\/\d+\) (?:installing|upgrading|reinstalling)/g) || [];
            if (counts.length > 0) {
                const m = counts[counts.length - 1].match(/(\d+)\/(\d+)/);
                inside = Number(m[2]) > 0 ? Math.min(1, Number(m[1]) / Number(m[2])) : 0;
            }
        }
        page._aInside = Math.max(page._aStep === step ? page._aInside : 0, inside);
        page._aStep = step;
        page._aDone = t.indexOf("@@RYOKU_DONE") >= 0;
        const stage = t.match(/ERROR: install failed at stage "([^"]+)"[^\r\n]*/);
        page._aFailed = !page._aDone && stage !== null;
        page._aStage = stage ? stage[1] : "";
        page._aError = stage ? stage[0] : "";
        let cause = "";
        const errors = t.match(/^ERROR: [^\r\n]*/gm) || [];
        for (let i = 0; i < errors.length; i++)
            if (errors[i].indexOf("ERROR: install failed at stage") !== 0)
                cause = errors[i].slice(7).trim();
        page._aReason = cause;
        const lines = t.slice(-65536).split("\n")
            .map(l => page._lastSegment(l))
            .filter(l => l.trim().length > 0 && l.trim().indexOf("@@RYOKU_") !== 0);
        page._aLines = lines.length > 200 ? lines.slice(lines.length - 200) : lines;
        if (page.attached)
            page.shownLine = page.lastLine;
    }

    function clock(s) {
        const h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60, r = s % 60;
        return h > 0 ? h + ":" + page.two(m) + ":" + page.two(r) : page.two(m) + ":" + page.two(r);
    }

    function two(n) {
        return (n < 10 ? "0" : "") + n;
    }

    Component.onCompleted: {
        page._checkAttach();
        if (page.running && !page.attached)
            page.startedAt = Date.now();
    }

    Connections {
        target: Installer
        function onPhaseChanged() {
            if (Installer.phase !== "idle")
                page._ownInstall = true;
            page.now = Date.now();
            if (Installer.phase === "running") {
                page.showLog = false;
                page._cancelAsked = false;
                page.startedAt = Date.now();
                page.shownLine = "";
                page._fracStep = -1;
                page._frac = 0;
            }
            if (page.attached)
                return;
            // Done follows the touch: Reach.shone starts the wait, or this when the touch came
            // first (no motion: the hands snap home before the phase turns done)
            if (Installer.phase === "done" && page.host.current && reach.touched && !reach.shining)
                moveOn.restart();
            if (Installer.phase !== "running")
                page.shownLine = Installer.lastLine;
        }
    }

    // let the touch shine a moment before Done
    Timer {
        id: moveOn
        interval: Lithic.reduceMotion ? 300 : 1300
        onTriggered: page.host.next()
    }

    Timer {
        id: textLater
        interval: 1800
        onTriggered: Qt.exit(76)
    }

    // the clock ticks once a second while this GUI's install runs. On a light machine this one
    // tick also moves the gauge, the hands and the line, so the window redraws once a second
    Timer {
        interval: 1000
        repeat: true
        running: page.running && (!page.attached || Look.lite)
        triggeredOnStart: Look.lite
        onTriggered: {
            page.now = Date.now();
            if (!Look.lite)
                return;
            page._liteProgress = page.progress;
            page._nextLine();
        }
    }

    // one line at a time, a new one at most every 1.2 s, only while the install runs
    Timer {
        interval: 1200
        repeat: true
        running: page.running && !Look.lite
        triggeredOnStart: true
        onTriggered: page._nextLine()
    }

    function _nextLine() {
        const next = page.lastLine;
        if (next && next !== page.shownLine)
            page.shownLine = next;
    }

    // the other install's log, read again as it grows (and once a second, in case a change
    // notice is missed), until it ends
    FileView {
        id: logFile
        path: page.attached ? page.logPath : ""
        watchChanges: true
        printErrors: false
        onFileChanged: logFile.reload()
        onLoaded: page._readLog(logFile.text())
    }

    Timer {
        interval: 1000
        repeat: true
        running: page.attached && page.running
        onTriggered: logFile.reload()
    }

    // ───────────── the hands ─────────────

    // two hands reaching for the mark across columns 7 to 12, running to the screen's top
    // and bottom edges; the gap closes with the install and they touch at its end
    Reach {
        id: reach
        x: page.host.col(7)
        y: 0
        width: page.host.width - page.host.margin - page.host.col(7)
        height: page.host.height
        bandTop: page.host.safeTop
        bandBottom: page.host.safeBottom
        unit: page.u
        ambient: page.host.ambient
        live: page.host.current
        progress: page.done ? 1 : page.shownProgress
        weights: page.stepWeights
        mood: page.cancelled ? "cancel" : page.failed ? "fail" : "run"
        labels: page.stepNames
        states: page.stepStates
        onShone: {
            if (page.done && !page.attached && page.host.current)
                moveOn.restart();
        }
    }

    // ───────────── the instrument ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 5)
        unit: page.u
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.headTitle
        lead: page.headLead
    }

    Column {
        id: gauge
        x: page.host.col(1)
        // the instrument stands on the floor of the safe band, the statue's plinth beside it
        y: Math.round(page.host.safeBottom - gauge.height)
        width: page.host.span(1, 5)
        spacing: 0

        // the odometer: three wheels of 0-9 that roll to their place; leading zeros stay faint
        Row {
            id: odometer
            readonly property real digitPx: Math.round(96 * page.u)
            readonly property real digitH: Math.round(104 * page.u)
            readonly property string digits: ("00" + page.percent).slice(-3)
            readonly property int lead: page.percent >= 100 ? 0 : page.percent >= 10 ? 1 : 2
            readonly property color ink: page.cancelled ? Lithic.fg2 : page.failed ? Lithic.jasper : Lithic.fg

            spacing: 0

            Repeater {
                model: 3

                Item {
                    id: wheel
                    required property int index
                    readonly property int digit: Number(odometer.digits[wheel.index])
                    readonly property bool faint: wheel.index < odometer.lead

                    width: sizer.implicitWidth
                    height: odometer.digitH
                    // one digit tall: the strip rolls inside and only the digit in place shows
                    clip: true

                    Label {
                        id: sizer
                        visible: false
                        text: "0"
                        typeRole: "mono"
                        font.pixelSize: odometer.digitPx
                        font.weight: Font.Medium
                        lineHeight: odometer.digitH
                        numeric: true
                    }

                    Column {
                        y: -wheel.digit * odometer.digitH
                        opacity: wheel.faint ? 0.18 : 1
                        Behavior on y {
                            // a light machine sets the digit; the roll is a redraw per frame
                            enabled: !Lithic.reduceMotion && !Look.lite
                            NumberAnimation {
                                duration: 420
                                easing.type: Easing.BezierSpline
                                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
                            }
                        }
                        Behavior on opacity {
                            NumberAnimation {
                                duration: Lithic.duration(360)
                            }
                        }

                        Repeater {
                            model: 10

                            // every cell exactly one digit tall, so the strip lands on a digit
                            Item {
                                id: cell
                                required property int index
                                width: sizer.implicitWidth
                                height: odometer.digitH

                                Label {
                                    anchors.centerIn: parent
                                    text: String(cell.index)
                                    typeRole: "mono"
                                    ink: odometer.ink
                                    font.pixelSize: odometer.digitPx
                                    font.weight: Font.Medium
                                    lineHeight: odometer.digitH
                                    numeric: true
                                    elide: Text.ElideNone
                                }
                            }
                        }
                    }
                }
            }

            Label {
                y: Math.round(odometer.digitH * 0.72 - height)
                leftPadding: Math.round(10 * page.u)
                text: "%"
                typeRole: "mono"
                inkRole: "fg3"
                font.pixelSize: Math.round(28 * page.u)
                elide: Text.ElideNone
            }
        }

        Item {
            width: 1
            height: Math.round(16 * page.u)
        }

        // the track: a hairline the progress runs along, a tick at every step's border
        Item {
            id: track
            width: gauge.width
            height: Math.round(16 * page.u)

            readonly property real lineY: Math.round(4 * page.u)

            Rectangle {
                x: 0
                y: track.lineY
                width: track.width
                height: 1
                color: Lithic.vein
            }

            Rectangle {
                id: fill
                x: 0
                y: track.lineY - 1
                width: Math.round(track.width * Math.max(0, Math.min(1, page.shownProgress)))
                height: 3
                color: page.cancelled ? Lithic.fg2 : page.failed ? Lithic.jasper : Lithic.sel
                Behavior on width {
                    enabled: !Lithic.reduceMotion && !Look.lite
                    NumberAnimation {
                        duration: 360
                        easing.type: Easing.BezierSpline
                        easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
                    }
                }
            }

            Repeater {
                model: page.stepNames.length + 1

                Rectangle {
                    required property int index
                    x: Math.min(track.width - 1, Math.round(track.width * page.stepStarts[index]))
                    y: track.lineY - Math.round(4 * page.u)
                    width: 1
                    height: Math.round(9 * page.u)
                    color: index > 0 && index <= page.completed ? Lithic.fg2 : Lithic.vein
                }
            }
        }

        Item {
            width: 1
            height: Math.round(4 * page.u)
        }

        // the step on show, in words, and on the same line the way to stop it
        Item {
            id: stepRow
            width: gauge.width
            height: Math.round(36 * page.u)

            Scramble {
                id: stepWord
                autoPlay: !Look.lite
                anchors.verticalCenter: parent.verticalCenter
                width: (cancelHold.visible ? cancelHold.x - Math.round(16 * page.u) : stepRow.width)
                text: page.done ? T.tr("Finished")
                    : page.cancelled ? T.tr("Cancelled at %1").arg(page.stepNames[page.failedStep] || page.errorStage)
                    : page.failed ? T.tr("Stopped at %1").arg(page.stepNames[page.failedStep] || page.errorStage)
                    : page.shownStep >= 0 ? page.stepNames[page.shownStep]
                    : T.tr("Starting")
                typeRole: "title"
                color: page.cancelled ? Lithic.fg2 : page.failed ? Lithic.jasper : Lithic.fg
                font.pixelSize: Math.round(22 * page.u)
                lineHeight: Math.round(32 * page.u)
                maximumLineCount: 1
                elide: Text.ElideRight
            }

            // a cancel must be meant: hold it. The bridge kills the backend's process group
            HoldButton {
                id: cancelHold
                visible: page.running && !page.attached && Installer.phase === "running"
                x: stepRow.width - cancelHold.width
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(180 * page.u)
                unit: page.u
                tone: "jasper"
                text: T.tr("Hold to cancel")
                holdingText: T.tr("Keep holding")
                doneText: T.tr("Cancelling")
                duration: 1600
                onCompleted: page.cancelInstall()
                onVisibleChanged: {
                    if (cancelHold.visible)
                        cancelHold.done = false;
                }
            }
        }

        Item {
            width: 1
            height: Math.round(20 * page.u)
        }

        Readout {
            unit: page.u
            tag: "STEP"

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: page.shownStep >= 0 || page.done
                    ? page.two(page.done ? page.stepNames.length : page.shownStep + 1) + " / " + page.two(page.stepNames.length)
                    : "-- / " + page.two(page.stepNames.length)
                typeRole: "mono"
                numeric: true
                inkRole: "fg"
                font.pixelSize: Math.max(8, Math.round(10 * page.u))
            }
        }

        Readout {
            unit: page.u
            tag: "NOW"

            Scramble {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                text: page.shownLine
                // a light machine shows each line settled, without the decode
                autoPlay: !Look.lite
                mono: true
                typeRole: "mono"
                color: Lithic.fg2
                accent: Lithic.sel
                font.pixelSize: Math.max(8, Math.round(10 * page.u))
                maximumLineCount: 1
                elide: Text.ElideRight
            }
        }

        // this GUI's install has a clock; one read from a log shows where that log is
        Readout {
            unit: page.u
            tag: page.attached ? "LOG" : "ELAPSED"
            closed: true

            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                text: page.attached ? page.logPath : page.clock(page.elapsed)
                typeRole: "mono"
                numeric: true
                inkRole: page.running && !page.attached ? "fg" : "fg2"
                font.pixelSize: Math.max(8, Math.round(10 * page.u))
                elide: Text.ElideMiddle
            }
        }
    }

    // ───────────── the community ─────────────

    // the places to find Ryoku: there is time to scan them now. They stand on the gauge; a
    // log opened under a block takes their place
    SocialStrip {
        id: community
        x: page.host.col(1)
        width: page.host.span(1, 5)
        height: community.implicitHeight
        y: Math.round(gauge.y - 40 * page.u - community.height)
        visible: community.count > 0 && !(page.blockShown && page.showLog)
        unit: page.u
        label: T.tr("Ryoku online")
        revealed: page.revealed
        // a light machine keeps the marks still; a click still turns a card into its code
        cycle: !Look.lite
        delay: 300
    }

    // ───────────── the stop, and the end read from a log ─────────────

    // a hairline frame, jasper corners for a stop and gold for an end read from the log: the
    // cause first and large, then the step and the log file, the actions on the last line
    Item {
        id: block
        visible: page.blockShown
        x: page.host.col(1)
        y: Math.round(head.y + head.height + 40 * page.u)
        width: page.host.span(1, 5)
        height: blockColumn.implicitHeight + Math.round(40 * page.u)

        readonly property color tone: page.done ? Lithic.gold : page.cancelled ? Lithic.fg2 : Lithic.jasper
        readonly property string cause: {
            if (page.done)
                return Installer.dryRun ? T.tr("Dry run: nothing was written to this machine.")
                    : T.tr("Ryoku is installed. Take out the install medium before it restarts.");
            if (page.cancelled)
                return T.tr("You stopped it. Nothing more is written to the disk.");
            if (page.reason.length > 0)
                return page.reason;
            return page.errorText.length > 0 ? page.errorText : T.tr("The install stopped without saying why.");
        }

        Rectangle {
            anchors.fill: parent
            color: "transparent"
            border.width: 1
            border.color: Lithic.vein
        }

        Brackets {
            anchors.fill: parent
            unit: page.u
            tone: block.tone
        }

        Column {
            id: blockColumn
            x: Math.round(20 * page.u)
            y: Math.round(20 * page.u)
            width: block.width - Math.round(40 * page.u)
            spacing: Math.round(8 * page.u)

            Label {
                width: parent.width
                text: block.cause
                typeRole: "label"
                inkRole: "fg"
                font.pixelSize: Math.round(15 * page.u)
                lineHeight: Math.round(22 * page.u)
                wrapMode: Text.WordWrap
                maximumLineCount: 4
                elide: Text.ElideRight
            }

            Item {
                width: 1
                height: Math.round(4 * page.u)
            }

            Row {
                visible: page.failed
                spacing: Math.round(12 * page.u)

                Label {
                    width: Math.round(56 * page.u)
                    text: "STEP"
                    typeRole: "mono"
                    inkRole: "fg3"
                    font.pixelSize: Math.max(7, Math.round(9 * page.u))
                    font.letterSpacing: Math.round(12 * page.u) / 10
                }
                Label {
                    text: String(page.stepNames[page.failedStep] || page.errorStage || "startup").toUpperCase()
                    typeRole: "mono"
                    ink: block.tone
                    font.pixelSize: Math.max(8, Math.round(10 * page.u))
                }
            }

            Row {
                spacing: Math.round(12 * page.u)

                Label {
                    width: Math.round(56 * page.u)
                    text: "LOG"
                    typeRole: "mono"
                    inkRole: "fg3"
                    font.pixelSize: Math.max(7, Math.round(9 * page.u))
                    font.letterSpacing: Math.round(12 * page.u) / 10
                }
                Label {
                    width: blockColumn.width - Math.round(68 * page.u)
                    text: page.logPath
                    typeRole: "mono"
                    inkRole: "fg2"
                    font.pixelSize: Math.max(8, Math.round(10 * page.u))
                    elide: Text.ElideMiddle
                }
            }

            Item {
                width: 1
                height: Math.round(8 * page.u)
            }

            // this GUI's own install: try again, read, change, or leave for the text installer
            Row {
                visible: !page.attached
                spacing: Math.round(12 * page.u)

                Plaque {
                    kind: "gold"
                    small: true
                    text: Installer.nixos ? T.tr("Review disk") : T.tr("Retry")
                    activeFocusOnTab: true
                    onClicked: page.retry()
                    Magnet { label: "RETRY" }
                }
                Plaque {
                    kind: "line"
                    small: true
                    text: page.showLog ? T.tr("Hide log") : T.tr("Show log")
                    activeFocusOnTab: true
                    onClicked: page.showLog = !page.showLog
                    Magnet { label: "LOG" }
                }
                Plaque {
                    kind: "quiet"
                    small: true
                    text: T.tr("Change choices")
                    activeFocusOnTab: true
                    onClicked: page.host.go(page.host.reviewIndex)
                    Magnet { label: "REVIEW" }
                }
                Plaque {
                    kind: "quiet"
                    small: true
                    text: T.tr("Use the text installer")
                    activeFocusOnTab: true
                    onClicked: page.useTextInstaller()
                    Magnet { label: "TEXT INSTALLER" }
                }
            }

            // an install read from its log: nothing to retry here, only where to go next
            Row {
                visible: page.attached
                spacing: Math.round(12 * page.u)

                Plaque {
                    kind: "gold"
                    small: true
                    text: T.tr("Restart")
                    activeFocusOnTab: true
                    onClicked: Installer.power("reboot")
                    Magnet { label: "RESTART" }
                }
                Plaque {
                    kind: "line"
                    small: true
                    text: page.showLog ? T.tr("Hide log") : T.tr("Show log")
                    activeFocusOnTab: true
                    onClicked: page.showLog = !page.showLog
                    Magnet { label: "LOG" }
                }
                Plaque {
                    visible: page.done
                    kind: "quiet"
                    small: true
                    text: T.tr("Power off")
                    activeFocusOnTab: true
                    onClicked: Installer.power("poweroff")
                    Magnet { label: "POWER OFF" }
                }
                Plaque {
                    visible: page.failed
                    kind: "quiet"
                    small: true
                    text: T.tr("Use the text installer")
                    activeFocusOnTab: true
                    onClicked: page.useTextInstaller()
                    Magnet { label: "TEXT INSTALLER" }
                }
            }
        }
    }

    // the log: under the block on request, or on its own while another install is read from
    // it. It runs down to the cards (or to the gauge when they gave way) and follows the end
    Item {
        id: logBlock
        visible: page.logShown
        x: page.host.col(1)
        y: page.blockShown
            ? Math.round(block.y + block.height + 16 * page.u)
            : Math.round(head.y + head.height + 40 * page.u)
        width: page.host.span(1, 5)
        readonly property real floor: community.visible ? community.y : gauge.y
        height: Math.max(0, Math.min(Math.round(360 * page.u), logBlock.floor - Math.round(32 * page.u) - y))

        Rectangle {
            anchors.fill: parent
            color: Lithic.alpha(Lithic.ground, 0.72)
            border.width: 1
            border.color: Lithic.vein
        }

        Flickable {
            id: logScroll
            anchors.fill: parent
            anchors.margins: Math.round(12 * page.u)
            contentWidth: width
            contentHeight: logText.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            onContentHeightChanged: contentY = Math.max(0, contentHeight - height)

            Label {
                id: logText
                width: logScroll.width
                text: page.logTail.join("\n")
                typeRole: "mono"
                inkRole: "fg2"
                font.pixelSize: Math.max(8, Math.round(10 * page.u))
                wrapMode: Text.WrapAnywhere
                elide: Text.ElideNone
                lineHeightMode: Text.ProportionalHeight
                lineHeight: 1.4
            }
        }
    }

    // four corner brackets round a rect, 1.25u, on whole pixels
    component Brackets: Item {
        id: brackets

        property real unit: 1
        property color tone: Lithic.fg2
        readonly property real arm: Math.round(12 * brackets.unit)
        readonly property real stroke: Math.max(1, Math.round(1.25 * brackets.unit))

        Repeater {
            model: 4

            Item {
                id: corner
                required property int index
                readonly property bool atRight: corner.index === 1 || corner.index === 2
                readonly property bool atBottom: corner.index >= 2
                x: corner.atRight ? brackets.width - brackets.arm : 0
                y: corner.atBottom ? brackets.height - brackets.arm : 0
                width: brackets.arm
                height: brackets.arm

                Rectangle {
                    y: corner.atBottom ? corner.height - brackets.stroke : 0
                    width: corner.width
                    height: brackets.stroke
                    color: brackets.tone
                }
                Rectangle {
                    x: corner.atRight ? corner.width - brackets.stroke : 0
                    width: brackets.stroke
                    height: corner.height
                    color: brackets.tone
                }
            }
        }
    }
}
