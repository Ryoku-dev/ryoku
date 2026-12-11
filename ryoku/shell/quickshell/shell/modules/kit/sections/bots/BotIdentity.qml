pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

CutRect {
    id: root
    required property real s
    property var context: null
    readonly property real lithicScale: s
    readonly property var planes: Lithic.planes()
    signal editRequested()
    implicitHeight: body.implicitHeight + LithicTokens.space.s4 * 2 * s
    cut: LithicTokens.cut.large
    fill: planes.card
    strokeColor: planes.cardStroke
    strokeWidth: LithicTokens.size.hairline

    ColumnLayout {
        id: body
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: LithicTokens.space.s4 * root.s
        spacing: LithicTokens.space.s3 * root.s
        RowLayout {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s3 * root.s
            CutRect {
                Layout.preferredWidth: LithicTokens.space.s6 * 2 * root.s
                Layout.preferredHeight: width
                cut: LithicTokens.cut.mid
                fill: Lithic.container
                Glyph { anchors.centerIn: parent; name: root.context ? root.context.glyph : "smart_toy"; size: LithicTokens.space.s6; ink: Lithic.containerInk }
            }
            ColumnLayout {
                Layout.fillWidth: true
                spacing: LithicTokens.space.s1 * root.s
                Label {
                    Layout.fillWidth: true
                    text: root.context && root.context.demo ? I18n.tr("Demo") : I18n.tr("Local draft")
                    typeRole: "caption"
                    ink: Lithic.fg2
                }
                Label {
                    Layout.fillWidth: true
                    text: root.context ? root.context.name : I18n.tr("Bots")
                    typeRole: "section"
                    wrapMode: Text.Wrap
                }
            }
        }
        Label {
            Layout.fillWidth: true
            text: root.context ? root.context.purpose : ""
            typeRole: "body"
            wrapMode: Text.Wrap
        }
        RowLayout {
            Layout.fillWidth: true
            Label {
                Layout.fillWidth: true
                text: I18n.tr("Not running")
                typeRole: "detail"
                ink: Lithic.fg2
                wrapMode: Text.Wrap
            }
            Plaque { small: true; kind: "quiet"; glyph: "edit"; text: I18n.tr("Edit"); onClicked: root.editRequested() }
        }
    }
}
