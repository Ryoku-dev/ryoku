import QtQuick
import Lithic as L

// ratio. for quantities where the felt effect outranks the number; the row's
// readout says the number, so this stays mute.
Item {
    id: slid

    property real value: 0
    property real from: 0
    property real to: 100
    signal modified(real v)

    implicitWidth: control.implicitWidth
    implicitHeight: control.implicitHeight

    L.Slider {
        id: control
        anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter }
        from: slid.from
        to: slid.to
        onMoved: slid.modified(Math.round(value * 100) / 100)
    }
    // a held handle stays under the pointer while the host catches up
    Binding {
        target: control
        property: "value"
        value: slid.value
        when: !control.pressed
        restoreMode: Binding.RestoreNone
    }
}
