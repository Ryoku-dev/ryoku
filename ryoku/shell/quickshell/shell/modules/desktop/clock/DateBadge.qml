pragma ComponentBehavior: Bound
import QtQuick
import shell.modules.desktop.Singletons
import "lib/clock.js" as Clk
import shell.services as Svc

// badge date = accent-tinted chip, big day number with weekday/month stacked
// beside it. compact mark, pairs with the minimal and digital faces.
Item {
    id: date

    // the widget floats on the wallpaper, so its ink is picked against the patch
    // of picture under it. WidgetSlot measures it and pushes it in.
    property real underL: Scheme.wallLstar
    // a pinned colour ("" = follow wallpaper) paints this strip's own ink.
    property string inkColorA: ""
    readonly property color ink:     Theme.inkOn2(date.underL, date.inkColorA)
    readonly property color inkDim:  Theme.inkDimOn2(date.underL, date.inkColorA)
    readonly property color inkSoft: Theme.inkSoftOn2(date.underL, date.inkColorA)

    readonly property var dp: Clk.dateParts(Now.date, Svc.Config.formatLoc)
    readonly property color accent: Clk.pickAccent(Config.clockAccent, Theme.accentOn2(date.underL, date.inkColorA), Theme.brand, date.ink)
    property real s: 1

    implicitWidth: chip.implicitWidth
    implicitHeight: chip.implicitHeight

    Rectangle {
        id: chip
        implicitWidth: inner.implicitWidth + Math.round(28 * date.s)
        implicitHeight: inner.implicitHeight + Math.round(16 * date.s)
        radius: Theme.radiusWidget * date.s
        color: Qt.rgba(date.accent.r, date.accent.g, date.accent.b, 0.16)
        border.width: Math.max(1, Math.round(date.s))
        border.color: Qt.rgba(date.accent.r, date.accent.g, date.accent.b, 0.42)

        Row {
            id: inner
            anchors.centerIn: parent
            spacing: Math.round(12 * date.s)

            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: date.dp.dom
                color: date.ink
                font.family: Theme.mono
                font.pixelSize: Math.round(40 * date.s)
                font.weight: Font.Bold
            }

            Column {
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(2 * date.s)

                Text {
                    text: date.dp.weekdayShort.toUpperCase()
                    color: date.accent
                    font.family: Theme.font
                    font.pixelSize: Math.round(15 * date.s)
                    font.weight: Font.DemiBold
                    font.letterSpacing: Math.round(2 * date.s)
                }
                Text {
                    text: date.dp.month
                    color: date.inkSoft
                    font.family: Theme.font
                    font.pixelSize: Math.round(15 * date.s)
                    font.weight: Font.Medium
                }
            }
        }
    }
}
