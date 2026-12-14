import QtQuick
import Lithic as L

// boolean. two named modes are a Seg, not a switch.
Item {
    id: sw

    property bool on: false
    signal toggled(bool v)
    // what a setting row keeps free for it, whatever width its host reserved
    readonly property real leastWidth: implicitWidth

    function activate() { toggled(!on) }

    implicitWidth: control.implicitWidth
    implicitHeight: control.implicitHeight

    L.Toggle {
        id: control
        anchors.centerIn: parent
        checked: sw.on
        // the host owns the value: ask for the change, then show what it holds
        onToggled: {
            sw.toggled(checked);
            checked = Qt.binding(() => sw.on);
        }
    }
}
