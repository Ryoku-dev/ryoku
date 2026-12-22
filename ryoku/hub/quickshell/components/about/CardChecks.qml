import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "CardSheet.js" as Sheet

// One row per check of a card file, failures first. The mark differs in shape as well as colour:
// a check, a triangle or a cross. The receiver's sheet and the author's own list are this part.
Column {
    id: root
    property var checks: []
    spacing: LithicTokens.space.s3

    Repeater {
        model: Sheet.rows(root.checks)
        delegate: Row {
            id: row
            required property var modelData
            readonly property string state: row.modelData.state
            width: root.width
            spacing: LithicTokens.space.s3
            Accessible.role: Accessible.ListItem
            Accessible.name: (row.state === "pass" ? I18n.tr("Passed") : row.state === "warn" ? I18n.tr("Warning") : I18n.tr("Failed"))
                + ": " + row.modelData.title + ". " + row.modelData.detail
            Glyph {
                id: mark
                name: row.state === "pass" ? "check_circle" : row.state === "warn" ? "warning" : "cancel"
                filled: true
                size: 22
                ink: row.state === "pass" ? Lithic.jade : row.state === "warn" ? Lithic.gold : Lithic.jasper
            }
            Column {
                width: parent.width - mark.width - parent.spacing
                spacing: 2
                Label {
                    width: parent.width
                    text: row.modelData.title
                    textFormat: Text.PlainText
                    typeRole: "label"
                    font.weight: Font.DemiBold
                    ink: row.state === "fail" ? Lithic.jasper : Lithic.fg
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    text: row.modelData.detail
                    textFormat: Text.PlainText
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
        }
    }
}
