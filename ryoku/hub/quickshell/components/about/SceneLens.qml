pragma ComponentBehavior: Bound

import QtQuick

// One pass over the picture. Keep the trusted code and pin outside this texture.
ShaderEffect {
    id: lens
    required property Item input
    required property var settings
    required property vector2d tilt
    required property real seconds
    property bool printed: false
    readonly property real moodIndex: Math.max(0, ["", "noir", "tide", "ember", "signal"].indexOf(settings.mood))
    property vector4d light: Qt.vector4d(moodIndex, settings.amount ?? .8, settings.wind || 0, printed ? 1 : 0)
    readonly property real finishIndex: Math.max(0, ["", "spectrum", "shatter", "emboss", "silk", "radial", "glass", "hologram"].indexOf(settings.finish))
    readonly property real effectIndex: printed && settings.filter !== "ascii" ? 0
        : Math.max(0, ["", "ascii", "pixel", "dither", "press", "duotone"].indexOf(settings.filter))
    readonly property bool applied: (finishIndex > 0 || effectIndex > 0 || moodIndex > 0) && GraphicsInfo.api !== GraphicsInfo.Software
    visible: applied
    property var source: ShaderEffectSource {
        sourceItem: lens.applied ? lens.input : null
        hideSource: lens.applied
        textureSize: Qt.size(1260, 1760)
        smooth: true
    }
    property vector4d params: Qt.vector4d(finishIndex, effectIndex, settings.strength ?? .65, settings.grain ?? .4)
    property vector4d spot: Qt.vector4d(["", "rim", "ink", "spot"].indexOf(settings.foilMask),
        settings.spotX || 0, settings.spotY || 0, settings.radius || .22)
    property vector4d motion: Qt.vector4d(tilt.x, tilt.y, seconds, printed ? .65 : 1)
    fragmentShader: Qt.resolvedUrl("../../shaders/scene.frag.qsb")
}
