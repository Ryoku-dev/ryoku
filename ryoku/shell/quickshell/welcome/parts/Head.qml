import QtQuick
import Lithic

// a page's head: the folio number on a short accent rule, the title, and an optional lead.
// The title wraps to the width it is given; enter() lets the three rise in turn
Item {
    id: root

    property string number: ""
    property string title: ""
    property string lead: ""
    property real titleSize: 44

    implicitWidth: Math.max(numberRow.implicitWidth, titleLabel.implicitWidth,
                            root.lead.length > 0 ? Math.min(520, leadLabel.implicitWidth) : 0)
    implicitHeight: column.implicitHeight

    function enter() {
        numberReveal.play();
        titleReveal.play();
        if (root.lead.length > 0)
            leadReveal.play();
    }

    Column {
        id: column
        width: root.width
        spacing: 14

        Row {
            id: numberRow
            spacing: 10

            Label {
                id: numberLabel
                anchors.verticalCenter: parent.verticalCenter
                text: root.number
                typeRole: "monoSm"
                ink: Lithic.fg3
                numeric: true
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 24
                height: 1
                color: Lithic.sel
            }
        }

        Label {
            id: titleLabel
            width: column.width
            text: root.title
            typeRole: "title"
            ink: Lithic.fg
            font.pixelSize: Math.round(root.titleSize)
            font.weight: Font.DemiBold
            lineHeight: Math.round(root.titleSize * 1.08)
            wrapMode: Text.WordWrap
            elide: Text.ElideNone
        }

        Label {
            id: leadLabel
            visible: root.lead.length > 0
            width: Math.min(520, column.width)
            text: root.lead
            typeRole: "body"
            ink: Lithic.fg2
            wrapMode: Text.WordWrap
            elide: Text.ElideNone
        }
    }

    Reveal { id: numberReveal; item: numberRow; order: 0 }
    Reveal { id: titleReveal; item: titleLabel; order: 1 }
    Reveal { id: leadReveal; item: leadLabel; order: 2 }
}
