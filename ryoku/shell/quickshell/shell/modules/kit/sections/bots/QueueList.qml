pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic
import Ryoku.Ui.Singletons

// Messages that go out when the current reply ends.
ColumnLayout {
    id: root

    property var queued: []
    property bool busy: false
    readonly property real unit: Lithic.scaleOf(root)
    signal removed(string id)
    signal sendRequested()

    visible: queued.length > 0
    spacing: LithicTokens.space.s1 * unit

    RowLayout {
        Layout.fillWidth: true

        Label {
            Layout.fillWidth: true
            text: root.busy ? I18n.tr("Sends when this reply ends") : I18n.tr("Waiting to send")
            typeRole: "caption"
            inkRole: "fg2"
        }
        Plaque {
            visible: !root.busy
            small: true
            kind: "tonal"
            text: I18n.tr("Send now")
            onClicked: root.sendRequested()
        }
    }
    Repeater {
        model: ScriptModel {
            values: root.queued
            objectProp: "id"
        }
        delegate: CutRect {
            id: entry
            required property var modelData

            Layout.fillWidth: true
            implicitHeight: line.implicitHeight
            part: "field"
            fill: Lithic.field

            RowLayout {
                id: line
                width: parent.width
                spacing: LithicTokens.space.s2 * root.unit

                Glyph {
                    Layout.leftMargin: LithicTokens.space.s2 * root.unit
                    name: "schedule_send"
                    size: 16
                    ink: Lithic.fg2
                }
                Label {
                    Layout.fillWidth: true
                    text: entry.modelData.text.replace(/\s+/g, " ")
                    typeRole: "detail"
                    inkRole: "fg"
                }
                IconPlaque {
                    small: true
                    kind: "quiet"
                    glyph: "close"
                    accessibleName: I18n.tr("Remove %1 from the queue").arg(entry.modelData.text)
                    onClicked: root.removed(entry.modelData.id)
                }
            }
        }
    }
}
