pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../editor/Studio.js" as Studio

// the finishes that play over the whole card, each switched on with a press and tuned under it
Column {
    id: root
    property var project: null
    property var swatches: []
    property Item overlayParent: null
    readonly property var card: root.project.data.card
    readonly property var effects: root.card.effects || []
    readonly property var names: ({
        foil: I18n.tr("Foil"), sweep: I18n.tr("Sweep"), diamond: I18n.tr("Diamond"), hexgrid: I18n.tr("Hex grid"),
        circuit: I18n.tr("Circuit"), scan: I18n.tr("Scan lines"), glitch: I18n.tr("Glitch"), embers: I18n.tr("Embers"),
        aurora: I18n.tr("Aurora")
    })
    readonly property bool full: root.effects.length >= Studio.LIMITS.effects

    function flip(id) {
        var rest = root.effects.filter(e => e.id !== id);
        root.project.setCard({ effects: rest.length < root.effects.length ? rest
            : root.effects.concat([{ id: id, strength: 0.4, speed: 0.3, color: root.card.palette.accent }]) }, "");
    }
    function change(index, patch, key) {
        root.project.setCard({ effects: root.effects.map((e, i) => i === index ? Object.assign({}, e, patch) : e) }, key || "");
    }

    spacing: LithicTokens.space.s3

    Flow {
        width: parent.width
        spacing: LithicTokens.space.s1
        Repeater {
            model: Object.keys(root.names)
            delegate: Plaque {
                required property string modelData
                readonly property bool on: root.effects.some(e => e.id === modelData)
                small: true
                kind: on ? "on" : "quiet"
                text: root.names[modelData]
                enabled: on || !root.full
                Accessible.checked: on
                onClicked: root.flip(modelData)
            }
        }
    }
    Repeater {
        model: root.effects.length
        delegate: Column {
            id: entry
            required property int index
            readonly property var now: root.effects[entry.index] || ({ id: "", strength: 0, speed: 0, color: "#000000" })
            width: root.width
            spacing: LithicTokens.space.s2
            Label {
                width: parent.width
                text: root.names[entry.now.id] || ""
                typeRole: "row"
            }
            SliderRow {
                width: parent.width
                title: I18n.tr("Strength")
                from: 0
                to: 1
                stepSize: 0.01
                value: entry.now.strength
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.change(entry.index, { strength: v }, key + entry.index)
            }
            SliderRow {
                width: parent.width
                title: I18n.tr("Speed")
                from: 0
                to: 1
                stepSize: 0.01
                value: entry.now.speed
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.change(entry.index, { speed: v }, key + entry.index)
            }
            ColourRow {
                width: parent.width
                title: I18n.tr("Colour")
                swatches: root.swatches
                overlayParent: root.overlayParent
                value: entry.now.color
                onPicked: hex => root.change(entry.index, { color: hex })
            }
        }
    }
}
