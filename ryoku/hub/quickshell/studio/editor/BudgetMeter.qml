import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "Studio.js" as Studio
import "../panels/PlaneNames.js" as PlaneNames

// how much of a pack's decoded-pixel limit a bake of the project would hold: every frame of a
// moving plane counts, so motion is what fills it. The bake itself has the last word.
Column {
    id: root

    property var project: null

    readonly property var budget: Studio.budget(root.project && root.project.data ? root.project.data : null)
    readonly property real fraction: root.budget.fraction
    readonly property bool over: root.fraction > 1
    readonly property bool near: !root.over && root.fraction >= 0.85
    readonly property string hint: root.budget.heaviest === "" ? ""
        : (root.budget.heaviestMoves ? I18n.tr("%1 uses the most while it moves") : I18n.tr("%1 uses the most"))
            .replace("%1", PlaneNames.label(root.budget.heaviest, I18n.tr))

    spacing: LithicTokens.space.s1

    Row {
        width: parent.width
        spacing: LithicTokens.space.s2
        Label {
            width: Math.max(0, parent.width - percent.width - parent.spacing)
            text: I18n.tr("Motion budget")
            typeRole: "label"
        }
        Label {
            id: percent
            text: I18n.tr("%1%").replace("%1", Math.round(root.fraction * 100))
            typeRole: "monoSm"
            numeric: true
            inkRole: root.over ? "jasper" : root.near ? "amber" : "fg2"
        }
    }
    BladeMeter {
        width: parent.width
        value: root.fraction
        // over the limit reads as an error, not the meter's own near-full warning
        alertAt: root.over ? Infinity : 0.85
        bladeInk: root.over ? Lithic.jasper : Lithic.fg2
    }
    Label {
        width: parent.width
        visible: text !== "" && (root.budget.heaviestMoves || root.over || root.near)
        text: root.hint
        typeRole: "caption"
        inkRole: root.over ? "jasper" : "fg3"
        textFormat: Text.PlainText
    }
}
