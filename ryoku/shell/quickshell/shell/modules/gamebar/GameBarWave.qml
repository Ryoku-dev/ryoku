pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import shell.services
import Lithic

// Horizontal Material 3 Expressive wavy level bar: a flowing squiggle track
// along the filled portion that ripples smoothly while live and flattens under
// reduced motion or when idle.
Item {
    id: root

    property real value: 0
    property color ink: Lithic.sel
    property color trackInk: Lithic.container
    property bool flowing: true
    property real u: 1

    readonly property real clamped: Math.max(0, Math.min(1, root.value))
    property real level: 0
    Behavior on level {
        NumberAnimation {
            duration: Lithic.duration(360)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.05, 0.7, 0.1, 1, 1, 1]
        }
    }
    Component.onCompleted: root.level = Qt.binding(() => root.clamped)

    readonly property real trackH: Math.max(4, Math.round(4 * root.u))
    readonly property real waveAmp: Math.max(1.8, 2.2 * root.u)
    readonly property real wavelength: Math.max(12, 16 * root.u)
    readonly property bool animateWave: root.flowing && !Lithic.reduceMotion && !Perf.reduceMotion && root.visible && root.level > 0.02

    property real phase: 0
    NumberAnimation on phase {
        from: 0
        to: root.wavelength
        duration: 1100
        loops: Animation.Infinite
        running: root.animateWave
    }

    implicitHeight: Math.round(12 * root.u)

    // Unfilled pill track
    Rectangle {
        anchors.verticalCenter: parent.verticalCenter
        x: Math.min(parent.width, Math.max(0, root.level * parent.width + 4 * root.u))
        width: Math.max(0, parent.width - x)
        height: root.trackH
        radius: height / 2
        color: root.trackInk
    }

    // Stop dot at the right end of the track (M3 Expressive signature)
    Rectangle {
        visible: root.level < 0.94
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: root.trackH
        height: root.trackH
        radius: height / 2
        color: root.ink
        opacity: 0.7
    }

    // Filled wavy stroke
    Item {
        id: waveClip
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: Math.max(0, root.level * parent.width)
        clip: true

        Shape {
            x: -root.phase
            y: 0
            width: waveClip.width + root.wavelength * 2
            height: waveClip.height
            preferredRendererType: Shape.CurveRenderer

            ShapePath {
                fillColor: "transparent"
                strokeColor: root.ink
                strokeWidth: root.trackH
                capStyle: ShapePath.RoundCap
                PathSvg {
                    path: {
                        const w = root.wavelength;
                        const mid = waveClip.height / 2;
                        const a = root.animateWave ? root.waveAmp : 0;
                        const turns = Math.ceil((waveClip.width + w * 2) / w) + 1;
                        let d = "M 0 " + mid;
                        for (let i = 0; i < turns; i++) {
                            const x = i * w;
                            d += " Q " + (x + w * 0.25) + " " + (mid - a) + " " + (x + w * 0.5) + " " + mid;
                            d += " Q " + (x + w * 0.75) + " " + (mid + a) + " " + (x + w) + " " + mid;
                        }
                        return d;
                    }
                }
            }
        }
    }
}
