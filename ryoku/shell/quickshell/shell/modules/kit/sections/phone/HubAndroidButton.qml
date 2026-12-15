pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Plaque {
    id: root

    property bool compact: false
    readonly property string brandFont: {
        const fonts = Qt.fontFamilies();
        return fonts.find(name => name.endsWith("Nerd Font Propo")) || fonts.find(name => name.endsWith("Nerd Font")) || "";
    }

    text: compact ? "" : I18n.tr("Get Android app")
    accessibleName: I18n.tr("Get Ryoku Hub for Android from GitHub")
    kind: "quiet"
    contentItem: Row {
        spacing: root.contentGap
        Glyph {
            anchors.verticalCenter: parent.verticalCenter
            name: root.brandFont ? "\uf09b" : "android"
            font.family: root.brandFont || Lithic.iconFamily(Lithic.styleOf(root))
            size: root.glyphSize
            ink: root.ink
        }
        Label {
            visible: !!root.text
            anchors.verticalCenter: parent.verticalCenter
            typeRole: "label"
            text: root.text
            ink: root.ink
        }
    }
}
