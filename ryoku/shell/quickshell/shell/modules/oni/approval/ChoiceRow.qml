pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "logic.js" as Logic

// The answers an approval offers, as plaques in one order on every surface:
// Deny, Allow once, then the wider grants. Allowing once carries the view's
// one colour (the danger tier when the approval is high risk); the wider
// grants are the quietest, so they are reached for on purpose. Every Allow
// waits for `ready`, and until then wears no colour at all, so a choice that
// cannot be made yet never reads as a pressed or faded action. Deny never
// waits.
Flow {
    id: root

    property var options: []
    property bool risky: false
    property bool ready: true
    // off where the surface keeps the keyboard in one place of its own (the
    // Alt+Space bar's field), so a choice can never hold the focus there
    property bool takesFocus: true
    readonly property var verdicts: Logic.choices(root.options)

    signal chosen(string verdict)

    spacing: LithicTokens.space.s2 * Lithic.scaleOf(root)

    function label(verdict) {
        return verdict === "deny" ? I18n.tr("Deny")
            : verdict === "once" ? I18n.tr("Allow once")
            : verdict === "session" ? I18n.tr("For this session")
            : I18n.tr("Always");
    }
    function tier(verdict) {
        return verdict === "deny" ? "tonal"
            : verdict !== "once" ? "quiet"
            : !root.ready ? "tonal"
            : root.risky ? "danger" : "gold";
    }
    // the plaques that can be answered now, in order, for Tab to walk
    function stops() {
        const out = [];
        for (let i = 0; i < plaques.count; i++) {
            const plaque = plaques.itemAt(i);
            if (plaque && plaque.enabled)
                out.push(plaque);
        }
        return out;
    }

    // take the focus off every choice, so no key can answer until Tab picks one
    function blur() {
        for (let i = 0; i < plaques.count; i++) {
            const plaque = plaques.itemAt(i);
            if (plaque)
                plaque.focus = false;
        }
    }

    Repeater {
        id: plaques
        model: root.verdicts

        delegate: Plaque {
            id: plaque

            required property string modelData

            small: true
            text: root.label(modelData)
            kind: root.tier(modelData)
            enabled: modelData === "deny" || root.ready
            focusPolicy: root.takesFocus ? Qt.StrongFocus : Qt.NoFocus
            onClicked: root.chosen(modelData)

            // Fluent draws its standard button with a thin outline; without
            // it the tonal fill is the card's own tone there and Deny would
            // read as bare text
            CutRect {
                visible: Lithic.design === "fluent" && plaque.kind === "tonal"
                anchors.fill: parent
                cut: plaque.controlCut + (plaque.pressed ? Lithic.pressCutGrow : 0)
                strokeColor: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.09 : 0.12)
                strokeWidth: LithicTokens.size.hairline * Lithic.scaleOf(root)
            }

            Behavior on opacity {
                NumberAnimation {
                    duration: Lithic.duration(LithicTokens.motion.select)
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: Lithic.curve
                }
            }
        }
    }
}
