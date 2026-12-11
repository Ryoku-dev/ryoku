pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root
    required property real s
    property var tasks: []
    property int limit: 0
    readonly property real lithicScale: s
    readonly property var shown: limit > 0 ? tasks.slice(0, limit) : tasks
    spacing: LithicTokens.space.s3 * s
    Label { Layout.fillWidth: true; text: I18n.tr("Proposed tasks"); typeRole: "section"; wrapMode: Text.Wrap }
    Label {
        Layout.fillWidth: true
        text: I18n.tr("Examples to review, not a queue of running jobs.")
        typeRole: "detail"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
    Repeater {
        model: root.shown
        delegate: CutRect {
            id: task
            required property var modelData
            required property int index
            Layout.fillWidth: true
            implicitHeight: taskBody.implicitHeight + LithicTokens.space.s3 * 2 * root.s
            cut: LithicTokens.cut.mid
            fill: Lithic.planes().card
            strokeColor: Lithic.planes().cardStroke
            strokeWidth: LithicTokens.size.hairline
            ColumnLayout {
                id: taskBody
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.margins: LithicTokens.space.s3 * root.s
                spacing: LithicTokens.space.s2 * root.s
                RowLayout {
                    Layout.fillWidth: true
                    Glyph { name: "checklist"; ink: Lithic.fg2 }
                    Label { Layout.fillWidth: true; text: String(task.modelData.title); typeRole: "row"; wrapMode: Text.Wrap }
                }
                Label { Layout.fillWidth: true; text: String(task.modelData.detail); typeRole: "detail"; ink: Lithic.fg2; wrapMode: Text.Wrap }
                Label { text: I18n.tr("Proposed"); typeRole: "caption"; ink: Lithic.fg2 }
            }
        }
    }
    Label {
        visible: root.tasks.length === 0
        Layout.fillWidth: true
        text: I18n.tr("No tasks proposed for this local draft.")
        typeRole: "body"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
}
