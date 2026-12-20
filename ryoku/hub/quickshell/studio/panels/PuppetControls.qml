pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components/app-rules"
import "../editor/Studio.js" as Studio

Column {
    id: root
    required property var edit
    property Item overlayParent: null
    readonly property var part: edit.first || ({})
    readonly property var parents: edit.project.data ? Studio.rigParents(edit.project.data.layers, part) : []
    readonly property var leader: parents.find(l => l.id === part.parentPart)
    readonly property bool puppet: (part.motion || []).some(m => m.preset === "puppet")
    spacing: LithicTokens.space.s2

    Plaque {
        id: choose
        width: parent.width
        visible: root.parents.length > 0
        text: root.leader ? I18n.tr("Follow %1").replace("%1", root.leader.name) : I18n.tr("Attach to a layer")
        kind: "line"
        onClicked: menu.toggle()
        ChooserPopover {
            id: menu
            parent: root.overlayParent
            anchorItem: choose
            opener: choose
            entries: [{ label: I18n.tr("Detach"), id: "" }].concat(root.parents.map(l => ({ label: l.name, id: l.id })))
            onChosen: entry => root.edit.set({ parentPart: entry.id })
        }
    }
    Label {
        visible: root.puppet || !!root.leader
        width: parent.width
        text: I18n.tr("A part follows its parent’s turns and movement. Set its own pivot where the two pieces meet.")
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        typeRole: "caption"
        inkRole: "fg3"
    }
    Repeater {
        model: root.puppet || !!root.leader ? ["pivotX", "pivotY"] : []
        delegate: SliderRow {
            required property string modelData
            width: root.width
            title: modelData === "pivotX" ? I18n.tr("Horizontal pivot") : I18n.tr("Vertical pivot")
            from: 0
            to: 1
            stepSize: .01
            value: root.part[modelData] ?? .5
            shown: Math.round(value * 100) + "%"
            onMoved: (v, key) => root.edit.set({ [modelData]: v }, key)
        }
    }
}
