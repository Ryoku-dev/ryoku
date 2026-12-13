import QtQuick
import shell.services

ShaderEffect {
    id: root
    required property bool animate
    property color base: ["#080b20", "#14091f", "#081b1f", Theme.surface][Preferences.get("palette")]
    property color accent: ["#3534ed", "#a042e0", "#168c99", Theme.primary][Preferences.get("palette")]
    property color light: ["#a4acff", "#e2b9ff", "#a6f8e3", Theme.onSurface][Preferences.get("palette")]
    property real phase: 0.6
    property real aspect: width / Math.max(1, height)
    fragmentShader: Qt.resolvedUrl("folds.frag.qsb")
    SequentialAnimation on phase {
        running: root.animate && !Preferences.reduced && !Presence.dark
        loops: Animation.Infinite
        NumberAnimation { to: 1.55; duration: Math.max(1, Preferences.ms(18000)); easing.type: Easing.InOutSine }
        NumberAnimation { to: 0.6; duration: Math.max(1, Preferences.ms(18000)); easing.type: Easing.InOutSine }
    }
}
