pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui
import Ryoku.Ui.Singletons
import stage.modules.common as StageIsland

Column {
    id: root

    width: parent ? parent.width : 0
    spacing: Tokens.s4

    readonly property var provider: StageIsland.Config.widgetProvider
    readonly property var visibleRows: root.provider ? root.provider.placedIds : []

    Empty {
        visible: root.visibleRows.length === 0
        width: parent.width
        caption: I18n.tr("Place a widget or visualizer, then return here to choose its depth.")
    }

    SettingCard {
        visible: root.visibleRows.length > 0
        width: parent.width
        title: I18n.tr("In front of subject")
        kana: "前面"
        summary: I18n.tr("%1 placed").arg(root.visibleRows.length)
        collapsible: false

        Repeater {
            model: root.visibleRows

            delegate: SettingRow {
                id: frontRow

                required property string modelData
                required property int index
                readonly property bool front: root.provider.isFront(frontRow.modelData)

                width: parent.width
                divider: index > 0
                label: root.provider.labelFor(modelData)
                desc: frontRow.front ? I18n.tr("In front") : I18n.tr("Behind the subject")
                controlWidth: Tokens.s7 + Tokens.s2

                Sw {
                    anchors.right: parent.right
                    on: frontRow.front
                    onToggled: value => root.provider.setFront([frontRow.modelData], value)
                }
            }
        }
    }
}
