pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../editor/Studio.js" as Studio

PartRow {
    id: root
    required property var edit
    readonly property var chosen: edit.first
    readonly property var asset: chosen ? edit.project.assetInfo(chosen.src) : null
    readonly property var size: chosen ? Studio.bakedSize(chosen.plane, Studio.planeAnimated(edit.project.data, chosen.plane)) : null

    title: I18n.tr("Pixel perfect")
    on: edit.common(l => !!l.pixelPerfect) === true
    onSwitched: checked => edit.set({ pixelPerfect: checked })

    Label {
        visible: root.edit.one && !!root.asset && !!root.size
        width: parent.width
        text: visible ? I18n.tr("%1 × %2 source pixels. Snap to a whole multiple on the exported plane.")
            .replace("%1", root.asset.width).replace("%2", root.asset.height) : ""
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Flow {
        width: parent.width
        visible: root.edit.one && !!root.asset
        spacing: LithicTokens.space.s1
        Repeater {
            model: [1, 2, 4, 8, 16]
            delegate: Plaque {
                required property int modelData
                readonly property var snapped: Studio.pixelFit(root.chosen, root.asset, root.size, modelData)
                small: true
                visible: !!snapped
                kind: snapped && root.chosen.w === snapped.w && root.chosen.h === snapped.h ? "on" : "quiet"
                text: modelData + "×"
                onClicked: root.edit.set(snapped)
            }
        }
    }
}
