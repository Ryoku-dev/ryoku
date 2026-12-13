pragma ComponentBehavior: Bound
import QtQuick
import shell.services

Item {
    id: root
    property string output: Screen.name
    property real radius: 18
    property real movement: 0
    property size screenSize: Qt.size(Screen.width, Screen.height)
    property point origin: {
        void movement
        for (let node = root; node; node = node.parent) {
            void node.x
            void node.y
            void node.scale
        }
        return mapToItem(null, 0, 0)
    }

    Loader {
        anchors.fill: parent
        active: root.visible && width > 0 && height > 0
        source: Host.runtime?.widgetMaterialUrl || ""
        onLoaded: {
            item.output = Qt.binding(() => root.output)
            item.screenX = Qt.binding(() => root.origin.x)
            item.screenY = Qt.binding(() => root.origin.y)
            item.screenW = Qt.binding(() => root.screenSize.width)
            item.screenH = Qt.binding(() => root.screenSize.height)
            item.radiusPx = Qt.binding(() => Math.min(root.radius, root.width / 2, root.height / 2))
            item.effectsEnabled = Qt.binding(() => !Perf.blurDisabled && root.GraphicsInfo.api !== GraphicsInfo.Software)
        }
    }
}
