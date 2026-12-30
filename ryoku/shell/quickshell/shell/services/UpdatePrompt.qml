pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

// The daemon owns the deadline. The card only shows the current question.
Singleton {
    id: root

    property bool active: false
    property string promptId: ""
    property int revision: 0
    property string dismissedId: ""
    property string mon: ""
    property string eyebrow: ""
    property string title: ""
    property string detail: ""
    property var items: []
    property string icon: ""
    property string positive: ""
    property string negative: ""

    function apply(payload) {
        var o = payload;
        if (typeof payload === "string") {
            try {
                o = JSON.parse(payload);
            } catch (e) {
                return;
            }
        }
        if (!o || typeof o.id !== "string" || !o.id || o.id === root.dismissedId)
            return;
        // IDs increase until the daemon disconnects. A delayed direct push
        // must not replace a newer question or revive an older one.
        if (Number(o.id) < Number(root.promptId || root.dismissedId))
            return;
        root.revision++;
        root.promptId = o.id;
        root.mon = o.mon || "";
        root.eyebrow = o.eyebrow || "";
        root.title = o.title || "";
        root.detail = o.detail || "";
        root.items = Array.isArray(o.items) ? o.items : [];
        root.icon = o.icon || "";
        root.positive = o.positive || "";
        root.negative = o.negative || "";
        root.active = root.promptId !== "";
    }

    // answer hands the choice to the daemon once. Clearing first keeps the
    // card from taking a second click while the call is in flight; the
    // daemon's hide push then settles an already-hidden card.
    function answer(choice) {
        if (!root.active)
            return;
        const id = root.promptId;
        root.clear();
        Bus.call("prompt.answer", { id: id, choice: choice });
    }

    function clear() {
        root.revision++;
        if (root.promptId)
            root.dismissedId = root.promptId;
        root.active = false;
        root.promptId = "";
        root.mon = "";
        root.eyebrow = "";
        root.title = "";
        root.detail = "";
        root.items = [];
        root.icon = "";
        root.positive = "";
        root.negative = "";
    }

    // A reload builds a new singleton after the daemon's push. Ask for the
    // question that is still waiting.
    function resume() {
        if (!Bus.connected)
            return;
        // A direct push, local reply or hide can overtake this callback.
        const requested = ++root.revision;
        Bus.call("prompt.state", {}, function(ok, result) {
            if (requested === root.revision && Bus.connected && ok && result && result.active)
                root.apply(result);
        });
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected) {
                root.resume();
            } else {
                root.clear();
                root.dismissedId = "";
            }
        }
    }

    Component.onCompleted: if (Bus.connected) root.resume()
}
