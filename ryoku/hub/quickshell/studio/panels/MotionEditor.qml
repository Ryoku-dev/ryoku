pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../editor/Studio.js" as Studio
import "../editor/Motion.js" as Motion

// up to three motions on the chosen layers, each switched on with a press and tuned under it.
// Several layers show the first one's motions; a change gives them all the same
Column {
    id: root
    property var edit: null
    property Item overlayParent: null
    readonly property var motion: root.edit.first ? root.edit.first.motion || [] : []
    readonly property bool differs: root.edit.common(l => l.motion || []) === undefined
    readonly property bool full: root.motion.length >= Studio.LIMITS.motions

    function change(index, patch, key) {
        root.edit.set({ motion: root.motion.map((m, i) => i === index ? Object.assign({}, m, patch) : m) }, key);
    }
    function flip(preset) {
        var rest = root.motion.filter(m => m.preset !== preset);
        root.edit.set({ motion: rest.length < root.motion.length ? rest : root.motion.concat([{ preset: preset, amount: 1, speed: 1, phase: 0 }]) });
    }
    function label(preset) {
        var known = Motion.presets.find(p => p.id === preset);
        return known ? I18n.tr(known.label) : preset;
    }

    spacing: LithicTokens.space.s3

    Label {
        width: parent.width
        text: root.differs ? I18n.tr("These layers move differently. A change here gives them all these motions.")
            : root.full ? I18n.tr("Three at most. Turn one off to try another.")
            : I18n.tr("Pick one or mix up to three. Press Space to watch it.")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Flow {
        width: parent.width
        spacing: LithicTokens.space.s1
        Repeater {
            // Path controls choose the target and turn the morph on or off.
            model: Motion.presets.filter(p => p.axis !== "path")
            delegate: Plaque {
                required property var modelData
                readonly property bool on: root.motion.some(m => m.preset === modelData.id)
                small: true
                kind: on ? "on" : "quiet"
                text: I18n.tr(modelData.label)
                enabled: on || !root.full
                Accessible.checked: on
                onClicked: root.flip(modelData.id)
            }
        }
    }
    Loader {
        width: parent.width
        active: root.edit.one
        visible: active
        sourceComponent: PuppetControls { edit: root.edit; overlayParent: root.overlayParent }
    }
    Repeater {
        model: root.motion.length
        delegate: Column {
            id: entry
            required property int index
            readonly property var now: root.motion[entry.index] || ({ preset: "", amount: 1, speed: 1, phase: 0 })
            width: root.width
            spacing: LithicTokens.space.s2

            Label {
                width: parent.width
                text: root.label(entry.now.preset)
                typeRole: "row"
            }
            SliderRow {
                width: parent.width
                title: I18n.tr("Amount")
                from: 0
                to: entry.now.preset === "morph" ? 1 : Studio.LIMITS.amountMax
                stepSize: 0.05
                value: entry.now.amount
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.change(entry.index, { amount: v }, key + entry.index)
            }
            SliderRow {
                width: parent.width
                title: I18n.tr("Speed")
                from: Studio.LIMITS.speedMin
                to: Studio.LIMITS.speedMax
                stepSize: 1
                value: entry.now.speed
                shown: I18n.tr("%1 per loop").replace("%1", entry.now.speed)
                onMoved: (v, key) => root.change(entry.index, { speed: v }, key + entry.index)
            }
            SliderRow {
                width: parent.width
                title: I18n.tr("Start later")
                from: 0
                to: 1
                stepSize: 0.01
                value: entry.now.phase
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.change(entry.index, { phase: v }, key + entry.index)
            }
        }
    }
}
