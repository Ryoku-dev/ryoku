pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components"

// one-press actions on the chosen layers: line them up, stack them, group, copy, delete
Flow {
    id: root
    property var edit: null
    property var canvas: null
    readonly property var project: root.edit ? root.edit.project : null
    readonly property int count: root.edit ? root.edit.layers.length : 0

    spacing: LithicTokens.space.s1 / 2

    component Act: IconButton {
        id: act
        property string shortcut: ""
        Tooltip {
            anchorItem: act
            text: act.shortcut === "" ? act.accessibleName : act.accessibleName + "  " + act.shortcut
        }
    }

    Repeater {
        model: [
            { how: "left", glyph: "align_horizontal_left", label: I18n.tr("Line up on the left") },
            { how: "centre", glyph: "align_horizontal_center", label: I18n.tr("Centre left to right") },
            { how: "right", glyph: "align_horizontal_right", label: I18n.tr("Line up on the right") },
            { how: "top", glyph: "align_vertical_top", label: I18n.tr("Line up at the top") },
            { how: "middle", glyph: "align_vertical_center", label: I18n.tr("Centre top to bottom") },
            { how: "bottom", glyph: "align_vertical_bottom", label: I18n.tr("Line up at the bottom") }
        ]
        delegate: Act {
            required property var modelData
            glyph: modelData.glyph
            accessibleName: modelData.label
            onClicked: root.canvas.alignSelected(modelData.how)
        }
    }
    Act {
        visible: root.count > 2
        glyph: "horizontal_distribute"
        accessibleName: I18n.tr("Same gaps across")
        onClicked: root.canvas.spreadSelected("across")
    }
    Act {
        visible: root.count > 2
        glyph: "vertical_distribute"
        accessibleName: I18n.tr("Same gaps down")
        onClicked: root.canvas.spreadSelected("down")
    }
    Act {
        glyph: "flip_to_front"
        accessibleName: I18n.tr("Bring to the front")
        shortcut: "Ctrl ]"
        onClicked: root.project.order(root.edit.ids, "front")
    }
    Act {
        glyph: "flip_to_back"
        accessibleName: I18n.tr("Send to the back")
        shortcut: "Ctrl ["
        onClicked: root.project.order(root.edit.ids, "back")
    }
    Act {
        glyph: "flip"
        accessibleName: I18n.tr("Flip left to right")
        onClicked: root.edit.setEach(l => ({ flipX: !l.flipX }))
    }
    Act {
        visible: root.count > 1 || !!root.edit && root.edit.layers.some(l => l.group !== "")
        readonly property bool together: !!root.edit && root.edit.layers.some(l => l.group !== "")
        glyph: together ? "call_split" : "join"
        accessibleName: together ? I18n.tr("Ungroup") : I18n.tr("Group")
        shortcut: together ? "Ctrl Shift G" : "Ctrl G"
        onClicked: together ? root.project.ungroup(root.edit.ids) : root.project.group(root.edit.ids)
    }
    Act {
        glyph: "content_copy"
        accessibleName: I18n.tr("Duplicate")
        shortcut: "Ctrl D"
        onClicked: root.project.duplicate(root.edit.ids)
    }
    Act {
        glyph: "delete"
        accessibleName: I18n.tr("Delete")
        shortcut: "Del"
        onClicked: root.project.remove(root.edit.ids)
    }
}
