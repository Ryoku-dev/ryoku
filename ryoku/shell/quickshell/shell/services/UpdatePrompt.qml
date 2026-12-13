pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

// The daemon owns the deadline. The card only shows the current question.
Singleton {
    id: root

    property bool active: false
    property string promptId: ""
    property string mon: ""
    property string eyebrow: ""
    property string title: ""
    property string detail: ""
    property string icon: ""
    property string positive: ""
    property string negative: ""

    function apply(payload) {
        var o;
        try {
            o = JSON.parse(payload);
        } catch (e) {
            return;
        }
        root.promptId = o.id || "";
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

    function clear() {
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
}
