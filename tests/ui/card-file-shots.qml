pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "components/about" as About

// Pictures of the receiving side (binder with card files, a card file's page) and the author's
// side (the QR screen), drawn offscreen from a real card file made and added by the real ryoku-hub.
ShellRoot {
    id: probe
    readonly property string dir: Quickshell.env("CARD_PROBE_DIR")
    readonly property string shots: Quickshell.env("CARD_PROBE_SHOTS")
    property var made: ({})
    property bool step2: false

    function read(path) {
        const x = new XMLHttpRequest();
        x.open("GET", "file://" + path, false);
        x.send();
        return x.responseText;
    }
    function shot(item, name) { item.grabToImage(r => r.saveToFile(probe.shots + "/" + name + ".png")); }
    function fail(m) { console.error("CARD-SHOTS-FAIL " + m); Qt.exit(1); }

    FloatingWindow {
        visible: true
        implicitWidth: 1100
        implicitHeight: 760
        Item {
            id: host
            anchors.fill: parent
            readonly property Item overlayItem: host
            function confirm(options, done) { done(); }
            Rectangle { anchors.fill: parent; color: Lithic.ground }
            About.Binder { id: binder; hub: host }
        }
    }
    FloatingWindow {
        visible: true
        implicitWidth: 620
        implicitHeight: 1500
        Item {
            id: authorSide
            anchors.fill: parent
            Rectangle { anchors.fill: parent; color: Lithic.stone1 }
            Flickable {
                anchors.fill: parent
                anchors.margins: 20
                contentHeight: share.implicitHeight
                clip: true
                About.CardFileMake { id: share; width: parent.width; projectId: "0123456789ab"; projectName: "Night Fox" }
            }
        }
    }

    Timer {
        id: t1
        interval: 1200
        running: true
        onTriggered: { binder.open(""); t2.start(); }
    }
    Timer {
        id: t2
        interval: 3500
        onTriggered: {
            if (binder.entries.length < 1) probe.fail("the binder lists no card file");
            const sealed = binder.entries.filter(e => e.sealed === true);
            if (sealed.length < 1) probe.fail("no sealed entry");
            probe.shot(host, "binder");
            t2b.start();
        }
    }
    Timer {
        id: t2b
        interval: 800
        onTriggered: {
            binder.show(binder.entries.filter(e => e.sealed === true)[0], false);
            t3.start();
        }
    }
    Timer {
        id: t3
        interval: 1500
        onTriggered: {
            probe.shot(host, "binder-card");
            const m = JSON.parse(probe.read(probe.dir + "/make.json"));
            share.made = m;
            share.qrText = m.qr;
            share.qrShown = probe.dir + "/qr.png";
            t4.start();
        }
    }
    Timer {
        id: t4
        interval: 1200
        onTriggered: {
            probe.shot(authorSide, "make-qr");
            t5.start();
        }
    }
    Timer {
        id: t5
        interval: 1200
        onTriggered: { console.log("CARD-SHOTS-DONE"); Qt.quit(); }
    }
}
