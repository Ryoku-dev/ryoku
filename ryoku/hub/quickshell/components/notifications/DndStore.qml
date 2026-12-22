import QtQuick
import Quickshell
import Quickshell.Io
import "../../Singletons"

// Do Not Disturb as the Changes store "dnd": the shell owns it (services/Flags.qml), keeps it in
// flags.json and is asked over its own IPC, so quick settings and Settings never disagree
QtObject {
    id: store

    property bool on: false

    function read(key) {
        return key === "on" ? store.on : undefined;
    }
    function write(key, value, done) {
        Changes.run(["ryoku-shell", "ipc", "call", "dnd", "set", value === true ? "on" : "off"],
                    (ok, out, err) => done(ok, err.trim()), { timeout: 10000 });
    }

    property FileView file: FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku/flags.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            try {
                store.on = JSON.parse(text()).dnd === true;
            } catch (e) {
                return;
            }
            Changes.touch();
        }
    }

    Component.onCompleted: Changes.registerStore("dnd", store)
}
