pragma ComponentBehavior: Bound

import QtQuick

Item {
    id: root

    required property var entry
    property alias sourceSize: still.sourceSize
    readonly property bool available: movie.status === Image.Ready
        || (still.source.toString().length > 0 && still.status !== Image.Error)

    Image {
        id: still
        anchors.fill: parent
        visible: movie.status !== Image.Ready
        source: Icons.path(root.entry.iconPath || root.entry.iconName, "application-x-executable-symbolic")
        fillMode: Image.PreserveAspectFit
        asynchronous: true
        mipmap: true
    }

    AnimatedImage {
        id: movie
        anchors.fill: parent
        source: !Motion.reduce && root.entry.status === "NeedsAttention"
            ? Icons.path(root.entry.attentionMovie, true) : ""
        playing: visible && source.toString().length > 0
        fillMode: Image.PreserveAspectFit
    }

    Image {
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        width: parent.width / 2
        height: parent.height / 2
        source: Icons.path(root.entry.overlayPath || root.entry.overlayName, true)
        fillMode: Image.PreserveAspectFit
    }
}
