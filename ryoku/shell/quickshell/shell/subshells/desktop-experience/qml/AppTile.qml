pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import shell.services

Item {
    id: root
    required property var modelData
    required property int index
    required property var desk
    required property int iconSize
    signal moved(int to)
    readonly property bool active: hover.hovered || desk.selection === index
    HoverHandler {
        id: hover
    }
    Rectangle {
        anchors.fill: parent
        anchors.margins: 3
        radius: Theme.cornerRadius(Preferences.get("curve"), width, height)
        color: Qt.alpha(Theme.onSurface, root.active ? 0.10 : 0)
        border.color: Theme.primary
        border.width: root.desk.selection === root.index ? 1 : 0
        Behavior on color {
            ColorAnimation {
                duration: Preferences.ms(130)
            }
        }
    }
    Item {
        id: face
        anchors.horizontalCenter: parent.horizontalCenter
        y: (parent.height - height - 22) / 2
        width: root.iconSize
        height: width
        scale: drag.active ? 1.14 : tap.pressed ? 0.9 : hover.hovered ? 1.07 : 1
        Behavior on scale {
            NumberAnimation {
                duration: Preferences.ms(230)
                easing.type: Easing.OutBack
            }
        }
        transform: Translate {
            x: drag.active ? drag.activeTranslation.x : 0
            y: drag.active ? drag.activeTranslation.y : 0
        }
        Loader {
            anchors.fill: parent
            active: !root.modelData.children
            sourceComponent: Glyph {
                app: root.modelData
            }
        }
        Plate {
            anchors.fill: parent
            visible: !!root.modelData.children
            cut: width / 4
            Grid {
                anchors.centerIn: parent
                columns: 2
                spacing: 3
                Repeater {
                    model: root.modelData.children?.slice(0, 4) || []
                    delegate: Glyph {
                        required property var modelData
                        app: modelData
                        width: face.width * 0.34
                        height: width
                    }
                }
            }
        }
    }
    component Glyph: Item {
        required property var app
        Image {
            id: glyph
            anchors.fill: parent
            source: parent.app.icon?.startsWith("/") ? "file://" + parent.app.icon : Icons.path(parent.app.icon || "", true) || Quickshell.iconPath(parent.app.icon || "", true)
            sourceSize: Qt.size(width * 2, height * 2)
            asynchronous: true
            fillMode: Image.PreserveAspectFit
            mipmap: true
        }
        LabelText {
            anchors.centerIn: parent
            visible: glyph.status !== Image.Ready
            text: parent.app.name.slice(0, 1).toUpperCase()
            font.pixelSize: parent.width * 0.58
        }
    }
    LabelText {
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.top: face.bottom
        anchors.topMargin: 5
        width: parent.width - 12
        horizontalAlignment: Text.AlignHCenter
        text: root.modelData.name
        style: !Perf.shadowsDisabled && Preferences.get("shadow") ? Text.Raised : Text.Normal
        styleColor: Theme.surface
    }
    TapHandler {
        id: tap
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        onTapped: (event, button) => {
            if (button === Qt.RightButton && root.modelData.entry)
                root.desk.edit(root.modelData);
            else
                root.desk.activate(root.modelData);
        }
    }
    z: drag.active ? 4 : 0
    DragHandler {
        id: drag
        target: null
        enabled: !root.desk.query && !root.desk.hiddenMode
        onActiveChanged: {
            if (!active) {
                const grid = root.GridView.view;
                const p = root.mapToItem(grid.contentItem, centroid.position.x, centroid.position.y);
                const to = grid.indexAt(p.x, p.y);
                if (to >= 0 && to !== root.index)
                    root.moved(to);
            }
        }
    }
}
