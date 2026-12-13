import QtQuick
import shell.services

GlassPanel {
    id: root
    property bool show: false
    readonly property bool dragging: drag.active
    readonly property point translation: drag.activeTranslation
    signal dropped(point displacement)
    width: 22
    height: 19
    radius: 8
    scale: dragging ? 1.12 : hover.hovered ? 1.06 : 1
    Behavior on scale { NumberAnimation { duration: Preferences.ms(110) } }
    visible: show || drag.active
    enabled: show || drag.active
    z: 30
    Grid {
        anchors.centerIn: parent
        columns: 3
        spacing: 2
        Repeater {
            model: 6
            Rectangle {
                width: 2.5
                height: width
                radius: width / 2
                color: Theme.dark ? "white" : "#26262b"
            }
        }
    }
    HoverHandler { id: hover; cursorShape: Qt.SizeAllCursor }
    DragHandler {
        id: drag
        target: null
        property point displacement: Qt.point(0,0)
        onActiveTranslationChanged: if (active) displacement = activeTranslation
        onActiveChanged: {
            if (active) displacement = Qt.point(0,0);
            else if (Math.abs(displacement.x) + Math.abs(displacement.y) > 6)
                root.dropped(displacement);
        }
    }
}
