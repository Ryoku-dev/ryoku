pragma Singleton
import QtQuick
import QtQml.Models
import Quickshell
import Quickshell.Io
import "lib/events.js" as Model
import "lib/ics.js" as Ics

// Local calendar events, persisted as a plain JSON array at
// ~/.local/state/ryoku/events.json. The in-memory `events` is the source of
// truth: add/remove mutate it and write the file. The file is WATCHED so an
// edit made on the desktop calendar widget (a separate process sharing this
// one file, no IPC between them) shows here without a restart. atomicWrites
// means our own setText lands as a rename, and reloadEvents runs on the
// resulting onLoaded (after the buffer refreshes), so re-reading our own write
// is idempotent, not a stale read. All logic lives in lib/events.js so the
// model is unit-tested under node; this singleton is the thin Quickshell
// wrapper (persistence + reactive `events`).
//
// Subscribed calendars (lib/ics.js) sit beside them, read-only: the links are
// kept in calendar-links.json and each one is cached, so they show offline.
Singleton {
    id: root

    readonly property string stateDir: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku"

    property var localEvents: []
    property var subscribed: []
    readonly property var events: root.localEvents.concat(root.subscribed)
    property int nextId: 1

    property var links: []
    property var failedLinks: ({})
    property var pending: []

    function reloadEvents() {
        var arr = Model.parse(file.text());
        root.nextId = Model.nextIdFrom(arr);
        root.localEvents = arr;
    }

    function persist() {
        file.setText(JSON.stringify(root.localEvents));
    }

    function forDate(dateStr) { return Model.forDate(root.events, dateStr); }
    function hasEvents(dateStr) { return Model.hasEvents(root.events, dateStr); }

    function add(date, endDate, time, endTime, text) {
        root.localEvents = Model.add(root.localEvents, root.nextId, {
            date: date, endDate: endDate, time: time, endTime: endTime, text: text
        });
        root.nextId += 1;
        root.persist();
    }

    // Add from one typed line, splitting an optional leading HH:MM start time.
    // Returns false (and adds nothing) when the line has no text.
    function addEntry(date, raw) {
        var p = Model.parseEntry(raw);
        if (p.text.length === 0)
            return false;
        root.add(date, "", p.time, "", p.text);
        return true;
    }

    function remove(id) {
        root.localEvents = Model.remove(root.localEvents, id);
        root.persist();
    }

    // false when the text is not a web link or is already subscribed.
    function addLink(raw) {
        var url = Ics.normalizeUrl(raw);
        if (!url || root.links.indexOf(url) >= 0)
            return false;
        root.links = root.links.concat([url]);
        root.saveLinks();
        root.refresh();
        return true;
    }

    function removeLink(url) {
        root.links = root.links.filter(function (l) { return l !== url; });
        root.saveLinks();
        Quickshell.execDetached(["rm", "-f", root.cachePath(url)]);
    }

    function saveLinks() {
        if (saver.running) {
            saver.again = true;
            return;
        }
        saver.stdinEnabled = true;
        saver.running = true;
    }

    function linkName(url) {
        return Ics.hostName(url);
    }

    function cachePath(url) {
        var hash = 5381;
        for (var i = 0; i < url.length; i++)
            hash = ((hash << 5) + hash + url.charCodeAt(i)) | 0;
        return root.stateDir + "/calendar-" + (hash >>> 0).toString(16) + ".ics";
    }

    function rebuild() {
        var all = [];
        for (var i = 0; i < caches.count; i++) {
            var cache = caches.objectAt(i);
            if (cache)
                all = all.concat(cache.parsed);
        }
        root.subscribed = all;
    }

    function refresh() {
        root.pending = root.links.slice();
        root.fetchNext();
    }

    function fetchNext() {
        if (fetch.running || root.pending.length === 0)
            return;
        fetch.url = root.pending[0];
        root.pending = root.pending.slice(1);
        fetch.stdinEnabled = true;
        fetch.running = true;
    }

    // The state dir may not exist on a fresh profile; create it before the first
    // persist so setText doesn't fail silently into a dropped event.
    Process {
        command: ["mkdir", "-p", root.stateDir]
        running: true
    }

    Timer {
        interval: 15 * 60 * 1000
        running: root.links.length > 0
        repeat: true
        triggeredOnStart: true
        onTriggered: root.refresh()
    }

    // the link goes through stdin so it never shows in the process list, and a
    // sign-in page or a failed download never replaces the last good copy.
    Process {
        id: fetch
        property string url: ""
        command: ["sh", "-c",
            "umask 077; t=\"$1.$$\"; curl -fsSLg --proto =https,http --max-time 30 --max-filesize 10485760 -o \"$t\" -K - "
            + "&& grep -q BEGIN:VCALENDAR \"$t\" && mv \"$t\" \"$1\" || { rm -f \"$t\"; exit 1; }",
            "sh", root.cachePath(fetch.url)]
        onStarted: {
            fetch.write("url = \"" + fetch.url + "\"\n");
            fetch.stdinEnabled = false;
        }
        onExited: code => {
            var failed = Object.assign({}, root.failedLinks);
            failed[fetch.url] = code !== 0;
            root.failedLinks = failed;
            if (root.links.indexOf(fetch.url) < 0)
                Quickshell.execDetached(["rm", "-f", root.cachePath(fetch.url)]);
            Qt.callLater(root.fetchNext);
        }
    }

    // the links are secrets, so the file is born private (FileView cannot set a
    // mode) and they travel on stdin.
    Process {
        id: saver
        property bool again: false
        command: ["sh", "-c",
            "umask 077; mkdir -p \"${1%/*}\" && cat > \"$1.$$\" && mv \"$1.$$\" \"$1\"",
            "sh", linksFile.path]
        onStarted: {
            saver.write(JSON.stringify(root.links));
            saver.stdinEnabled = false;
        }
        onExited: {
            if (!saver.again)
                return;
            saver.again = false;
            Qt.callLater(root.saveLinks);
        }
    }

    Instantiator {
        id: caches
        model: root.links
        delegate: FileView {
            required property string modelData
            property var parsed: []
            property string seen: ""
            path: root.cachePath(modelData)
            watchChanges: true
            printErrors: false
            onFileChanged: reload()
            onLoaded: {
                // parsing costs the shell a pause, so an unchanged copy is left alone.
                var year = new Date().getFullYear();
                // Google stamps every download with the current time.
                var next = year + "\n" + text().replace(/^DTSTAMP[:;].*$/gm, "");
                if (next === seen)
                    return;
                seen = next;
                parsed = Ics.parse(text(), (year - 1) + "-01-01", (year + 2) + "-12-31");
                root.rebuild();
            }
        }
        onObjectRemoved: Qt.callLater(root.rebuild)
    }

    FileView {
        id: linksFile
        path: root.stateDir + "/calendar-links.json"
        blockLoading: true
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            // a save still on its way must not be undone by the old copy.
            if (saver.running || saver.again)
                return;
            var next = Model.parse(linksFile.text());
            if (JSON.stringify(next) !== JSON.stringify(root.links))
                root.links = next;
        }
    }

    FileView {
        id: file
        path: root.stateDir + "/events.json"
        blockLoading: true
        watchChanges: true
        atomicWrites: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: root.reloadEvents()
        onLoadFailed: root.reloadEvents()
    }
}
