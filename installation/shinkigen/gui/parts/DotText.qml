import QtQuick
import Lithic
import "../core"

// text in any script set as a dot matrix: the text is drawn white into a texture and
// dottext.frag lays round dots on a `pitch` grid, each as large as the text covers its
// cell. `reveal` (0..1) grows the dots in a scattered order, the newest briefly in the
// accent; play() runs it. Its size is the text's. Without a shader backend it is the
// plain text
Item {
    id: root

    property string text: ""
    property real pixelSize: 32
    // the dot spacing in pixels
    property real pitch: Math.max(1.5, root.pixelSize / 16)
    property color ink: Lithic.fg
    property color accent: Lithic.sel
    property real reveal: 1
    property string font: Lithic.font.sans
    property int weight: Font.Medium
    property real letterSpacing: 0
    property bool ambient: false
    // grow the dots again whenever the text changes
    property bool autoPlay: false
    readonly property bool running: growing.running

    readonly property bool _soft: GraphicsInfo.api === GraphicsInfo.Software
    property real _time: 0

    implicitWidth: Math.ceil(glyphs.implicitWidth)
    implicitHeight: Math.ceil(glyphs.implicitHeight)

    function play() {
        growing.stop();
        if (Lithic.reduceMotion || Look.lite) {
            root.reveal = 1;
            return;
        }
        root.reveal = 0;
        growing.start();
    }

    onTextChanged: {
        if (root.autoPlay)
            root.play();
    }

    NumberAnimation {
        id: growing
        target: root
        property: "reveal"
        from: 0
        to: 1
        duration: 640
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
    }

    // the dots' faint life runs on this clock, only while the screen is alive
    FrameAnimation {
        running: root.visible && !root._soft && !Lithic.reduceMotion && !Look.lite && root.ambient
        onTriggered: root._time += Math.min(0.1, frameTime)
    }

    Text {
        id: glyphs
        width: root.width
        height: root.height
        text: root.text
        textFormat: Text.PlainText
        // white coverage for the shader; the text itself only without one
        color: root._soft ? root.ink : "white"
        font.family: root.font
        font.pixelSize: Math.max(1, Math.round(root.pixelSize))
        font.weight: root.weight
        font.letterSpacing: root.letterSpacing
        font.hintingPreference: Font.PreferNoHinting
        renderType: Text.QtRendering
        verticalAlignment: Text.AlignVCenter
        opacity: root._soft ? root.reveal : 1
    }

    ShaderEffectSource {
        id: coverage
        sourceItem: root._soft ? null : glyphs
        hideSource: !root._soft
        live: true
        smooth: true
        visible: false
    }

    ShaderEffect {
        id: dots
        anchors.fill: parent
        visible: !root._soft && root.text.length > 0

        property var source: coverage
        property size size: Qt.size(dots.width, dots.height)
        property real pitch: Math.max(1, root.pitch)
        property color ink: root.ink
        property color accent: root.accent
        property real reveal: root.reveal
        property real time: root.ambient ? root._time : 0

        fragmentShader: Qt.resolvedUrl("../shaders/dottext.frag.qsb")
    }
}
