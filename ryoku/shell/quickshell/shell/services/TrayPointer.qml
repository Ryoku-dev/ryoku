pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as Controls
import "lib/tray.js" as Policy

MouseArea {
    id: root

    required property var entry
    property var host: Tray
    signal menuRequested(bool context)
    signal activated()
    readonly property string title: entry.tooltip?.title || entry.title || entry.id || ""
    readonly property string detail: entry.tooltip?.description || ""

    anchors.fill: parent
    acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
    hoverEnabled: true
    cursorShape: Qt.PointingHandCursor
    Accessible.name: title
    Accessible.description: detail
    onClicked: event => {
        const button = event.button === Qt.MiddleButton ? "middle"
            : event.button === Qt.RightButton ? "right" : "left";
        const method = Policy.action(entry, button);
        if (method === "menu") {
            menuRequested(button === "right");
        } else if (method) {
            const point = mapToGlobal(event.x, event.y);
            root.host.send("tray." + method, { service: entry.service, x: Math.round(point.x), y: Math.round(point.y) });
            if (method === "activate")
                activated();
        }
    }
    onWheel: event => {
        const step = Policy.scroll(event.angleDelta, event.pixelDelta);
        event.accepted = !!step && !!entry.service;
        if (event.accepted)
            root.host.scroll(entry.service, step.delta, step.orientation);
    }

    Controls.ToolTip {
        id: tip
        popupType: Controls.Popup.Window
        delay: 500
        visible: root.containsMouse && !root.pressed && text.length > 0
        text: root.title + (root.detail && root.detail !== root.title ? "\n" + root.detail : "")
        readonly property string icon: Icons.path(root.entry.tooltip?.iconPath || root.entry.tooltip?.iconName, true)
        leftPadding: rightPadding + (icon ? 28 : 0)
        contentItem: Text {
            text: tip.text
            textFormat: Text.PlainText
            color: Theme.onSurface
            font.family: Theme.fontPrimary
            wrapMode: Text.Wrap
            Image {
                anchors.right: parent.left
                anchors.rightMargin: 4
                anchors.verticalCenter: parent.verticalCenter
                width: 24
                height: 24
                source: tip.icon
                fillMode: Image.PreserveAspectFit
            }
        }
        width: Math.min(360, contentItem.implicitWidth + leftPadding + rightPadding)
        background: Rectangle {
            color: Theme.surfaceContainerHigh
            radius: Theme.radiusWidget
        }
    }
}
