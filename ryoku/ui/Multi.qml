pragma ComponentBehavior: Bound

import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons

// set membership, not a choice: each member goes in or out on its own
Flow {
    id: multi

    property var options: []
    property var chosen: []
    signal toggled(string key)

    spacing: L.Lithic.styleOf(multi).size.filterGap

    Repeater {
        model: multi.options

        Chip {
            required property string modelData
            widest: multi.width > 0 ? multi.width : Infinity
            on: multi.chosen.indexOf(modelData) >= 0
            text: I18n.tr(modelData)
            Accessible.role: Accessible.CheckBox
            onClicked: multi.toggled(modelData)
        }
    }
}
