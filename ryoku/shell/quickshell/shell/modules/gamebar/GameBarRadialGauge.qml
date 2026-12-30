pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import Lithic
import "look"

Item {
    id: root

    property string label: ""
    property string secondary: ""
    property bool secondaryHot: false
    property real value: 0
    property bool available: true
    property string unavailableText: "n/a"
    property color accent: GameBarTone.select
    property bool live: true
    property bool animate: true

    readonly property real s: Lithic.scaleOf(root)
    // keep inner text proportional to actual rendered diameter or digits eat the ticks
    readonly property real dialScale: Math.max(0.45 * root.s,
        Math.min(root.s * 1.35, Math.min(width, height) / 112))
    readonly property real clamped: root.available ? Math.max(0, Math.min(1, root.value)) : 0
    readonly property int percent: Math.round(root.clamped * 100)
    readonly property color activeInk: root.clamped >= 0.9 ? GameBarTone.amber : root.accent

    property real shownVal: 0
    Behavior on shownVal {
        enabled: root.animate && !GameBarTone.reduceMotion && !Perf.reduceMotion
        NumberAnimation {
            duration: GameBarTone.dur(GameBarTone.material ? 360 : 240)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: GameBarTone.material ? GameBarTone.springDefault : Lithic.curveMove
        }
    }
    Component.onCompleted: root.shownVal = Qt.binding(() => root.clamped)

    implicitWidth: Math.round(112 * root.s)
    implicitHeight: Math.round(112 * root.s)

    Canvas {
        id: dial
        anchors.fill: parent

        property real v: root.shownVal
        property color fillInk: root.activeInk
        property color trackInk: GameBarTone.field
        property color tickInk: GameBarTone.line
        property string design: GameBarTone.design

        onVChanged: requestPaint()
        onFillInkChanged: requestPaint()
        onTrackInkChanged: requestPaint()
        onTickInkChanged: requestPaint()
        onDesignChanged: requestPaint()
        onWidthChanged: requestPaint()
        onHeightChanged: requestPaint()

        onPaint: {
            const c = getContext("2d");
            c.reset();
            if (width <= 8 || height <= 8)
                return;

            const cx = width / 2;
            const cy = height * 0.52;
            const r = Math.max(12, Math.min(width, height) * 0.41);
            const startA = Math.PI * 0.78;
            const spanA = Math.PI * 1.44;
            const endA = startA + spanA;
            const valA = startA + spanA * Math.max(0, Math.min(1, v));

            if (design === "lithic") {
                // 24 engraved architectural radial ticks
                const steps = 24;
                const innerR = r - 7 * root.dialScale;
                const outerR = r + 1 * root.dialScale;
                for (let i = 0; i <= steps; i++) {
                    const frac = i / steps;
                    const a = startA + spanA * frac;
                    const major = i % 6 === 0;
                    const lit = frac <= v + 0.005 && v > 0.005;
                    const r0 = major ? innerR - 3 * root.dialScale : innerR;
                    c.strokeStyle = lit ? fillInk : tickInk;
                    c.lineWidth = Math.max(1, (major ? 2 : 1.3) * root.dialScale);
                    c.beginPath();
                    c.moveTo(cx + Math.cos(a) * r0, cy + Math.sin(a) * r0);
                    c.lineTo(cx + Math.cos(a) * outerR, cy + Math.sin(a) * outerR);
                    c.stroke();
                }
                // Crisp hairline outer rim arc
                c.strokeStyle = Lithic.alpha(fillInk, 0.35);
                c.lineWidth = Math.max(1, root.dialScale);
                c.beginPath();
                c.arc(cx, cy, outerR + 3 * root.dialScale, startA, valA);
                c.stroke();
            } else {
                const thick = design === "material" ? Math.max(4, 7 * root.dialScale)
                    : (design === "fluent" ? Math.max(3, 4 * root.dialScale) : Math.max(3.5, 5 * root.dialScale));
                c.lineCap = "round";
                // Track arc
                c.strokeStyle = trackInk;
                c.lineWidth = thick;
                c.beginPath();
                c.arc(cx, cy, r, startA, endA);
                c.stroke();

                // Active arc
                if (v > 0.005) {
                    c.strokeStyle = fillInk;
                    c.lineWidth = thick;
                    c.beginPath();
                    c.arc(cx, cy, r, startA, valA);
                    c.stroke();
                }

                // Material stop dot at track end
                if (design === "material" && v < 0.94) {
                    c.fillStyle = fillInk;
                    c.beginPath();
                    c.arc(cx + Math.cos(endA) * r, cy + Math.sin(endA) * r, thick * 0.32, 0, Math.PI * 2);
                    c.fill();
                }
            }
        }
    }

    // Center numeric readout
    Column {
        anchors.centerIn: parent
        anchors.verticalCenterOffset: -Math.round(2 * root.dialScale)
        spacing: Math.round(1 * root.dialScale)

        Label {
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.label
            typeRole: GameBarTone.lithic ? "monoSm" : "caption"
            font.pixelSize: Math.max(7, Math.round(9.5 * root.dialScale))
            lineHeight: Math.max(9, Math.round(12 * root.dialScale))
            font.capitalization: GameBarTone.lithic ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: GameBarTone.lithic ? 0.9 : 0
            inkRole: "fg3"
        }

        Row {
            visible: GameBarTone.lithic && root.available
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: Math.round(1 * root.dialScale)

            GameBarOdometer {
                anchors.verticalCenter: parent.verticalCenter
                value: root.percent
                digits: root.percent >= 100 ? 3 : 2
                size: Math.max(11, Math.round(19 * root.dialScale))
                ink: GameBarTone.ink
                animate: root.animate && !Perf.reduceMotion
            }
            Label {
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(2 * root.dialScale)
                text: "%"
                typeRole: "monoSm"
                font.pixelSize: Math.max(8, Math.round(10 * root.dialScale))
                inkRole: "fg3"
            }
        }

        Label {
            visible: !GameBarTone.lithic || !root.available
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.available ? (root.percent + "%") : root.unavailableText
            typeRole: "section"
            font.pixelSize: Math.max(12, Math.round(20 * root.dialScale))
            lineHeight: Math.max(14, Math.round(24 * root.dialScale))
            ink: GameBarTone.ink
            numeric: true
        }
    }

    // Secondary pill (e.g. temperature) nested in the open bottom throat of the dial
    Label {
        visible: root.secondary.length > 0 && root.height >= Math.round(78 * root.s)
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(3 * root.dialScale)
        text: root.secondary
        typeRole: GameBarTone.lithic ? "monoSm" : "caption"
        font.pixelSize: Math.max(8, Math.round(10 * root.dialScale))
        ink: root.secondaryHot ? GameBarTone.amber : GameBarTone.ink2
        numeric: true
    }
}
