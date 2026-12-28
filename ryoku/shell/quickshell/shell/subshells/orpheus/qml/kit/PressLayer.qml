import QtQuick

Rectangle {
    anchors.fill: parent
    required property bool hovered
    required property bool pressed
    radius: Style.radius
    color: pressed ? Style.alpha(Style.ink, Look.pressLayer)
        : hovered ? Style.alpha(Style.ink, Look.hoverLayer) : "transparent"

    Behavior on color {
        enabled: !Style.still
        ColorAnimation { duration: Style.snap }
    }
}
