import QtQuick
import QtQuick.Templates as T
import Lithic as L

Item {
    id: root

    property real from: 0
    property real to: 1
    property real value: from
    property real stepSize: 0.05
    property string icon: ""
    property string valueText: ""

    signal moved(real value)
    signal committed(real value)

    readonly property bool dragging: track.pressed
    readonly property real iconSpan: icon.length > 0 ? Style.icon + Style.s2 : 0
    readonly property real valueSpan: valueText.length > 0
        ? valueLabel.implicitWidth + Style.s2 : 0

    implicitWidth: 220 + iconSpan + valueSpan
    implicitHeight: track.implicitHeight

    Glyph {
        visible: root.icon.length > 0
        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        name: root.icon
        size: Style.icon
        tone: "dim"
    }

    L.Slider {
        id: track
        x: root.iconSpan
        width: Math.max(1, root.width - root.iconSpan - root.valueSpan)
        anchors.verticalCenter: parent.verticalCenter
        from: root.from
        to: root.to
        stepSize: root.stepSize
        snapMode: T.Slider.SnapAlways
        wheelEnabled: true
        onMoved: {
            root.moved(value);
            // a key or the wheel moves it in one go, with no release to wait for
            if (!pressed)
                root.committed(value);
        }
        onPressedChanged: if (!pressed) root.committed(value)
    }
    Binding {
        target: track
        property: "value"
        value: root.value
        when: !track.pressed
        restoreMode: Binding.RestoreNone
    }

    Label {
        id: valueLabel
        visible: root.valueText.length > 0
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        text: root.valueText
        role: "caption"
        tone: "dim"
        numeric: true
    }
}
