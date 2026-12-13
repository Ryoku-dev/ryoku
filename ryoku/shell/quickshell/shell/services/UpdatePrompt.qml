pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

// The daemon owns the deadline. The card only shows the current question.
Singleton {
    id: root

    property bool active: false
    property string promptId: ""
    property string retiredId: ""
    property string mon: ""
    property string eyebrow: ""
    property string title: ""
    property string detail: ""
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
        if (!o || typeof o !== "object")
            return;
        var id = o.id ? String(o.id) : "";
        if (id === "")
            return;
        // A push for an older question must not replace the card on screen,
        // and must not bring back a question this card already retired.
        if (root.promptId !== "" && id !== root.promptId && !root.idIsNewer(id, root.promptId))
            return;
        if (root.promptId === "" && root.retiredId !== "" && !root.idIsNewer(id, root.retiredId))
            return;
        root.promptId = id;
        root.mon = o.mon || "";
        root.eyebrow = o.eyebrow || "";
        root.title = o.title || "";
        root.detail = o.detail || "";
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

    function idIsNewer(id, than) {
        var a = parseInt(id, 10);
        var b = parseInt(than, 10);
        if (isNaN(a) || isNaN(b))
            return false;
        return a > b;
    }

    function clear(id) {
        if (id && root.promptId !== "" && String(id) !== root.promptId)
            return;
        if (root.promptId !== "")
            root.retiredId = root.promptId;
        root.active = false;
        root.promptId = "";
        root.mon = "";
        root.eyebrow = "";
        root.title = "";
        root.detail = "";
        root.icon = "";
        root.positive = "";
        root.negative = "";
    }

    // A reload builds a new singleton after the daemon's push. Ask for the
    // question that is still waiting.
    function resume() {
        if (!Bus.connected)
            return;
        Bus.call("prompt.state", {}, function(ok, result) {
            if (ok && result && result.active)
                root.apply(result);
        });
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected)
                root.resume();
        }
    }

    Component.onCompleted: if (Bus.connected) root.resume()
}
