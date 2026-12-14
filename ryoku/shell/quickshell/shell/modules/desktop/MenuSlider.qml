pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// Stage sheets can be narrower than desktop menus, so the label and readout
// surrender width before the track is allowed to collapse.
Item {
    id: sld

    property string label: ""
    property real from: 0
    property real to: 1
    property real value: 0
    property real step: 0.01
    property int decimals: 2
    property string valueText: sld.value.toFixed(sld.decimals)
    readonly property alias pressed: track.pressed
    readonly property real displayValue: track.pressed ? track.value : sld.value

    signal moved(real v)
    signal released(real v)

    // The same controls also live in dynamically loaded widget option pages.
    onPressedChanged: {
        if (!pressed)
            return;
        for (let host = parent; host; host = host.parent) {
            if (host.holdWidgetDock !== undefined) {
                host.holdWidgetDock(sld);
                return;
            }
        }
    }

    width: parent ? parent.width : 0
    implicitHeight: Math.max(34, track.implicitHeight)
    implicitWidth: 9 + lbl.implicitWidth + 13 + track.implicitWidth + 13 + Lithic.sp.s6 + 9

    Label {
        id: lbl
        anchors {
            left: parent.left
            leftMargin: 9
            verticalCenter: parent.verticalCenter
        }
        width: Math.min(implicitWidth, Math.max(0,
            sld.width - 18 - 26 - 56 - val.width))
        text: I18n.tr(sld.label)
        typeRole: "label"
        maximumLineCount: 1
    }

    Label {
        id: val
        anchors {
            right: parent.right
            rightMargin: 9
            verticalCenter: parent.verticalCenter
        }
        // Crossing 99% must not change the pointer-to-value mapping.
        width: Math.min(Lithic.sp.s6, Math.max(0, sld.width * 0.22))
        horizontalAlignment: Text.AlignRight
        text: sld.valueText
        inkRole: "fg2"
        typeRole: "caption"
        numeric: true
        maximumLineCount: 1
    }

    Slider {
        id: track
        x: lbl.x + lbl.width + 13
        width: Math.max(0, val.x - 13 - x)
        anchors.verticalCenter: parent.verticalCenter
        accessibleName: lbl.text
        from: sld.from
        to: sld.to
        stepSize: sld.step
        snapMode: Slider.SnapAlways
        value: sld.value

        // Keyboard steps have no pointer release to commit the live preview.
        onMoved: {
            sld.moved(value)
            if (!pressed)
                sld.released(value)
        }
        onPressedChanged: if (!pressed) sld.released(value)
    }
}
