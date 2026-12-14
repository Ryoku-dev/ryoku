import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property string glyph: "inbox"
    property string title: Lithic.tr("Nothing here yet")
    property string body: Lithic.tr("Create the first item to continue.")
    property var actions: []

    signal actionTriggered(int index)

    implicitWidth: root._s.size.emptyBodyMax
    implicitHeight: content.implicitHeight

    Column {
        id: content
        anchors.centerIn: parent
        width: Math.min(root.width, root._s.size.emptyBodyMax)
        spacing: LithicTokens.space.s2

        CutRect {
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.max(root._s.size.emptyIcon, root._s.look.layer ? 0 : root._s.size.emptyFrame)
            height: width
            fill: "transparent"
            strokeColor: root._s.look.layer ? "transparent" : Lithic.vein
            strokeWidth: root._s.size.hairline
            cut: LithicTokens.cut.large

            Glyph {
                anchors.centerIn: parent
                name: root.glyph
                size: root._s.size.emptyIcon
                ink: Lithic.fg3
            }
        }

        Label {
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.title
            typeRole: "title"
        }

        Label {
            width: parent.width
            text: root.body
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            horizontalAlignment: Text.AlignHCenter
        }

        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: LithicTokens.space.s2

            Repeater {
                model: root.actions
                delegate: Plaque {
                    required property var modelData
                    required property int index
                    text: modelData.text || ""
                    kind: modelData.kind || (index === 0 ? "gold" : "line")
                    glyph: modelData.glyph || ""
                    enabled: modelData.enabled === undefined || modelData.enabled
                    onClicked: root.actionTriggered(index)
                }
            }
        }
    }
}
