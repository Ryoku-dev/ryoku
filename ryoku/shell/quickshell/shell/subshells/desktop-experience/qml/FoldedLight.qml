import QtQuick
import shell.services

ShaderEffect {
    id: root
    required property bool animate
    property color base: Qt.alpha(Theme.surface, 1)
    property color accent: Qt.alpha(Theme.primary, 1)
    property color light: Qt.alpha(Theme.onSurface, 1)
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
