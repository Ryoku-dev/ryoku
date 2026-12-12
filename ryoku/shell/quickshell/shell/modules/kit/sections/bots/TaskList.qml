pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Lithic as L
import Ryoku.Ui.Singletons

L.Section {
    id: root

    required property var tasks
    readonly property real unit: Lithic.scaleOf(root)

    title: I18n.tr("Tasks")
    ruled: true
    mark: String(tasks.length)

    ColumnLayout {
        anchors.left: parent.left
        anchors.right: parent.right
        spacing: LithicTokens.space.s2 * root.unit

        CutRect {
            visible: root.tasks.length > 0
            Layout.fillWidth: true
            implicitHeight: entries.implicitHeight + entries.anchors.margins * 2
            cut: LithicTokens.cut.large
            fill: Lithic.planes().card
            strokeColor: Lithic.planes().cardStroke
            strokeWidth: LithicTokens.size.hairline

            ColumnLayout {
                id: entries
                anchors.top: parent.top
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.margins: LithicTokens.space.s3 * root.unit
                spacing: LithicTokens.space.s2 * root.unit

                Repeater {
                    model: root.tasks
                    delegate: ColumnLayout {
                        id: entry
                        required property var modelData
                        required property int index
                        Layout.fillWidth: true
                        spacing: LithicTokens.space.s2 * root.unit

                        Rectangle {
                            visible: entry.index > 0
                            Layout.fillWidth: true
                            Layout.preferredHeight: LithicTokens.size.hairline
                            color: Lithic.vein
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            spacing: LithicTokens.space.s3 * root.unit

                            Glyph { name: "assignment"; ink: Lithic.fg2; size: LithicTokens.size.iconPlaqueIconSmall }

                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: 0

                                Label {
                                    Layout.fillWidth: true
                                    typeRole: "row"
                                    text: entry.modelData.title
                                    wrapMode: Text.Wrap
                                }

                                Label {
                                    Layout.fillWidth: true
                                    typeRole: "detail"
                                    text: entry.modelData.detail
                                    wrapMode: Text.Wrap
                                }
                            }
                        }
                    }
                }
            }
        }

        Label {
            visible: root.tasks.length === 0
            Layout.fillWidth: true
            text: I18n.tr("No tasks yet")
            typeRole: "caption"
            inkRole: "fg2"
        }
    }
}
