pragma ComponentBehavior: Bound
import QtQuick
import "Tidepool.js" as Sea

// Keep the static light field out of the animation loop. The world supplies the same
// six-second clock in Studio, capture and Binder, including pause and reduced motion.
Item {
    id: root
    readonly property var host: parent.stateData
    readonly property bool drawn: water.complete && shoal.complete

    component Layer: Canvas {
        property bool complete: false
        anchors.centerIn: parent
        width: 630
        height: 880
        scale: root.width / width
        antialiasing: true
        onPainted: complete = true
    }
    Layer {
        id: water
        property bool dark: root.host.night
        onDarkChanged: requestPaint()
        onPaint: Sea.water(getContext("2d"), dark)
    }
    Layer {
        id: shoal
        property real phase: root.host.phase
        property real yaw: root.host.yaw
        property real pitch: root.host.pitch
        property real zoom: root.host.zoom
        property real wind: root.host.wind
        property real amount: root.host.amount
        property real wave: root.host.ripple
        onPhaseChanged: requestPaint()
        onYawChanged: requestPaint()
        onPitchChanged: requestPaint()
        onZoomChanged: requestPaint()
        onWindChanged: requestPaint()
        onAmountChanged: requestPaint()
        onWaveChanged: requestPaint()
        onPaint: Sea.shoal(getContext("2d"), phase, yaw, pitch, zoom, wind, amount, wave, root.host.touch)
    }
}
