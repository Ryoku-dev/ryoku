pragma ComponentBehavior: Bound

import QtQuick
import QtTest as Testing
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "components/about" as About

// The warning sheet for a received card file, run with the real timings (5 s wait, 1.5 s hold),
// and the add flow around it against a stand-in ryoku-hub.
ShellRoot {
    id: probe

    readonly property string dir: Quickshell.env("CARD_PROBE_DIR")
    readonly property string shots: Quickshell.env("CARD_PROBE_SHOTS")
    property var fixture: ({})
    property int accepted: 0
    property int cancelled: 0
    property var older: null

    function fail(name) { console.error("CARD-FILE-FAIL " + name); Qt.exit(1); }
    function check(value, name) { if (!value) probe.fail(name); }
    function find(item, test) {
        if (test(item))
            return item;
        for (const child of item.children) {
            const got = probe.find(child, test);
            if (got)
                return got;
        }
        return null;
    }
    function named(root, name) {
        const it = probe.find(root, i => i.objectName === name);
        probe.check(it, "missing " + name);
        return it;
    }
    function read(path) {
        const x = new XMLHttpRequest();
        x.open("GET", "file://" + path, false);
        x.send();
        return x.responseText;
    }
    function shot(name) {
        if (probe.shots === "")
            return;
        stage.grabToImage(r => r.saveToFile(probe.shots + "/" + name + ".png"));
    }

    FloatingWindow {
        visible: true
        implicitWidth: 980
        implicitHeight: 860
        Item {
            id: stage
            anchors.fill: parent
            Rectangle { anchors.fill: parent; color: Lithic.ground }
            Testing.TestEvent { id: events }
            TextInput { id: elsewhere; objectName: "elsewhere"; width: 10; height: 10 }
            About.CardFileSheet {
                id: sheet
                anchors.fill: parent
                needWindow: false
                visible: false
                onAccept: allowOlder => { probe.accepted++; probe.older = allowOlder; }
                onCancel: probe.cancelled++
            }
            About.CardFileOpen {
                id: opener
                anchors.fill: parent
                onAdded: reply => probe.added = reply
            }
        }
    }
    property var added: null

    // each step runs after its delay; a step may return nothing
    property int at: 0
    property var plan: [
        // 0: a card that passes, with warnings
        [100, () => { sheet.report = probe.fixture.good; sheet.visible = true; }],
        [700, () => {
            probe.check(sheet.activeFocus && probe.named(sheet, "cancelButton").activeFocus, "focus starts on Cancel");
            probe.check(sheet.phase === "wait" && sheet.secondsLeft === 5, "five second wait, got " + sheet.phase + " " + sheet.secondsLeft);
            probe.check(!sheet.refused && probe.named(sheet, "addButton").visible, "Add is shown for a card that passed");
            probe.check(sheet.authorKey.split(" ").length === 8, "author key in 8 groups");
            probe.shot("sheet-wait");
        }],
        // losing focus restarts the wait
        [1800, () => { probe.check(sheet.secondsLeft <= 4, "the countdown runs: " + sheet.secondsLeft); elsewhere.forceActiveFocus(); }],
        [300, () => { probe.check(!sheet.lit && sheet.secondsLeft === 5, "losing focus restarts the wait: " + sheet.secondsLeft); sheet.forceActiveFocus(); }],
        [500, () => { probe.check(sheet.lit && sheet.secondsLeft >= 4, "focus back, counting again: " + sheet.secondsLeft); }],
        // Add does nothing while the wait runs
        [100, () => { sheet.holdDown("pointer", false); }],
        [1700, () => { probe.check(probe.accepted === 0, "a press during the wait must not add"); sheet.holdUp("pointer", false); }],
        [3300, () => { probe.check(sheet.phase === "hold", "the wait is over: " + sheet.phase); probe.shot("sheet-ready"); }],
        // a short hold adds nothing
        [100, () => { sheet.holdDown("pointer", false); }],
        [500, () => { probe.check(sheet.held > 0.2 && sheet.held < 0.6, "the hold fills: " + sheet.held); probe.shot("sheet-holding"); }],
        [300, () => { sheet.holdUp("pointer", false); }],
        [1800, () => { probe.check(probe.accepted === 0, "a 0.5 s hold must not add"); }],
        // a held key repeats: the repeats are not new presses and their releases do not cancel
        [100, () => { sheet.holdDown("key:32", false); sheet.holdDown("key:32", true); }],
        [400, () => { sheet.holdUp("key:32", true); sheet.holdDown("key:32", true); }],
        [1300, () => { probe.check(probe.accepted === 1 && probe.older === false, "a key held 1.5 s adds once: " + probe.accepted); sheet.holdUp("key:32", false); }],
        [400, () => { probe.check(probe.accepted === 1, "adds once, not twice"); sheet.error = "The disk is full"; }],
        [100, () => { probe.check(sheet.phase === "wait", "an add that failed can be tried again, wait included: " + sheet.phase); sheet.error = ""; }],
        // Escape cancels
        [100, () => { events.keyClick(Qt.Key_Escape, Qt.NoModifier, 0); }],
        [200, () => { probe.check(probe.cancelled === 1, "Escape cancels: " + probe.cancelled); sheet.visible = false; }],

        // 1: a card that failed a check
        [100, () => { sheet.report = probe.fixture.fail; sheet.visible = true; }],
        [700, () => {
            probe.check(sheet.refused && !probe.named(sheet, "addButton").visible, "a failing card has no Add");
            probe.check(probe.named(sheet, "cancelButton").visible, "a failing card still has Cancel");
            probe.shot("sheet-fail");
        }],
        [100, () => { sheet.visible = false; }],

        // 2: an older version needs its own tick
        [100, () => { probe.accepted = 0; sheet.report = probe.fixture.older; sheet.visible = true; }],
        [5800, () => {
            probe.check(sheet.older && sheet.phase === "older", "older card waits for its tick: " + sheet.phase);
            probe.shot("sheet-older");
            sheet.holdDown("pointer", false);
        }],
        [1700, () => { probe.check(probe.accepted === 0, "no add before the tick"); sheet.holdUp("pointer", false); probe.named(sheet, "olderTick").checked = true; }],
        [200, () => { probe.check(sheet.phase === "hold", "the tick opens Add: " + sheet.phase); sheet.holdDown("pointer", false); }],
        [1700, () => { probe.check(probe.accepted === 1 && probe.older === true, "older card added with allowOlder"); sheet.holdUp("pointer", false); sheet.visible = false; }],

        // 3: the whole flow against a stand-in ryoku-hub
        [100, () => { opener.begin("/home/card.ryocard"); }],
        [400, () => { probe.check(opener.step === "qr", "asks for the QR"); probe.shot("qr-step"); opener.scan(); }],
        [1500, () => { probe.check(opener.step === "sheet", "the sheet follows the check: " + opener.step + " " + opener.error); }],
        [5600, () => { probe.check(sheet.visible === false && opener.report, "the opener has its own sheet"); const s = probe.find(opener, i => i.objectName === "addButton"); probe.check(s, "opener sheet"); }],
        [100, () => {
            // find the CardFileSheet inside the opener
            const s = probe.find(opener, i => i.objectName === "addButton");
            let p = s;
            while (p && !("holdDown" in p)) p = p.parent;
            probe.check(p, "sheet found in opener");
            p.holdDown("pointer", false);
        }],
        [1800, () => { probe.check(probe.added && probe.added.cardId === "1fdd1c6f81af6ace", "the card was added: " + JSON.stringify(probe.added)); probe.check(opener.step === "" && opener.qr === "", "the QR is forgotten"); }],
        [100, () => {
            const log = probe.read(probe.dir + "/hub.log");
            probe.check(log.indexOf("cardfile accept --hash 9f2c") >= 0, "accept got the hash the check printed: " + log);
            probe.check(log.indexOf("ryocard:2:") < 0 || log.indexOf("stdin:ryocard:2:") >= 0, "QR text only on stdin: " + log);
            probe.check(!/argv:.*ryocard:2:/.test(log), "QR text in argv: " + log);
            console.log("CARD-FILE-PASS sheet");
            Qt.quit();
        }]
    ]

    Timer {
        id: runner
        interval: 100
        onTriggered: {
            if (probe.at >= probe.plan.length)
                return;
            const step = probe.plan[probe.at++];
            try { step[1](); }
            catch (err) { console.error("CARD-FILE-FAIL " + err, err.stack); Qt.exit(1); return; }
            if (probe.at < probe.plan.length) {
                runner.interval = probe.plan[probe.at][0];
                runner.restart();
            }
        }
    }
    Component.onCompleted: {
        probe.fixture = JSON.parse(probe.read(probe.dir + "/card-file-fixture.json"));
        runner.start();
    }
}
