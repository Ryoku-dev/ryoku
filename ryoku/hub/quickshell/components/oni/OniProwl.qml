pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Column {
    id: root
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s2

    property var report: null
    property bool loaded: false
    property bool busy: false
    property string error: ""

    readonly property bool available: root.report && root.report.available === true
    readonly property var projects: root.report && Array.isArray(root.report.projects) ? root.report.projects : []
    readonly property var savings: root.report && root.report.savings ? root.report.savings : null

    function fmtTokens(n) {
        var v = Number(n || 0);
        if (v >= 1000000)
            return (v / 1000000).toFixed(1) + "M";
        if (v >= 1000)
            return (v / 1000).toFixed(1) + "k";
        return String(Math.round(v));
    }

    function summary() {
        if (root.busy && !root.loaded)
            return I18n.tr("Checking code intelligence…");
        if (root.error !== "")
            return root.error;
        if (!root.loaded)
            return I18n.tr("Code intelligence status is unavailable.");
        if (!root.report.enabled)
            return I18n.tr("Oni is off. Turn Oni on above to index your projects with Prowl and track tokens saved.");
        if (!root.available)
            return I18n.tr("Prowl is not installed. Install Prowl to let Oni index your projects and track the tokens it saves.");
        if (root.projects.length === 0)
            return I18n.tr("Oni indexes the projects your harness works in. None have been opened with Oni active yet.");
        var saved = root.savings ? root.savings.saved_tokens : 0;
        var queries = root.savings ? root.savings.queries : 0;
        return I18n.tr("%1 tokens saved over %2 queries across %3 projects.")
            .arg(root.fmtTokens(saved))
            .arg(String(queries))
            .arg(String(root.projects.length));
    }

    function projectDetail(p) {
        if (p.error)
            return String(p.error);
        var st = p.status || {};
        var counts = st.counts || {};
        var sem = st.semantic || {};
        var sav = st.savings || {};
        var state = sem.complete ? I18n.tr("indexed") : I18n.tr("indexing");
        return I18n.tr("%1 files · %2 symbols · %3 · %4 tokens saved")
            .arg(String(counts.files || 0))
            .arg(String(counts.symbols || 0))
            .arg(state)
            .arg(root.fmtTokens(sav.saved_tokens));
    }

    function refresh() {
        if (root.busy)
            return;
        root.busy = true;
        var p = worker.createObject(root);
        p.running = true;
    }

    function finished(out, ok) {
        root.busy = false;
        if (!ok) {
            root.error = I18n.tr("Could not read code intelligence status.");
            return;
        }
        try {
            var value = JSON.parse(out);
            if (!value || typeof value !== "object")
                throw new Error("invalid");
            root.report = value;
            root.loaded = true;
            root.error = "";
        } catch (e) {
            root.error = I18n.tr("Oni returned an invalid code intelligence report.");
        }
    }

    onVisibleChanged: if (visible) root.refresh()
    Component.onCompleted: root.refresh()

    property Component worker: Component {
        Process {
            id: proc
            property bool started: false
            property bool finishedOnce: false
            command: ["ryoku-oni", "prowl"]
            stdout: StdioCollector { id: output }
            stderr: StdioCollector { id: errors }
            onStarted: { started = true; deadline.start(); }
            function finish(ok) {
                if (finishedOnce) return;
                finishedOnce = true;
                deadline.stop();
                root.finished(output.text, ok);
                destroy();
            }
            onExited: (code, status) => finish(code === 0)
            onRunningChanged: if (!running && !started) finish(false)
            property Timer deadline: Timer {
                interval: 15000
                onTriggered: { proc.running = false; proc.finish(false); }
            }
        }
    }

    Label {
        width: parent.width
        text: I18n.tr("While Oni is active, your harness answers questions about a codebase from Prowl's index instead of re-reading whole files. Oni keeps each project indexed and reports the tokens saved.")
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    SettingRow {
        width: parent.width
        title: I18n.tr("Code intelligence")
        detail: root.summary()
        Plaque {
            small: true
            kind: "line"
            text: I18n.tr("Refresh")
            enabled: !root.busy
            onClicked: root.refresh()
        }
    }
    Repeater {
        model: root.available ? root.projects : []
        delegate: SettingRow {
            id: row
            required property var modelData
            width: root.width
            title: String(row.modelData.name || row.modelData.root || "")
            detail: root.projectDetail(row.modelData)
        }
    }
}
