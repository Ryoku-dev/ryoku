pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Packaged testing builds carry their number in the tag. A checkout has
// only the release version, so its branch and commit identify the build.
Singleton {
    id: root

    property string rawVersion: ""
    property string _branch: ""

    readonly property var _edition: root.parseVersion(root.rawVersion, root._branch)
    readonly property string editionIndex: root._edition.index
    readonly property string editionNumber: root._edition.number

    readonly property string editionSummary: {
        return root.editionNumber.length > 0
            ? root.editionIndex + " · " + root.editionNumber
            : root.editionIndex;
    }

    function parseVersion(text, branch) {
        const clean = (text || "").trim();
        const build = /\.dev\.(\d+)\+g[0-9a-f]{7,40}$/.exec(clean);
        if (build)
            return { index: I18n.tr("UNSTABLE"), number: build[1] };
        const source = /^unstable-dev(?: · ([0-9a-f]{7,40}))?$/.exec(branch || "");
        if (source)
            return { index: I18n.tr("UNSTABLE"), number: source[1] || "" };
        const dash = clean.indexOf("-");
        if (dash < 0)
            return { index: I18n.tr("STABLE"), number: "" };

        const prerelease = clean.slice(dash + 1).trim();
        const parts = prerelease.split(".");
        const tail = parts.length > 0 ? parts[parts.length - 1] : "";
        const head = parts.slice(0, -1).join(" ").trim();
        if (!/^\d+$/.test(tail) || head.length === 0)
            return { index: I18n.tr("STABLE"), number: "" };
        return { index: head.toUpperCase(), number: tail };
    }

    property bool _readAgain: false

    function refresh() {
        // a read already running may be hung: end it and start again once it has exited
        if (versionProc.running) {
            root._readAgain = true;
            versionProc.running = false;
            return;
        }
        versionProc.running = true;
        versionLimit.restart();
    }

    Process {
        id: versionProc
        command: ["sh", "-c", "ryoku version 2>/dev/null && exec ryoku version --branch 2>/dev/null"]
        stdout: StdioCollector {
            onStreamFinished: {
                const lines = this.text.trim().split("\n");
                if (lines[0]) {
                    root._branch = lines[1] || "";
                    root.rawVersion = lines[0];
                }
            }
        }
        onExited: {
            versionLimit.stop();
            if (root._readAgain) {
                root._readAgain = false;
                root.refresh();
            }
        }
    }

    // the CLI answers in milliseconds; a read that hangs is ended so a later refresh can run
    Timer {
        id: versionLimit
        interval: 10000
        onTriggered: versionProc.running = false
    }

    Component.onCompleted: refresh()
}
