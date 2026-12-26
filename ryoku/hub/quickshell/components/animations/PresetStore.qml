import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"

// the window manager's animation style as a Changes store: a file the backend
// writes, after which it reloads the window manager
QtObject {
    id: store

    property var preset: undefined
    property bool switching: false

    function read(key) {
        return key === "preset" ? store.preset : undefined;
    }

    function write(key, v, done) {
        if (key !== "preset") {
            done(false, "");
            return;
        }
        if (store.switching) {
            done(false, I18n.tr("Another animation style is still being applied. Try again when it finishes."));
            return;
        }
        var before = store.preset;
        store.preset = String(v);
        store.switching = true;
        Changes.touch();
        // a reload that hangs ends as a failure after 10 s, so the picker never waits forever
        Changes.run(["ryoku-hub", "desktop", "anim-preset", String(v)], function (ok, out, err, code) {
            store.switching = false;
            var leaves = Changes.stores["anim-leaves"];
            if (ok && leaves)
                leaves.refresh();
            // the control shows what really applied, even when the re-read cannot run
            if (!ok) {
                store.preset = before;
                Changes.touch();
            }
            done(ok, ok ? "" : code === -1 ? err : I18n.tr("The animation style did not apply. Try again, or pick another style."));
            store.reread();
        }, { timeout: 10000 });
    }

    function reread(key, done) {
        if (done) {
            Changes.run(store.getProc.command, function (ok, out) {
                done(ok && store.take(out));
            }, { timeout: 10000 });
            return;
        }
        store.getProc.running = false;
        store.getProc.running = true;
    }

    function take(out) {
        try {
            store.preset = String(JSON.parse(out).preset || "ryoku");
        } catch (e) {
            store.preset = undefined;
        }
        Changes.touch();
        return store.preset !== undefined;
    }

    property Process getProc: Process {
        command: ["ryoku-hub", "desktop", "anim-preset"]
        running: true
        stdout: StdioCollector {
            onStreamFinished: store.take(this.text)
        }
    }

    Component.onCompleted: Changes.registerStore("animations", store)
}
