pragma Singleton

import Quickshell

// The announcement for a file a capture just wrote. The notification is the
// only place that file can be opened from, so it carries Open, Show in folder
// and Copy path: the same three actions a saved recording already offers
// (ryoku-cmd-recording-saved). notify-send blocks until an action is picked, so
// the waiter runs detached; the caller must not be the one holding the toast,
// because the shell keeps going and the ryoshot overlay quits right after the
// save. There is no timeout: the notification stays in history until it is
// dismissed, and its buttons have to keep working while it is there. The labels
// are translated, since the toast outlives the capture.
Singleton {
    id: savedShot

    function notify(title, body, path) {
        const text = String(title || "");
        const detail = String(body || "");
        const target = String(path || "");
        if (target.length === 0) {
            Spawn.run(detail.length > 0
                ? ["notify-send", "-a", "ryoku", text, detail]
                : ["notify-send", "-a", "ryoku", text]);
            return;
        }
        Spawn.run(["sh", "-c",
            'a=$(notify-send -a ryoku -i "$1" --action="open=$4" '
                + '--action="folder=$5" --action="copy=$6" "$2" "$3" 2>/dev/null); '
                + 'case $a in open) setsid xdg-open "$1" >/dev/null 2>&1 & ;; '
                + 'folder) setsid xdg-open "$(dirname "$1")" >/dev/null 2>&1 & ;; '
                + 'copy) printf %s "$1" | wl-copy >/dev/null 2>&1 & ;; esac',
            "sh", target, text, detail,
            I18n.tr("Open"), I18n.tr("Show in folder"), I18n.tr("Copy path")]);
    }
}
