pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root
    required property real s
    readonly property real lithicScale: s
    spacing: LithicTokens.space.s3 * s
    Glyph { name: "shield"; ink: Lithic.fg2 }
    Label { Layout.fillWidth: true; text: I18n.tr("Execution stays off"); typeRole: "section"; wrapMode: Text.Wrap }
    Label {
        Layout.fillWidth: true
        text: I18n.tr("No file deletion, RAM cleanup, background checks or model calls. These are proposed tasks, not system readings.")
        typeRole: "detail"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
    Plaque {
        small: true
        kind: "quiet"
        text: I18n.tr("Run unavailable")
        glyph: "play_arrow"
        enabled: false
        accessibleName: I18n.tr("Run unavailable: demo only, execution disabled")
    }
    Label { Layout.fillWidth: true; text: I18n.tr("Engine & permissions"); typeRole: "row"; wrapMode: Text.Wrap }
    Label {
        Layout.fillWidth: true
        text: I18n.tr("Settings owns engines, harnesses, credentials, activation and policy. Opening it does not activate this demo.")
        typeRole: "detail"
        ink: Lithic.fg2
        wrapMode: Text.Wrap
    }
    Plaque { small: true; kind: "tonal"; glyph: "settings"; text: I18n.tr("Bot settings"); onClicked: Bus.run("hub open agents") }
}
