pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import Ryoku.Ui.Singletons
import "../../kit" as K

// One workspace in the strip: the dot or dash, the label, the icons, and the
// pointer. The marks behind it live with the strip so the active pill can sit
// between them and this label.
Item {
    id: slot

    required property var entry
    required property int ordinal
    required property Item strip

    function iconFor(appId) {
        return Icons.appIcon(appId);
    }

    readonly property var apps: entry.apps || []
    readonly property bool occupied: entry.occupied === true
        || strip.windowCount(entry) > 0
    readonly property bool active: entry.active === true

    width: strip.pitch
    height: strip.unit

    Rectangle {
        anchors.centerIn: parent
        visible: strip.mode === "dots" && !slot.occupied && !slot.active
        width: 5 * strip.u
        height: width
        radius: width / 2
        color: K.Style.inkFaint
    }

    Rectangle {
        anchors.centerIn: parent
        visible: strip.mode === "dashes" && !slot.active
        width: (slot.active ? 22 : slot.occupied ? 12 : 8) * strip.u
        height: 3 * strip.u
        radius: height / 2
        color: slot.entry.urgent === true ? K.Style.alert
            : slot.occupied ? strip.occupiedColor : K.Style.inkFaint
    }

    K.Label {
        id: digit
        // Centre the advance, not the rounded ink box, and leave the glyph on
        // the fractional position the layout gives it. A mark sits at a
        // fractional place on the strip, and native rasterisation snaps every
        // glyph onto a whole device pixel, so each digit landed up to half a
        // pixel off its own mark by a different amount. The curve rasteriser
        // keeps that position, which gives the numbers one centre and one
        // rhythm. letterSpacing leaves a step after the last glyph that is not
        // ink, so that step comes back off the width. A bottom that only just
        // crosses the baseline is the baseline, so a digit with no descender
        // keeps one vertical centre.
        readonly property rect ink: strip.metrics.tightBoundingRect(digit.text)
        readonly property real advance: strip.metrics.advanceWidth(digit.text)
        x: (slot.width - digit.advance + digit.font.letterSpacing) / 2
        renderType: Text.CurveRendering
        y: {
            let bottom = ink.y + ink.height
            if (bottom > 0 && bottom <= 1)
                bottom = 0
            return slot.height / 2 - baselineOffset - (ink.y + bottom) / 2
        }
        visible: strip.mode === "numbers" || strip.mode === "kanji"
            || strip.mode === "greek"
        text: strip.labelTextFor(slot.entry, slot.ordinal)
        role: "label"
        size: strip.labelSize
        tone: slot.active ? "onAccent"
            : slot.entry.urgent === true ? "alert"
            : slot.occupied ? "ink" : "faint"
        numeric: strip.mode === "numbers"
        font.family: strip.mode === "kanji" ? Tokens.jp : K.Style.font
    }

    Item {
        anchors.centerIn: parent
        visible: strip.mode === "icons"
        width: Math.min(strip.pitch, iconRow.implicitWidth)
        height: 14 * strip.u

        Row {
            id: iconRow
            anchors.centerIn: parent
            spacing: slot.apps.length >= 3 ? -9 * strip.u
                : slot.apps.length === 2 ? -4 * strip.u : 0

            Rectangle {
                visible: slot.apps.length === 0
                anchors.verticalCenter: parent.verticalCenter
                width: 5 * strip.u
                height: width
                radius: width / 2
                color: slot.active ? K.Style.inkOnAccent
                    : slot.entry.urgent === true ? K.Style.alert
                    : slot.occupied ? K.Style.ink : K.Style.inkFaint
            }

            Repeater {
                model: slot.apps.slice(0, 3)

                delegate: Item {
                    id: appIcon
                    required property var modelData

                    readonly property url iconSource: slot.iconFor(modelData)

                    width: 14 * strip.u
                    height: width

                    Image {
                        anchors.fill: parent
                        visible: appIcon.iconSource.toString().length > 0
                            && status !== Image.Error
                        source: appIcon.iconSource
                        sourceSize: Qt.size(Math.max(1, Math.round(width * Screen.devicePixelRatio * 2)),
                            Math.max(1, Math.round(height * Screen.devicePixelRatio * 2)))
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                        smooth: true
                        mipmap: true
                    }

                    K.Glyph {
                        anchors.centerIn: parent
                        visible: appIcon.iconSource.toString().length === 0
                        name: "web_asset"
                        size: 12 * strip.u
                        tone: slot.active ? "onAccent"
                            : slot.entry.urgent === true ? "alert"
                            : slot.occupied ? "ink" : "faint"
                    }
                }
            }
        }
    }

    K.Press {
        id: press
        enabled: strip.interactive
        radius: K.Style.radius
        onDown: mouse => {
            if (mouse.button === Qt.LeftButton)
                strip.activated(slot.entry.key);
        }
        onRightClicked: strip.overviewRequested()
        wheelSteps: true
        onWheel: steps => strip.scrolled(steps)
    }

    K.Hint {
        target: slot
        text: strip.hintFor(slot.entry, slot.ordinal)
        shown: strip.interactive && press.hovered
    }
}
