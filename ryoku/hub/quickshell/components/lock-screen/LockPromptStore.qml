import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

// the lock screen's prompt choices as a Changes store: qylock/auth-retry and qylock/facelock
// each hold on or off, and the lock reads them each time it starts, so a change applies from
// the next lock. faceReady is the lock's own check for face unlock and an infrared camera
QtObject {
    id: store

    property bool known: false
    property bool retry: false
    property bool face: false
    property bool faceReady: false
    property int writesRunning: 0
    readonly property bool busy: store.writesRunning > 0
    readonly property var files: ({ retry: "auth-retry", face: "facelock" })

    function read(key) {
        return store.known && (key in store.files || key === "faceReady") ? store[key] : undefined;
    }

    function write(key, v, done) {
        store.writesRunning++;
        var was = store[key];
        store[key] = v === true;
        store.known = true;
        Changes.touch();
        var argv = ["sh", "-c", "d=\"${XDG_CONFIG_HOME:-$HOME/.config}/qylock\"; mkdir -p \"$d\" && printf '%s\\n' \"$1\" > \"$d/$2\"",
                    "sh", v === true ? "on" : "off", store.files[key]];
        Changes.run(argv, function (ok) {
            store.writesRunning--;
            if (!ok)
                store[key] = was;
            Changes.touch();
            done(ok, ok ? "" : I18n.tr("The setting could not be saved. Check that your config folder can be written, then press Retry."));
            store.load();
        }, { timeout: 10000 });
    }

    // what the files hold now; a missing file is off, the lock's own default. facelock is
    // read as strictly as lock.sh does, so the switch never shows on for a file it ignores
    function reread(key, done) {
        store.load(done);
    }

    function load(done) {
        // a write in flight holds the newest value already
        if (store.busy) {
            if (done)
                done(true);
            return;
        }
        var argv = ["sh", "-c", "d=\"${XDG_CONFIG_HOME:-$HOME/.config}/qylock\"; f=\"$d/auth-retry\"; [ -r \"$f\" ] && [ -f \"$f\" ] && [ \"$(head -c 64 -- \"$f\")\" = on ] && echo auth-retry; f=\"$d/facelock\"; [ -f \"$f\" ] && [ ! -L \"$f\" ] && printf 'on\\n' | cmp -s -- - \"$f\" && echo facelock; \"$HOME/.local/share/quickshell-lockscreen/face-ready.sh\" 2>/dev/null && echo ready; true"];
        Changes.run(argv, function (ok, out) {
            if (!ok) {
                if (done)
                    done(false);
                return;
            }
            var on = String(out || "").trim().split("\n");
            store.retry = on.indexOf("auth-retry") >= 0;
            store.face = on.indexOf("facelock") >= 0;
            store.faceReady = on.indexOf("ready") >= 0;
            store.known = true;
            Changes.touch();
            if (done)
                done(true);
        }, { timeout: 10000 });
    }

    Component.onCompleted: {
        store.load();
        Changes.registerStore("lockprompt", store);
    }
}
