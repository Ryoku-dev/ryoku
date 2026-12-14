import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property Component form: null
    property Component aside: null
    readonly property bool wide: width >= root._s.size.draftWideAt
        && aside !== null
    readonly property real asideWidth: wide
        ? Math.max(root._s.size.draftAsideMin,
                   Math.min(root._s.size.draftAsideMax,
                            width * root._s.size.draftAsideFraction))
        : Math.min(width, root._s.size.draftAsideBelow)
    readonly property real formWidth: wide
        ? Math.min(root._s.size.draftFormMax,
                   width - asideWidth - LithicTokens.space.s5)
        : Math.min(width, root._s.size.draftFormMax)

    implicitWidth: root._s.size.draftWideAt
    implicitHeight: wide
        ? Math.max(formLoader.implicitHeight, asideLoader.implicitHeight)
        : formLoader.implicitHeight
          + (asideLoader.active
             ? LithicTokens.space.s5 + asideLoader.implicitHeight
             : 0)

    Loader {
        id: formLoader
        active: root.form !== null
        sourceComponent: root.form
        width: root.formWidth
        anchors.left: parent.left
        anchors.top: parent.top
    }

    Loader {
        id: asideLoader
        active: root.aside !== null
        sourceComponent: root.aside
        width: root.asideWidth
        anchors.left: root.wide ? formLoader.right : parent.left
        anchors.leftMargin: root.wide ? LithicTokens.space.s5 : 0
        anchors.top: root.wide ? parent.top : formLoader.bottom
        anchors.topMargin: root.wide ? 0 : LithicTokens.space.s5
    }
}
