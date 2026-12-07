pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// step one: the Hannya mask develops on the right, the Ryoku mark stamps in on the left and
// the greeting rises beneath it, with 力 standing between them
Item {
    id: page

    required property var host

    readonly property int side: width >= 1040 ? LithicTokens.space.s6 : LithicTokens.space.s5
    readonly property real heroWidth: Math.round(width * 0.46)
    readonly property real columnWidth: Math.max(0, Math.min(520, width - heroWidth - side - kanji.width / 2 - LithicTokens.space.s4))

    function enter() {
        hero.develop();
        stamp.restart();
        head.enter();
        kanji.enter();
    }

    Tategaki {
        id: kanji
        text: "力"
        x: Math.round(hero.x - width / 2)
        anchors.verticalCenter: parent.verticalCenter
    }

    Hero {
        id: hero
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        width: page.heroWidth
        figure: "hannya"
        depth: 18
        pointer: page.host.pointer
        scan: page.host.scan
    }

    Column {
        id: column
        x: page.side
        width: page.columnWidth
        anchors.verticalCenter: parent.verticalCenter
        spacing: LithicTokens.space.s5

        RyokuMark {
            id: mark
            height: 64
            width: Math.round(height * implicitWidth / implicitHeight)
            transformOrigin: Item.Left
            ink: Lithic.fg
            accent: Lithic.sel
        }

        Head {
            id: head
            width: column.width
            number: "01"
            title: I18n.tr("Welcome to Ryoku")
            titleSize: page.width >= 1040 ? 64 : 56
            lead: I18n.tr("A desktop carved to be yours. Six quick steps.")
        }
    }

    // the mark stamps in as the Hub's carved word does: from a touch larger, onto the page
    ParallelAnimation {
        id: stamp
        NumberAnimation {
            target: mark
            property: "opacity"
            from: 0
            to: 1
            duration: Lithic.duration(LithicTokens.motion.placardIn)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curve
        }
        NumberAnimation {
            target: mark
            property: "scale"
            from: 1.06
            to: 1
            duration: Lithic.duration(LithicTokens.motion.placardIn)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curve
        }
    }
}
