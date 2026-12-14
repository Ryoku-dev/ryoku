import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons

// One setting: its name, its description, and its control at the right, or in a
// band under the words for a control that needs the room (a segmented bar, chips,
// a slider, a field). The row itself is the library's, so it lies on whatever the
// style in use builds its lists from.
L.SettingRow {
    id: row

    property string label: ""
    property string desc: ""
    property string value: ""       // compact readout (a slider's number, a count); empty hides it
    property string unit: ""
    property string source: ""      // the file that holds it, for a host that lists them
    property bool block: false      // a control band whose height is the control's own
    property int footH: 0           // a control band at least this tall (a picker, a field)
    property bool divider: false    // every row but the first of its card
    property real controlWidth: 0   // width reserved for a control beside the words
    property bool spotlight: false  // flashed after a search jump

    default property alias content: slot.data

    readonly property bool banded: block || footH > 0

    title: I18n.tr(label)
    detail: desc === "" ? "" : I18n.tr(desc)
    stacked: banded
    first: !divider
    highlighted: spotlight

    // a row a master switch turned off must not look live
    opacity: enabled ? 1 : L.Lithic.disabledOpacity
    L.ChiselNumberBehavior on opacity { duration: L.Lithic.style.motion.hoverOut }

    L.Label {
        visible: !row.banded && row.value !== ""
        anchors.verticalCenter: parent.verticalCenter
        text: row.value + (row.unit === "" ? "" : " " + row.unit)
        typeRole: "label"
        inkRole: "fg2"
        numeric: true
    }
    Item {
        id: slot
        readonly property real _tall: {
            let tall = row.footH;
            for (const child of children)
                tall = Math.max(tall, child.implicitHeight || 0);
            return tall;
        }
        visible: children.length > 0
        readonly property real _least: {
            let least = row.controlWidth;
            for (const child of children)
                least = Math.max(least, child.leastWidth || 0);
            return least;
        }
        width: row.banded ? parent.width : _least
        height: _tall
    }
}
