import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string kind: "list"
    property real inset: 0
    property color fill: Lithic.paint(kind === "work" ? "pane" : "listPane", root._s)
    default property alias content: contentItem.data
    readonly property alias bodyItem: contentItem

    readonly property real contentImplicitWidth: {
        var maximum = 0;
        for (var i = 0; i < contentItem.children.length; ++i)
            maximum = Math.max(maximum, contentItem.children[i].implicitWidth || 0);
        return maximum;
    }
    readonly property real contentImplicitHeight: {
        var maximum = 0;
        for (var i = 0; i < contentItem.children.length; ++i)
            maximum = Math.max(maximum, contentItem.children[i].implicitHeight || 0);
        return maximum;
    }

    implicitWidth: contentImplicitWidth + inset * 2
    implicitHeight: contentImplicitHeight + inset * 2

    // a pane is a step off the ground, and its vein hairline keeps its cut crisp
    CutRect {
        anchors.fill: parent
        fill: root.fill
        strokeColor: Lithic.paint("paneStroke", root._s)
        strokeWidth: root._s.size.hairline
        part: "pane"
        cutBottomLeft: 0
        cutBottomRight: 0
    }

    Item {
        id: contentItem
        anchors.fill: parent
        anchors.margins: root.inset
    }
}
