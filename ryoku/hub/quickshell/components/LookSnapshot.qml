import QtQuick
import Quickshell
import Quickshell.Io
import "../Singletons"
import "shells/presets.js" as Presets

// the snapshot of the user's own look a theme apply takes before it changes anything
// (ryostore look-apply); it stays until "Restore my previous look" puts it back or the
// user chooses their own colours, light or dark, or fonts in Appearance. Read only while a
// page that shows it is open
FileView {
    id: file

    property var snapshot: null
    readonly property bool present: Presets.restoreShown(file.snapshot)
    // the Appearance page this view sits on: a takeover choice made there by hand forgets the snapshot
    property string takeoverPage: ""
    property bool forgetting: false

    // the user has taken their look over: the kept one goes, without being put back
    function forget() {
        if (file.forgetting || !file.present)
            return;
        file.forgetting = true;
        Changes.run(["ryostore", "internal", "look-forget"], function () {
            file.forgetting = false;
            file.reload();
        }, { timeout: 60000 });
    }

    property Connections takeover: Connections {
        target: Changes
        enabled: file.takeoverPage !== ""
        function onAnnounced(entry) {
            if (!entry || entry.page !== file.takeoverPage)
                return;
            var binds = Array.isArray(entry.parts) ? entry.parts.map(p => p.bind) : [entry.bind];
            if (Presets.takesOver(entry.page, binds.map(b => Changes.keyOf(b))))
                file.forget();
        }
    }

    path: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state"))
        + "/ryoku/store/look-restore.json"
    watchChanges: true
    printErrors: false
    onFileChanged: reload()
    onLoaded: file.snapshot = Presets.snapshot(text())
    onLoadFailed: file.snapshot = null
}
