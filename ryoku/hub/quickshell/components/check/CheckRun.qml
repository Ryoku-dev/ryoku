import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"

// the last `ryoku doctor` run, and the one this page starts: `--events` streams each
// check as it goes and asks for the password here when a repair needs it. Doctor keeps
// its own result file, so a run from a terminal or an update shows up too
Item {
    id: run

    property var findings: []
    property double at: 0
    property double took: 0
    property bool loaded: false
    readonly property var open: run.findings.filter(f => f.status === "fail" || f.status === "warn" || f.status === "todo")
        .sort((a, b) => run.weight(a) - run.weight(b))
    readonly property var repairable: run.open.filter(f => f.status === "todo")
    readonly property var ignored: run.findings.filter(f => f.status === "dismissed")
    readonly property var quiet: run.findings.filter(f => f.status === "ok" || f.status === "note" || f.status === "fixed")
    function weight(f) {
        return { fail: 0, todo: 1, warn: 2 }[f.status];
    }

    property bool running: false
    property bool repairing: false
    property var targets: []
    property int total: 0
    property int step: 0
    property string current: ""
    property string currentName: ""
    property string line: ""
    property bool asking: false
    property bool refused: false
    property string error: ""
    // what the last repair came to, until the next run
    property int repaired: 0
    property int remaining: 0

    function check() {
        run.start(["--check"], []);
    }
    function repair(ids) {
        run.start([], ids);
    }

    function start(flags, ids) {
        if (run.running)
            return;
        run.repairing = flags.length === 0;
        run.targets = ids;
        run.total = run.step = run.repaired = run.remaining = 0;
        run.current = run.currentName = run.line = run.error = "";
        run.asking = run.refused = false;
        run.running = true;
        proc.ended = false;
        proc.command = ["ryoku", "doctor", "--events"].concat(flags, ...ids.map(id => ["--only", id]));
        proc.running = true;
    }

    // the password goes to the waiting repair on stdin, never on a command line;
    // an empty line declines it, and the repair ends with sudo's own refusal
    function answer(password) {
        run.asking = false;
        proc.write(password + "\n");
    }

    function take(text) {
        var e;
        try {
            e = JSON.parse(text);
        } catch (err) {
            return;
        }
        switch (e.event) {
        case "start":
            run.total = e.total || 0;
            break;
        case "checking":
            run.step = e.at || 0;
            run.current = e.id || "";
            run.currentName = e.name || "";
            run.line = "";
            break;
        case "finding":
            if (run.repairing) {
                if (e.finding.status === "fixed" || e.finding.status === "ok")
                    run.repaired++;
                else
                    run.remaining++;
            }
            break;
        case "line":
            run.line = e.text || "";
            break;
        case "password":
            run.refused = e.again === true;
            run.asking = true;
            break;
        case "done":
            proc.ended = true;
            run.error = e.text || "";
            break;
        }
    }

    Process {
        id: proc
        property bool ended: false
        environment: Spawn.env
        stdinEnabled: true
        stdout: SplitParser { onRead: data => run.take(data) }
        stderr: StdioCollector { id: said }
        // covers a program that could not start, which reports no exit
        onRunningChanged: {
            if (proc.running)
                return;
            run.running = run.asking = false;
            run.current = run.currentName = run.line = "";
            if (!proc.ended)
                run.error = said.text.indexOf("--events") >= 0 ? I18n.tr("This page needs a newer Ryoku. Update Ryoku, then try again.")
                    : I18n.tr("The check stopped before it finished. Run ryoku doctor in a terminal to see why.");
            file.reload();
        }
    }

    // Ignore and Show again; doctor rewrites the one finding in its result file
    function ignore(id, on) {
        Changes.run(["ryoku", "doctor", on ? "--dismiss" : "--restore", id], function (ok, out, err) {
            run.error = ok ? "" : String(err).trim().split("\n").pop().replace(/^ryoku: /, "");
            file.reload();
        }, { timeout: 30000, env: Spawn.env });
    }

    FileView {
        id: file
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/ryoku/doctor.json"
        watchChanges: true
        printErrors: false
        onFileChanged: file.reload()
        onLoaded: {
            try {
                var saved = JSON.parse(file.text());
                run.findings = saved.findings || [];
                run.at = saved.at || 0;
                run.took = saved.took || 0;
            } catch (e) {
                run.findings = [];
            }
            run.loaded = true;
        }
        onLoadFailed: run.loaded = true
    }
}
