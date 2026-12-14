pragma ComponentBehavior: Bound

import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons

// 5-8 exclusive named options that wrap. The chosen one wears the style's own
// mark for a chosen chip.
Flow {
    id: chips

    property var options: []
    property string current: ""
    // optional value -> display map; a value not present falls back to I18n.tr(value)
    property var labels: ({})
    signal chose(string key)

    function activate(i) { if (i >= 0 && i < options.length) chose(options[i]) }

    spacing: L.Lithic.styleOf(chips).size.filterGap

    Keys.onPressed: event => {
        const at = options.indexOf(current);
        if (event.key === Qt.Key_Right || event.key === Qt.Key_Down)
            activate(Math.min(options.length - 1, at + 1));
        else if (event.key === Qt.Key_Left || event.key === Qt.Key_Up)
            activate(Math.max(0, at - 1));
        else
            return;
        event.accepted = true;
    }

    Repeater {
        model: chips.options

        Chip {
            required property string modelData
            widest: chips.width > 0 ? chips.width : Infinity
            on: chips.current === modelData
            text: chips.labels && chips.labels[modelData] !== undefined ? chips.labels[modelData] : I18n.tr(modelData)
            Accessible.role: Accessible.RadioButton
            onClicked: chips.chose(modelData)
        }
    }
}
