import QtQuick
import Lithic

// every chapter's opening: the chapter's kanji as a 56u dot matrix, and to its right the
// number (mono 10u fg3), the title (display 34u, weight 500) and the lead (14u fg2). Hidden
// until enter(): the kanji's dots grow, the title decodes, the lead rises out of its own line.
// Reduced motion shows it at once. Width is the page's to set (the lead wraps inside it).
// A new title or lead after enter() (a language change) decodes once more in the new words.
// The block always stands against the kanji, left-aligned, also for right-to-left
// languages: the words keep their own direction inside it
Item {
    id: root

    property int number: 0
    property string kanji: ""
    property string title: ""
    property string lead: ""
    // the frame's unit; Lithic controls under the frame get 0.92u, so this recovers u
    property real unit: Lithic.scaleOf(root) / 0.92

    readonly property real _gap: Math.round(24 * root.unit)
    readonly property real _textX: kanjiBox.width + (root.kanji.length > 0 ? root._gap : 0)
    property bool _shown: false

    implicitWidth: root._textX + Math.max(titleText.implicitWidth, leadBox.implicitWidth)
    implicitHeight: Math.max(kanjiBox.height, column.height)

    LayoutMirroring.enabled: false
    LayoutMirroring.childrenInherit: true

    function enter() {
        root._shown = true;
        if (Lithic.reduceMotion) {
            kanjiText.reveal = 1;
            leadRise.stop();
            leadShift.y = 0;
            leadTilt.angle = 0;
            return;
        }
        kanjiGrow.restart();
        root._tell();
    }

    // back to hidden, for a page that leaves and will enter again
    function reset() {
        root._shown = false;
        retell.stop();
        kanjiGrow.stop();
        leadRise.stop();
        kanjiText.reveal = 0;
        leadShift.y = Math.round(leadText.lineHeight * 1.05);
        leadTilt.angle = 6;
    }

    // the title decodes, the lead rises
    function _tell() {
        if (Lithic.reduceMotion)
            return;
        titleText.play();
        leadShift.y = Math.round(leadText.lineHeight * 1.05);
        leadTilt.angle = 6;
        leadRise.restart();
    }

    // once the new words have reached the labels (title and lead change together on a
    // language switch: one retelling for both)
    onTitleChanged: {
        if (root._shown)
            retell.restart();
    }
    onLeadChanged: {
        if (root._shown)
            retell.restart();
    }

    Timer {
        id: retell
        interval: 0
        onTriggered: root._tell()
    }

    Component.onCompleted: {
        if (Lithic.reduceMotion)
            root.enter();
    }

    Item {
        id: kanjiBox
        visible: root.kanji.length > 0
        width: visible ? kanjiText.implicitWidth : 0
        height: visible ? kanjiText.implicitHeight : 0

        DotText {
            id: kanjiText
            text: root.kanji
            pixelSize: Math.round(56 * root.unit)
            pitch: Math.max(2, Math.round(3 * root.unit))
            ink: Lithic.fg
            accent: Lithic.sel
            reveal: 0
        }
    }

    NumberAnimation {
        id: kanjiGrow
        target: kanjiText
        property: "reveal"
        from: 0
        to: 1
        duration: 760
        easing.type: Easing.BezierSpline
        easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
    }

    Column {
        id: column
        x: root._textX
        width: Math.max(0, root.width - root._textX)
        spacing: Math.round(6 * root.unit)

        Label {
            visible: root.number > 0
            text: (root.number < 10 ? "0" : "") + root.number
            typeRole: "monoSm"
            numeric: true
            inkRole: "fg3"
            font.pixelSize: Math.max(8, Math.round(10 * root.unit))
            horizontalAlignment: Text.AlignLeft
            opacity: root._shown ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(300) } }
        }

        Scramble {
            id: titleText
            width: parent.width
            text: root.title
            autoPlay: false
            typeRole: "title"
            font.pixelSize: Math.round(34 * root.unit)
            font.weight: Font.Medium
            lineHeight: Math.round(40 * root.unit)
            wrapMode: Text.Wrap
            // set, not left to the text's direction: a right-to-left title stays at the kanji
            horizontalAlignment: Text.AlignLeft
            opacity: root._shown ? 1 : 0
        }

        // the lead rises out of its own line: a clip exactly its own height
        Item {
            id: leadBox
            visible: root.lead.length > 0
            width: parent.width
            implicitWidth: leadText.implicitWidth
            height: leadText.height
            clip: leadRise.running || !root._shown

            Label {
                id: leadText
                width: parent.width
                text: root.lead
                typeRole: "body"
                inkRole: "fg2"
                font.pixelSize: Math.round(14 * root.unit)
                lineHeight: Math.round(20 * root.unit)
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                horizontalAlignment: Text.AlignLeft
                transformOrigin: Item.BottomLeft
                opacity: root._shown ? 1 : 0
                transform: [
                    Rotation {
                        id: leadTilt
                        origin.x: 0
                        origin.y: leadText.height
                        angle: 6
                    },
                    Translate {
                        id: leadShift
                        y: Math.round(leadText.lineHeight * 1.05)
                    }
                ]
            }
        }
    }

    ParallelAnimation {
        id: leadRise
        SequentialAnimation {
            PauseAnimation { duration: 120 }
            NumberAnimation {
                target: leadShift
                property: "y"
                to: 0
                duration: 470
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
        SequentialAnimation {
            PauseAnimation { duration: 120 }
            NumberAnimation {
                target: leadTilt
                property: "angle"
                to: 0
                duration: 470
                easing.type: Easing.BezierSpline
                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }
}
