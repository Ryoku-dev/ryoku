pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Item {
    id: root

    required property string message
    required property bool outgoing
    required property string botName

    readonly property real unit: Lithic.scaleOf(root)
    readonly property real inset: LithicTokens.space.s2 * unit
    readonly property real bubbleWidth: Math.min(width * 0.75, outgoingText.implicitWidth + 2 * inset)

    implicitHeight: outgoing ? outgoingText.implicitHeight + 2 * inset : reply.implicitHeight

    CutRect {
        visible: root.outgoing
        anchors.right: parent.right
        width: root.bubbleWidth
        height: root.implicitHeight
        cut: LithicTokens.cut.mid
        fill: Lithic.stone3
        strokeColor: Lithic.planes().cardStroke
        strokeWidth: LithicTokens.size.hairline

        Label {
            id: outgoingText
            x: root.inset
            y: root.inset
            width: Math.max(0, parent.width - 2 * root.inset)
            text: root.message
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            Accessible.name: I18n.tr("You said %1").arg(text)
        }
    }

    Label {
        id: reply
        visible: !root.outgoing
        width: Math.min(parent.width, 600 * root.unit)
        text: root.message
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        Accessible.name: I18n.tr("%1 replied. %2").arg(root.botName).arg(text)
    }
}
