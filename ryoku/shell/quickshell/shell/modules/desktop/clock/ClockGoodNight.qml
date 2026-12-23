pragma ComponentBehavior: Bound
import QtQuick
import shell.modules.desktop.Singletons
import "lib/clock.js" as Clk
import "lib/kana.js" as Kana
import shell.services as Svc
import Ryoku.Ui.Singletons as Ui

/**
 * Good-night face: a minimal greeting card: a vertical rule, a time-of-day
 * greeting stacked in two lines, the weekday in an angular faux-kana stroke
 * alphabet (self-contained, no font dependency, "Japanese style but readable"),
 * the date and the time, closed by a second rule, at a fixed 431x765 box scaled
 * by clockScale. Ink is picked against the wallpaper beneath.
 */
Item {
    id: face

    property real underL: Scheme.wallLstar
    // a pinned colour ("" = follow wallpaper) paints this face's ink.
    property string inkColorA: ""
    property real s: 1
    readonly property color ink: Theme.inkOn2(face.underL, face.inkColorA)

    readonly property var t: Clk.parts(Now.date, Config.clock24h)
    readonly property var dp: Clk.dateParts(Now.date, Svc.Config.formatLoc)

    // greeting by hour, one phrase so its words agree, stacked at the first space.
    readonly property var greeting: {
        var h = Now.date.getHours();
        var s = h >= 5 && h < 12 ? Ui.I18n.tr("Good morning")
            : h >= 12 && h < 17 ? Ui.I18n.tr("Good afternoon")
            : h >= 17 && h < 21 ? Ui.I18n.tr("Good evening")
            : Ui.I18n.tr("Good night");
        var cut = s.indexOf(" ");
        return cut < 0 ? [s] : [s.slice(0, cut), s.slice(cut + 1)];
    }

    implicitWidth: box.width * face.s
    implicitHeight: box.height * face.s

    Item {
        id: box
        width: 431; height: 765
        transform: Scale { xScale: face.s; yScale: face.s }


        Column {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 120
            spacing: 26

            Rectangle { anchors.horizontalCenter: parent.horizontalCenter; width: 2; height: 70; color: face.ink; opacity: 0.85 }

            Column {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 12
                Repeater {
                    model: face.greeting
                    Text {
                        required property string modelData
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: box.width
                        horizontalAlignment: Text.AlignHCenter
                        fontSizeMode: Text.HorizontalFit
                        text: modelData.toUpperCase(); color: face.ink
                        font.family: Theme.display; font.weight: Font.Medium
                        font.pixelSize: 26; font.letterSpacing: 10
                    }
                }
            }

            Canvas {
                id: wk
                anchors.horizontalCenter: parent.horizontalCenter
                readonly property string txt: face.dp.weekdayShort.toUpperCase()
                readonly property color ink: face.ink
                readonly property real cell: 62
                readonly property real gap: 20
                width: Kana.width(txt, cell, gap) + 12
                height: cell + 12
                onTxtChanged: requestPaint()
                onInkChanged: requestPaint()
                onPaint: {
                    var c = getContext("2d"); c.reset(); c.clearRect(0, 0, width, height);
                    Kana.draw(c, txt, 6, 6, cell, gap, 11, wk.ink);
                }
                Component.onCompleted: requestPaint()
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: Clk.pad2(face.dp.dom) + " " + face.dp.month.toUpperCase()
                color: face.ink
                font.family: Theme.display; font.weight: Font.DemiBold
                font.pixelSize: 22; font.letterSpacing: 4
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: face.t.hh + ":" + face.t.mm + (Config.clock24h ? "" : " " + face.t.ampm)
                color: face.ink
                font.family: Theme.display; font.weight: Font.Medium
                font.pixelSize: 22; font.letterSpacing: 3
            }

            Rectangle { anchors.horizontalCenter: parent.horizontalCenter; width: 2; height: 70; color: face.ink; opacity: 0.85 }
        }
    }
}
