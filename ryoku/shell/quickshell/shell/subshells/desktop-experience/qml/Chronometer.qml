pragma Singleton
import QtQuick
import Quickshell

Singleton {
    id: root
    property double finish: 0
    property double started: 0
    property double saved: 0
    property double now: Date.now()
    signal expired
    readonly property string remaining: format(finish ? finish - now : Preferences.get("minutes") * 60000)
    readonly property string elapsed: format(saved + (started ? now - started : 0))
    function format(ms) {
        const s = Math.max(0, Math.ceil(ms / 1000));
        return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }
    function toggle() {
        now = Date.now();
        finish = finish ? 0 : now + Preferences.get("minutes") * 60000;
    }
    function stop() {
        finish = 0;
        started = 0;
        saved = 0;
    }
    function watch() {
        now = Date.now();
        if (started) {
            saved += now - started;
            started = 0;
        } else
            started = now;
    }
    Timer {
        interval: 1000
        running: !!root.finish || !!root.started
        repeat: true
        onTriggered: {
            root.now = Date.now();
            if (root.finish && root.now >= root.finish) {
                root.finish = 0;
                root.expired();
            }
        }
    }
}
