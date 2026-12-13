import QtQuick

Rectangle {
    id: root
    property bool show: false
    readonly property bool dragging: drag.active
    readonly property point translation: drag.activeTranslation
    signal dropped(point displacement)
    width: 22
    height: 19
    radius: 8
    color: "#dd25262c"
    border.color: "#55ffffff"
    border.width: 1
    visible: show || drag.active
    enabled: show || drag.active
    z: 30
    LabelText {
        anchors.centerIn: parent
        text: "⠿"
        font.pixelSize: 15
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
