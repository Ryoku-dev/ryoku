pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "lib/pluginbuilds.js" as Model

// A plugin is built against one window-manager ABI; when a update moves the
// compositor on, every plugin goes stale and silently stops loading. The window
// manager compares the built and running ABIs and answers `plugins pending`;
// this asks it on a timer and says so once per compositor version, with a way
// to the page that rebuilds them. Settings reads the same answer for Home.
Singleton {
    id: root

    readonly property string stateDir: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku"
    readonly property string stateFile: root.stateDir + "/plugin-builds.json"

    // the last answer, as the window manager wrote it: {pending, compositor, plugins}
    property var pending: ({ pending: false, compositor: "", plugins: [] })
    readonly property bool any: root.pending.pending === true
    readonly property var fragments: root.pending.plugins || []
    // the signature last announced, so a shell restart does not repeat the toast
    property string notified: ""

    // the window manager only offers plugins when it has them; a compositor
    // without that capability never asks
    readonly property bool available: Wm.caps.plugins === true

    function check() {
        if (!root.available || probe.running)
            return;
        probe.running = true;
    }

    // An ignored notice keeps notify-send --wait alive. That waiter only
    // listens for its button. A different stale set stops it and posts again.
    property bool replacing: false

    function announce() {
        const action = Model.announceAction(notifier.running, root.notified, root.pending);
        if (action === "skip" || root.replacing)
            return;
        if (action === "replace") {
            root.replacing = true;
            notifier.running = false;
            return;
        }
        root.postNotice();
    }

    function postNotice() {
        const names = Model.names(root.fragments);
        const one = root.fragments.length === 1;
        const missing = (root.pending.missing || []).join(", ");
        const title = root.pending.canBuild === false
            ? I18n.tr("Window manager plugins need build tools")
            : I18n.tr("Window manager plugins need a rebuild");
        const said = String(root.pending.detail || "");
        const body = root.pending.canBuild === false
            ? I18n.tr("%1 no longer loads, and this computer is missing %2, so it cannot be rebuilt here.").arg(names).arg(missing || I18n.tr("the build tools"))
            : said !== ""
            ? I18n.tr(said).arg(names)
            : one
            ? I18n.tr("%1 was built for an earlier window manager, so it no longer loads. Rebuild it to bring it back.").arg(names)
            : I18n.tr("%1 were built for an earlier window manager, so they no longer load. Rebuild them to bring them back.").arg(names);
        notifier.want = Model.signature(root.pending);
        notifier.command = ["notify-send", "--app-name=Ryoku", "--icon=applications-system", "--wait",
            "--action=open=" + I18n.tr("Open Window Manager"), title, body];
        notifier.running = true;
    }

    function remember(signature) {
        root.notified = String(signature || "");
        state.setText(JSON.stringify({ signature: root.notified }));
    }

    // the state dir may not exist on a fresh profile
    Process {
        command: ["mkdir", "-p", root.stateDir]
        running: true
    }

    FileView {
        id: state
        path: root.stateFile
        blockLoading: true
        atomicWrites: true
        printErrors: false
        onLoaded: {
            try {
                root.notified = String(JSON.parse(text()).signature || "");
            } catch (e) {
                root.notified = "";
            }
        }
        onLoadFailed: root.notified = ""
    }

    Process {
        id: probe
        command: ["ryoku-hub", "desktop", "plugins", "pending"]
        stdout: StdioCollector {
            id: probeOut
            onStreamFinished: {
                const answer = probeOut.text.trim();
                if (answer.length === 0)
                    return;
                try {
                    const value = JSON.parse(answer);
                    if (!value || typeof value !== "object")
                        return;
                    root.pending = value;
                } catch (e) {
                    // a failed probe leaves the last answer; the next tick asks again
                    return;
                }
                if (root.any) {
                    root.announce();
                    return;
                }
                // rebuilt, or the plugin turned off: a later stale set speaks again
                if (root.notified !== "")
                    root.remember("");
            }
        }
    }

    Process {
        id: notifier
        property string want: ""
        command: []
        stdout: StdioCollector {
            id: notifierOut
        }
        // remembered when the notice is posted, so ignoring it or ending the
        // session does not show the same one again. --wait still reports the button
        onStarted: root.remember(notifier.want)
        onExited: {
            if (notifierOut.text.trim() === "open")
                Quickshell.execDetached(["ryoku-shell", "hub", "open", "window-manager/plugins-rebuild"]);
            if (!root.replacing)
                return;
            root.replacing = false;
            if (Model.shouldNotify(root.notified, root.pending))
                root.postNotice();
        }
    }

    // the first answer shortly after the shell comes up, then rarely: a rebuild
    // is the user's to start, and the roster itself is cheap to read
    Timer {
        interval: 25000
        running: true
        onTriggered: root.check()
    }
    Timer {
        interval: 15 * 60 * 1000
        repeat: true
        running: true
        onTriggered: root.check()
    }
}
