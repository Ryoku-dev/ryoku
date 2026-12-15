import QtQuick
import QtQuick.Controls as Controls
import Ryoku.Ui.Singletons
import Lithic
import "Singletons"

CutRect {
    id: button
    property string iconName: ""
    property string label: ""
    property bool selected: false
    signal clicked()
    signal dragRequested()

    // Material draws the style's icon button and answers a press with its corner, on the
    // effects curve; the others keep their radius and dip
    readonly property bool cornerPress: Tokens.design === "material"

    width: 32
    height: 32
    design: Tokens.design
    part: button.cornerPress ? "iconButton" : ""
    partTo: button.cornerPress ? "iconButtonPress" : ""
    morph: mouse.pressed ? 1 : 0
    cut: button.cornerPress ? button.partCut(button.part, button.partTo) : Tokens.radius
    fill: selected ? Tokens.bone : mouse.pressed ? Tokens.tint16 : mouse.containsMouse ? Tokens.tint10 : "transparent"
    strokeColor: selected ? Tokens.bone : Theme.hair
    strokeWidth: 1
    scale: mouse.pressed && !button.cornerPress ? 0.94 : 1
    Behavior on morph {
        NumberAnimation { duration: Lithic.duration(Lithic.style.motion.effects); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
    }
    Behavior on fill { ColorAnimation { duration: Theme.snap } }
    Behavior on scale { NumberAnimation { duration: Theme.snap } }
    Accessible.role: Accessible.Button
    Accessible.name: label
    Accessible.onPressAction: clicked()
    Controls.ToolTip.visible: mouse.containsMouse && !mouse.pressed
    Controls.ToolTip.text: label
    Controls.ToolTip.delay: 500

    Glyph {
        anchors.centerIn: parent
        name: button.iconName
        size: 16
        ink: button.selected ? Tokens.inkOnBone : Theme.ink
    }
    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        preventStealing: true
        cursorShape: Qt.PointingHandCursor
        property point pressPoint
        property bool dragged: false
        onPressed: event => { pressPoint = Qt.point(event.x, event.y); dragged = false; }
        onPositionChanged: event => {
            if (!pressed || dragged || Math.abs(event.x - pressPoint.x) + Math.abs(event.y - pressPoint.y) < 8) return;
            dragged = true;
            button.dragRequested();
        }
        onClicked: if (!dragged) button.clicked()
    }
}
