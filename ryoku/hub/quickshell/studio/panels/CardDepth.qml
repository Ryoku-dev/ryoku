pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames

// how far behind the card's face each art plane sits as the card tilts, and how it mixes with
// what is under it. Only planes with something on them show
Column {
    id: root
    property var project: null
    readonly property var blends: ["normal", "screen", "add"]
    readonly property var used: Studio.planes.filter(p => p.indexOf("art") === 0 && root.project.data.layers.some(l => l.plane === p))

    spacing: LithicTokens.space.s3

    Label {
        width: parent.width
        text: root.used.length > 0 ? I18n.tr("Deeper planes slide more as the card tilts")
            : I18n.tr("Put something in the card's window first. Each art plane then has its own depth.")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Repeater {
        model: root.used
        delegate: Column {
            id: entry
            required property string modelData
            readonly property var plane: root.project.data.planes[entry.modelData] || ({ depth: 0, blend: "normal" })
            width: root.width
            spacing: LithicTokens.space.s2
            SliderRow {
                width: parent.width
                title: PlaneNames.label(entry.modelData, I18n.tr)
                from: 0
                to: 1
                stepSize: 0.01
                value: entry.plane.depth || 0
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.project.setPlane(entry.modelData, { depth: v }, key)
            }
            Segmented {
                width: parent.width
                model: [I18n.tr("Normal"), I18n.tr("Lighten"), I18n.tr("Glow")]
                accessibleName: I18n.tr("%1 blend").replace("%1", PlaneNames.label(entry.modelData, I18n.tr))
                Binding on currentIndex {
                    value: Math.max(0, root.blends.indexOf(entry.plane.blend))
                }
                onActivated: index => root.project.setPlane(entry.modelData, { blend: root.blends[index] }, "")
            }
        }
    }
}
