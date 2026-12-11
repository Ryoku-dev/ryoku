pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import QtQuick.Controls as Controls
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons

Item {
    id: root
    required property real s
    required property var source
    property real now: Date.now()
    readonly property real lithicScale: s
    signal selected(int index)
    signal createRequested()

    function takeFocus() { createButton.forceActiveFocus(); }

    ColumnLayout {
        anchors.fill: parent
        spacing: LithicTokens.space.s3 * root.s
        RowLayout {
            Layout.fillWidth: true
            Label { text: I18n.tr("Fleet"); typeRole: "section"; Layout.fillWidth: true }
            Label { text: root.source ? String(root.source.contexts.count) : "0"; typeRole: "detail"; ink: Lithic.fg2 }
        }
        Flickable {
            id: scroll
            Layout.fillWidth: true
            Layout.fillHeight: true
            contentWidth: width
            contentHeight: fleet.height
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            Controls.ScrollBar.vertical: Controls.ScrollBar {}
            Column {
                id: fleet
                width: scroll.width
                spacing: LithicTokens.space.s2 * root.s
                Repeater {
                    model: root.source ? root.source.contexts : null
                    delegate: T.AbstractButton {
                        id: entry
                        required property int index
                        required property string name
                        required property string purpose
                        required property string glyph
                        required property bool controller
                        required property bool demo
                        required property bool scheduleEnabled
                        required property double nextCheckAt
                        readonly property bool selected: root.source && root.source.selectedIndex === index
                        readonly property string timing: !scheduleEnabled ? I18n.tr("Preview paused")
                            : nextCheckAt <= root.now ? I18n.tr("Preview due") : I18n.tr("Preview in %1 min").arg(Math.ceil((nextCheckAt - root.now) / 60000))
                        width: fleet.width
                        implicitHeight: entryBody.implicitHeight + LithicTokens.space.s3 * 2 * root.s
                        padding: LithicTokens.space.s3 * root.s
                        hoverEnabled: true
                        focusPolicy: Qt.StrongFocus
                        Accessible.role: Accessible.RadioButton
                        Accessible.name: name + ", " + (demo ? I18n.tr("Demo") : I18n.tr("Local draft"))
                        Accessible.description: purpose
                        Accessible.checked: selected
                        onClicked: root.selected(index)
                        function reveal() {
                            const maxY = Math.max(0, scroll.contentHeight - scroll.height);
                            if (y < scroll.contentY) scroll.contentY = Math.max(0, y);
                            else if (y + height > scroll.contentY + scroll.height)
                                scroll.contentY = Math.min(maxY, y + height - scroll.height);
                        }
                        onSelectedChanged: if (selected) Qt.callLater(entry.reveal)
                        onHeightChanged: if (selected) Qt.callLater(entry.reveal)
                        onActiveFocusChanged: if (activeFocus) entry.reveal()
                        background: Item {
                            FocusRing { anchors.fill: parent; keyboardFocusVisible: entry.visualFocus; cut: LithicTokens.cut.mid }
                            CutRect {
                                anchors.fill: parent
                                cut: LithicTokens.cut.mid
                                fill: entry.selected ? Lithic.sel : entry.hovered ? Lithic.stone3 : Lithic.planes().side
                                strokeColor: entry.selected ? Lithic.sel : Lithic.planes().cardStroke
                                strokeWidth: LithicTokens.size.hairline
                                ChiselColorBehavior on fill { duration: LithicTokens.motion.hoverIn }
                            }
                        }
                        contentItem: ColumnLayout {
                            id: entryBody
                            spacing: LithicTokens.space.s2 * root.s
                            RowLayout {
                                Layout.fillWidth: true
                                Glyph { name: entry.glyph; ink: entry.selected ? Lithic.onSel : Lithic.fg2 }
                                Label {
                                    Layout.fillWidth: true
                                    text: entry.name
                                    typeRole: "row"
                                    ink: entry.selected ? Lithic.onSel : Lithic.fg
                                    wrapMode: Text.Wrap
                                }
                            }
                            Label {
                                Layout.fillWidth: true
                                text: entry.demo ? I18n.tr("Demo") : I18n.tr("Local draft")
                                typeRole: "caption"
                                ink: entry.selected ? Lithic.onSel : Lithic.fg2
                            }
                            Label {
                                Layout.fillWidth: true
                                text: entry.controller ? I18n.tr("Fleet planning") : entry.timing
                                typeRole: "caption"
                                ink: entry.selected ? Lithic.onSel : Lithic.fg2
                                wrapMode: Text.Wrap
                            }
                        }
                    }
                }
            }
        }
        Plaque {
            id: createButton
            Layout.fillWidth: true
            small: true
            kind: "tonal"
            glyph: "add"
            text: I18n.tr("New bot")
            onClicked: root.createRequested()
        }
    }
}
