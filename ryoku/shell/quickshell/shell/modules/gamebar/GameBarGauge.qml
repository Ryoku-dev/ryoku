pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"

Item {
    id: root

    property string label: ""
    property string secondary: ""
    property bool secondaryHot: false
    property real value: 0        // 0..1
    property int percent: Math.round(value * 100)
    property bool available: true
    property string unavailableText: "n/a"
    property color accent: GameBarTone.select
    property bool live: true

    readonly property real s: Lithic.scaleOf(root)
    readonly property color activeInk: root.value >= 0.9 ? GameBarTone.amber : root.accent

    implicitHeight: Math.round(78 * root.s)

    // Style-native backing plane
    CutRect {
        anchors.fill: parent
        visible: GameBarTone.lithic
        design: "lithic"
        cut: Math.round(6 * root.s)
        fill: GameBarTone.card
        strokeColor: GameBarTone.cardStroke
        strokeWidth: LithicTokens.size.hairline
    }

    Rectangle {
        anchors.fill: parent
        visible: !GameBarTone.lithic
        radius: GameBarTone.material ? Math.round(18 * root.s)
            : (GameBarTone.adwaita ? Math.round(12 * root.s) : Math.round(6 * root.s))
        color: GameBarTone.fluent ? Lithic.alpha(GameBarTone.field, 0.55) : GameBarTone.card
        border.width: GameBarTone.material ? 0 : 1
        border.color: GameBarTone.fluent ? GameBarTone.specular : GameBarTone.line
        antialiasing: true
    }

    Column {
        anchors.fill: parent
        anchors.margins: Math.round(9 * root.s)
        spacing: Math.round(5 * root.s)

        Item {
            width: parent.width
            height: Math.round(14 * root.s)

            Label {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: root.label
                typeRole: GameBarTone.lithic ? "monoSm" : "caption"
                font.capitalization: GameBarTone.lithic ? Font.AllUppercase : Font.MixedCase
                font.letterSpacing: GameBarTone.lithic ? 0.9 : 0
                inkRole: "fg3"
            }

            Label {
                visible: root.secondary.length > 0
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.secondary
                typeRole: GameBarTone.lithic ? "monoSm" : "caption"
                ink: root.secondaryHot ? GameBarTone.amber : GameBarTone.ink3
                numeric: true
            }
        }

        // Lithic: mechanical rolling odometer drum!
        Row {
            visible: GameBarTone.lithic && root.available
            spacing: Math.round(2 * root.s)
            height: Math.round(26 * root.s)

            GameBarOdometer {
                anchors.verticalCenter: parent.verticalCenter
                value: root.percent
                digits: root.percent >= 100 ? 3 : 2
                size: Math.round(21 * root.s)
                ink: GameBarTone.ink
            }
            Label {
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(2 * root.s)
                text: "%"
                typeRole: "monoSm"
                inkRole: "fg3"
            }
        }

        // Material / Adwaita / Fluent (or unavailable) figure
        Label {
            visible: !GameBarTone.lithic || !root.available
            height: Math.round(26 * root.s)
            verticalAlignment: Text.AlignVCenter
            text: root.available ? (root.percent + "%") : root.unavailableText
            typeRole: "section"
            ink: GameBarTone.ink
            numeric: true
        }

        // Style-native meter track:
        //   Lithic   -> BladeMeter
        //   Material -> Animated flowing WaveFill squiggle!
        //   Adwaita  -> Clean rounded bar
        //   Fluent   -> Thin glowing WinUI accent bar
        BladeMeter {
            visible: GameBarTone.lithic
            width: parent.width
            value: root.available ? root.value : 0
            bladeInk: root.accent
        }

        GameBarWave {
            visible: GameBarTone.material
            width: parent.width
            u: root.s
            value: root.available ? root.value : 0
            ink: root.activeInk
            trackInk: GameBarTone.field
            flowing: root.live && root.available
        }

        Rectangle {
            visible: GameBarTone.adwaita || GameBarTone.fluent
            width: parent.width
            height: GameBarTone.fluent ? Math.max(3, Math.round(3 * root.s)) : Math.round(6 * root.s)
            radius: height / 2
            color: GameBarTone.field

            Rectangle {
                height: parent.height
                width: Math.max(0, Math.min(1, root.available ? root.value : 0)) * parent.width
                radius: height / 2
                color: root.activeInk
                Behavior on width {
                    NumberAnimation {
                        duration: GameBarTone.dur(GameBarTone.fluent ? 180 : 140)
                        easing.type: Easing.OutCubic
                    }
                }
            }
        }
    }
}
