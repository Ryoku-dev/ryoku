import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string title: ""
    property int count: 0

    visible: count > 0
    implicitHeight: root._s.size.groupHeaderTop
        + Math.max(titleLabel.implicitHeight, countLabel.implicitHeight)
        + root._s.size.groupHeaderBottom
    implicitWidth: titleLabel.implicitWidth + countLabel.implicitWidth
        + root._s.size.groupHeaderLeft
        + root._s.size.groupHeaderRight
        + LithicTokens.space.s2

    Label {
        id: titleLabel
        anchors.left: parent.left
        anchors.leftMargin: root._s.size.groupHeaderLeft
        anchors.top: parent.top
        anchors.topMargin: root._s.size.groupHeaderTop
        text: root.title
        typeRole: "group"
        inkRole: "fg3"
    }

    Label {
        id: countLabel
        anchors.right: parent.right
        anchors.rightMargin: root._s.size.groupHeaderRight
        anchors.top: titleLabel.top
        text: root.count
        typeRole: "caption"
        numeric: true
        inkRole: "fg3"
    }
}
