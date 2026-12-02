pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"
import "../editor/Studio.js" as Studio
import "../editor/Motion.js" as Motion

// up to three motions on the chosen layers. Several layers show the first one's motions;
// a change gives them all the same motions, in one step
Column {
    id: root

    property var project: null
    property var ids: []
    property Item overlayParent: null

    readonly property var layers: root.project && root.project.data
        ? root.ids.map(id => root.project.layer(id)).filter(l => !!l) : []
    readonly property var motion: root.layers.length > 0 ? (root.layers[0].motion || []) : []
    readonly property bool differs: root.layers.some(l => JSON.stringify(l.motion || []) !== JSON.stringify(root.motion))

    function write(next, key) {
        if (root.layers.length === 1)
            root.project.update(root.layers[0].id, { motion: next }, key);
        else
            root.project.updateMany(root.layers.map(l => l.id), { motion: next }, key);
    }
    function change(index, patch, key) {
        var next = root.motion.map((m, i) => i === index ? Object.assign({}, m, patch) : m);
        root.write(next, key);
    }
    function addMotion() {
        var used = root.motion.map(m => m.preset);
        var free = Motion.presets.filter(p => used.indexOf(p.id) < 0);
        var preset = (free.length > 0 ? free[0] : Motion.presets[0]).id;
        root.write(root.motion.concat([{ preset: preset, amount: 1, speed: 1, phase: 0 }]), "");
    }
    function remove(index) {
        root.write(root.motion.filter((m, i) => i !== index), "");
    }

    spacing: LithicTokens.space.s3

    Label {
        width: parent.width
        visible: root.motion.length === 0
        text: I18n.tr("Still. Add a motion to make this layer move; every motion loops with the card.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: root.differs
        text: I18n.tr("These layers move differently. A change here gives them all these motions.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Repeater {
        model: root.motion
        delegate: Column {
            id: entry
            required property var modelData
            required property int index
            readonly property string keyBase: "motion-" + entry.index + "-"
            width: root.width
            spacing: LithicTokens.space.s2

            Rectangle {
                visible: entry.index > 0
                width: parent.width
                height: LithicTokens.size.hairline
                color: Lithic.vein
            }
            Item {
                width: parent.width
                height: preset.height
                Picker {
                    id: preset
                    width: parent.width - drop.width - LithicTokens.space.s2
                    label: I18n.tr("Motion %1").replace("%1", entry.index + 1)
                    options: Motion.presets.map(p => I18n.tr(p.label))
                    Binding on currentIndex {
                        value: Motion.presets.findIndex(p => p.id === entry.modelData.preset)
                    }
                    overlayParent: root.overlayParent
                    onActivated: index => root.change(entry.index, { preset: Motion.presets[index].id }, "")
                }
                IconButton {
                    id: drop
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: (LithicTokens.size.pickerHeight - height) / 2
                    glyph: "close"
                    accessibleName: I18n.tr("Remove motion %1").replace("%1", entry.index + 1)
                    onClicked: root.remove(entry.index)
                }
            }
            Labelled {
                width: parent.width
                title: I18n.tr("Amount")
                value: Math.round(entry.modelData.amount * 100) + "%"
                Slider {
                    width: parent.width
                    from: 0
                    to: Studio.LIMITS.amountMax
                    stepSize: 0.05
                    Binding on value {
                        value: entry.modelData.amount
                    }
                    accessibleName: I18n.tr("Amount")
                    onMoved: root.change(entry.index, { amount: Math.round(value * 100) / 100 }, entry.keyBase + "amount")
                }
            }
            Labelled {
                width: parent.width
                title: I18n.tr("Speed")
                value: I18n.tr("%1 per loop").replace("%1", entry.modelData.speed)
                Segmented {
                    width: parent.width
                    model: ["1", "2", "3", "4"]
                    Binding on currentIndex {
                        value: Math.max(0, Math.min(3, entry.modelData.speed - 1))
                    }
                    accessibleName: I18n.tr("Cycles per loop")
                    onActivated: index => root.change(entry.index, { speed: index + 1 }, "")
                }
            }
            Labelled {
                width: parent.width
                title: I18n.tr("Start later")
                value: Math.round(entry.modelData.phase * 100) + "%"
                Slider {
                    width: parent.width
                    from: 0
                    to: 1
                    stepSize: 0.01
                    Binding on value {
                        value: entry.modelData.phase
                    }
                    accessibleName: I18n.tr("Start later in the cycle")
                    onMoved: root.change(entry.index, { phase: Math.round(value * 100) / 100 }, entry.keyBase + "phase")
                }
            }
        }
    }

    Plaque {
        small: true
        kind: "quiet"
        glyph: "add"
        text: I18n.tr("Add motion")
        enabled: root.layers.length > 0 && root.motion.length < Studio.LIMITS.motions
        onClicked: root.addMotion()
    }

    // a control under its name, its value at the line's end
    component Labelled: Column {
        id: labelled
        property string title: ""
        property string value: ""
        default property alias control: holder.data
        spacing: LithicTokens.space.s1
        Item {
            width: parent.width
            height: name.implicitHeight
            Label {
                id: name
                text: labelled.title
                typeRole: "caption"
                inkRole: "fg2"
            }
            Label {
                anchors.right: parent.right
                text: labelled.value
                typeRole: "caption"
                inkRole: "fg3"
                numeric: true
            }
        }
        Item {
            id: holder
            width: parent.width
            height: childrenRect.height
        }
    }
}
