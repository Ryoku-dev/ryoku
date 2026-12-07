pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// a kanji set vertically, one glyph a line, faint as a watermark; enter() rolls each glyph
// up into its cell, one after another
Item {
    id: root

    property string text: ""
    property real size: 120

    readonly property var glyphs: Array.from(root.text)

    implicitWidth: column.implicitWidth
    implicitHeight: column.implicitHeight

    function enter() {
        for (let i = 0; i < glyphRepeater.count; i++) {
            const cell = glyphRepeater.itemAt(i);
            if (cell)
                cell.roll();
        }
    }

    Column {
        id: column

        Repeater {
            id: glyphRepeater
            model: root.glyphs

            Item {
                id: cell
                required property int index
                required property string modelData

                width: glyph.implicitWidth
                height: glyph.implicitHeight

                function roll() {
                    rollIn.stop();
                    if (Lithic.reduceMotion) {
                        glyph.opacity = 1;
                        lift.y = 0;
                        return;
                    }
                    glyph.opacity = 0;
                    lift.y = 24;
                    rollIn.start();
                }

                Label {
                    id: glyph
                    x: 0
                    y: 0
                    text: cell.modelData
                    ink: Lithic.alpha(Lithic.fg, 0.08)
                    font.pixelSize: Math.round(root.size)
                    font.weight: Font.Bold
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                    elide: Text.ElideNone
                    transform: Translate { id: lift }
                }

                SequentialAnimation {
                    id: rollIn
                    PauseAnimation {
                        duration: cell.index * LithicTokens.motion.revealStagger * 2
                    }
                    ParallelAnimation {
                        NumberAnimation {
                            target: glyph
                            property: "opacity"
                            to: 1
                            duration: Lithic.duration(LithicTokens.motion.dropdownIn)
                            easing.type: Easing.BezierSpline
                            easing.bezierCurve: Lithic.curve
                        }
                        NumberAnimation {
                            target: lift
                            property: "y"
                            to: 0
                            duration: Lithic.duration(LithicTokens.motion.dropdownIn)
                            easing.type: Easing.BezierSpline
                            easing.bezierCurve: Lithic.curve
                        }
                    }
                }
            }
        }
    }
}
