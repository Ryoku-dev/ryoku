pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui
import Ryoku.Ui.Singletons

// QML view of the daemon `polkit` topic. The daemon is the PolicyKit1
// authentication agent: it takes BeginAuthentication from polkitd, runs the PAM
// conversation through polkit-agent-helper-1, and streams the live prompt here.
// This only renders and collects input, so the secret never becomes a process
// argument and the D-Bus and PAM plumbing stays in the daemon.
//
// `prompt` is PAM's own text ("Password: ", or a fingerprint nudge), `echo` says
// whether it may be shown as typed, and `error` carries a failed attempt so the
// island can retry in place rather than closing and reopening.
Singleton {
    id: root

    property bool active: false
    property string message: ""     // the action's description, from polkitd
    property string info: ""        // PAM_TEXT_INFO
    property string error: ""       // PAM_ERROR_MSG, e.g. a wrong password
    property string prompt: ""      // PAM_PROMPT_ECHO_OFF/ON text
    property bool echo: false       // true when the answer may be shown
    property bool busy: false       // an answer is with PAM, awaiting the verdict
    property int asked: 0           // the daemon's ask count last drawn; a bigger one is a fresh prompt
    property string fingerprint: "" // "" none, "scanning", "fail" (pam_fprintd)
    property bool refused: false    // the last attempt was refused; no answer is asked for

    // True when the window on screen is not Ryoku's: a contribution of the
    // polkit kind is selected, or the style draws the surface itself.
    readonly property bool foreign: Shells.selected("polkit") !== null || Shells.owns("polkit")

    // Fired whenever a fresh frame arrives, so the surface clears the field and
    // takes focus again on a retry without the island closing in between.
    signal refreshed()

    function apply(f) {
        if (!f || typeof f !== "object") {
            // A malformed frame must never wedge the island open over the desktop.
            root.active = false;
            root.busy = false;
            return;
        }
        root.active = f.active === true;
        // Most windows of others show the request and not info, and some cut a
        // long one, so PAM's lines go before the request there. Ryoku's own
        // windows draw the two apart.
        const note = f.info || "";
        root.message = root.foreign
            ? [note, f.message || ""].filter(s => s !== "").join("\n")
            : f.message || "";
        root.info = root.foreign ? "" : note;
        root.error = f.error || "";
        root.prompt = f.prompt || "";
        root.echo = f.echo === true;
        root.fingerprint = f.fingerprint || "";
        root.refused = f.refused === true;
        // The error text can repeat and the frame between two requests can be
        // joined away, so only the daemon's count tells a fresh prompt. An info
        // or fingerprint frame asks nothing new and leaves the wait on. A refused
        // frame is the verdict itself, so nothing is waited for any more.
        if (!root.active || root.refused || f.asked !== root.asked)
            root.busy = false;
        root.asked = f.asked || 0;
        if (root.active)
            root.refreshed();
    }

    function submit(secret) {
        // A refused window asks nothing: the answer would count as another
        // wrong password, so it goes nowhere.
        if (!root.active || root.busy || root.refused)
            return;
        root.busy = true;
        root.send("polkit.submit", { password: secret });
    }

    function cancel() {
        if (!root.active)
            return;
        root.busy = false;
        root.send("polkit.cancel", {});
    }

    function send(method, args) {
        Bus.call(method, args);
    }

    BusTopic {
        id: topicFeed
        topic: "polkit"
        onUpdated: root.apply(topicFeed.data)
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (!Bus.connected) {
                root.active = false;
                root.busy = false;
            }
        }
    }
}
