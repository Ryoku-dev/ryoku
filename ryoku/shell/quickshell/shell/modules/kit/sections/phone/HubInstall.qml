pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

GridLayout {
    id: root

    required property var panel
    readonly property real s: panel.s
    readonly property string releases: "https://github.com/Ryoku-dev/ryoku-hub-companion/releases"
    columns: width >= 650 * s ? 2 : 1
    columnSpacing: LithicTokens.space.s6 * s
    rowSpacing: LithicTokens.space.s5 * s
    onVisibleChanged: if (visible) { enter.play(); scan.play(); }

    Column {
        id: steps
        Layout.fillWidth: true
        Layout.alignment: Qt.AlignVCenter
        spacing: LithicTokens.space.s4 * root.s
        Reveal { id: enter; item: steps }

        Row {
            spacing: LithicTokens.space.s2 * root.s
            Glyph { name: "android"; ink: Lithic.sel; size: 24 }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                typeRole: "group"
                stamp: true
                text: I18n.tr("Android 10 or later")
            }
        }
        Label {
            width: parent.width
            typeRole: "sentence"
            text: I18n.tr("Get Ryoku Hub")
            wrapMode: Text.Wrap
        }
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: I18n.tr("Scan with your phone’s camera to open GitHub Releases. Under Assets, tap the .apk file to install Ryoku Hub.")
        }
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            ink: Lithic.fg2
            text: I18n.tr("Then return here to pair your phone with this desktop.")
        }
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2 * root.s
            Plaque {
                glyph: "open_in_new"
                text: I18n.tr("Open GitHub")
                onClicked: root.panel.act("github")
            }
            Plaque {
                glyph: "arrow_back"
                kind: "line"
                text: root.panel.setup ? I18n.tr("Back to pairing") : I18n.tr("Back to Phone")
                onClicked: root.panel.act("back")
            }
        }
    }
    Image {
        id: qr
        Layout.alignment: Qt.AlignCenter
        Layout.preferredWidth: Math.min(root.width, Math.round(270 * root.s))
        Layout.preferredHeight: Layout.preferredWidth
        source: "hub-android.png"
        smooth: false
        Accessible.role: Accessible.Graphic
        Accessible.name: I18n.tr("Scan to download Ryoku Hub for Android from GitHub")
        Accessible.description: root.releases
        Reveal { id: scan; item: qr; order: 1 }
    }
}
