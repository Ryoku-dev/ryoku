pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import shell.services

Item {
    id: root
    required property Item sample
    required property real curve
    required property real scrollX
    property real strength: 1
    property bool hideSample: false
    property real tint: Math.min(.92,.25 + Preferences.get("glassTint") / 100 * .8)
    property real blurPixels: Preferences.get("glassBlur")+11
    property real liquid: Preferences.get("glassLiquid") / 100
    property bool ready: !!sample && !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software && fx.status !== ShaderEffect.Error
    readonly property real margin: 82
    readonly property real ds: blurPixels >= 8 ? .5 : 1
    readonly property point origin: {
        void scrollX; void width; void height; void sample.width; void sample.height
        return mapToItem(sample, 0, 0)
    }
    readonly property rect capture: Qt.rect(Math.max(0,origin.x-margin),Math.max(0,origin.y-margin),
        Math.max(1,Math.min(sample.width,origin.x+width+margin)-Math.max(0,origin.x-margin)),
        Math.max(1,Math.min(sample.height,origin.y+height+margin)-Math.max(0,origin.y-margin)))
    ShaderEffectSource {
        id: crop
        sourceItem: root.ready ? root.sample : null
        sourceRect: root.capture
        textureSize: Qt.size(Math.max(1,Math.round(root.capture.width*root.ds)),Math.max(1,Math.round(root.capture.height*root.ds)))
        live: root.visible && root.ready
        hideSource: root.hideSample
        visible: false
        smooth: true
    }
    MultiEffect {
        id: preblur
        source: crop
        width: root.capture.width*root.ds
        height: root.capture.height*root.ds
        blurEnabled: true
        blurMax: 64
        blur: Math.min(1,root.blurPixels*1.4*root.ds/64)
        autoPaddingEnabled: false
        visible: false
    }
    ShaderEffectSource {
        id: blurred
        sourceItem: preblur
        live: root.visible && root.ready
        visible: false
        mipmap: true
        smooth: true
    }
    ShaderEffect {
        id: fx
        anchors.fill: parent
        visible: root.ready
        fragmentShader: Qt.resolvedUrl("liquidglass.frag.qsb")
        property variant src: blurred
        property vector2d itemSize: Qt.vector2d(width,height)
        property vector2d glassSize: itemSize
        property vector2d srcSize: Qt.vector2d(root.capture.width,root.capture.height)
        property vector2d srcOffset: Qt.vector2d(root.origin.x-root.capture.x,root.origin.y-root.capture.y)
        property real pad: 0
        property real radius: root.curve
        property real bezel: Math.min(Math.min(width,height)*.36,26)
        property real thickness: 30*root.liquid*root.strength
        property real dispersion: .06*root.liquid*root.strength
        property real magnify: .08*root.liquid*Math.min(1,90/Math.max(1,height))
        property real rim: .45
        property real grain: .00225
        property real blurPx: 1
        property real tintMix: root.tint
        property real saturation: 1.25
        property real dark: 1
        property real debug: 0
        property real shadowAmt: 0
        property real flatInner: 1
        property real rimTint: 1
        property real ringW: 0
        onStatusChanged: if(status===ShaderEffect.Error)console.warn(log)
    }
    Rectangle {
        anchors.fill:parent
        visible:!root.ready
        radius:root.curve
        color:"#cf292a2e"
    }
    CornerBorder {
        anchors.fill:parent
        cornerR:root.curve
        tint:"#8a9ab5"
        lineW:.8
    }
}
