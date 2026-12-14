import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string title: ""
    // a ruled head draws a hairline from the title to the section's far edge, and a mark (an
    // ordinal, a count) stands at its end in mono: the head of a sheet's part. Only the
    // engraved style draws either
    property bool ruled: false
    property string mark: ""
    default property alias content: body.data
    readonly property alias bodyItem: body

    readonly property real contentImplicitWidth: {
        var maximum = 0;
        for (var i = 0; i < body.children.length; ++i)
            maximum = Math.max(maximum, body.children[i].implicitWidth || 0);
        return maximum;
    }
    readonly property real contentImplicitHeight: {
        var maximum = 0;
        for (var i = 0; i < body.children.length; ++i)
            maximum = Math.max(maximum, body.children[i].implicitHeight || 0);
        return maximum;
    }

    implicitWidth: Math.max(titleLabel.implicitWidth, contentImplicitWidth)
    implicitHeight: titleLabel.implicitHeight + root._s.size.slabTitleGap
        + contentImplicitHeight + root._s.size.slabBelow

    Label {
        id: titleLabel
        anchors.left: parent.left
        anchors.leftMargin: root._s.size.sectionInset
        anchors.top: parent.top
        text: root.title
        typeRole: root._s.look.layer ? "group" : "section"
        ink: Lithic.paint("section", root._s)
    }
    Label {
        id: markLabel
        visible: root.mark.length > 0 && root._s.look.engraved
        anchors.right: parent.right
        anchors.verticalCenter: titleLabel.verticalCenter
        text: root.mark
        typeRole: "monoSm"
        inkRole: "fg3"
    }
    Rectangle {
        visible: root.ruled && root._s.look.engraved && root.title.length > 0
        anchors.verticalCenter: titleLabel.verticalCenter
        x: titleLabel.width + LithicTokens.space.s3
        width: Math.max(0, (markLabel.visible ? markLabel.x - LithicTokens.space.s3 : root.width) - x)
        height: root._s.size.hairline
        color: Lithic.vein
    }

    Item {
        id: body
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: titleLabel.bottom
        anchors.topMargin: root._s.size.slabTitleGap
        height: root.contentImplicitHeight
    }
}
