pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import stage.services
import stage.modules.common
import stage.modules.common.widgets

Item {
    id: root

    property int implicitSize: 240
    width: implicitSize
    height: implicitSize

    readonly property bool monochrome: Config.options.background.widgets.clock_nagasaki.monochrome

    StyledDropShadow {
        target: mainRect
        visible: Config.options.background.widgets.enableShadows ?? true
    }

    Rectangle {
        id: mainRect
        anchors.fill: parent
        color: WidgetColorScheme.tintBackground(WidgetColorScheme.cardBgColor)
        radius: Appearance.rounding.large
        clip: true

        readonly property string hour: DateTime.time.split(":")[0].padStart(2, "0")
        readonly property string minute: DateTime.time.split(":")[1].split(" ")[0].padStart(2, "0")

        readonly property color color1: WidgetColorScheme.textColorOnBg
        readonly property color color2: root.monochrome ? WidgetColorScheme.textColorOnBg : WidgetColorScheme.accentColor
        readonly property color color3: root.monochrome ? WidgetColorScheme.textColorOnBg : WidgetColorScheme.subtextColorOnBg
        readonly property color color4: root.monochrome ? WidgetColorScheme.textColorOnBg : WidgetColorScheme.onAccentColor

        // The digits were sized for a condensed face; with the theme's display
        // family each one fits its quarter of the card instead.
        component Digit: Text {
            width: (root.implicitSize * 0.9 - contentRow.spacing * 3) / 4
            font.family: Appearance.font.family.title
            font.weight: Font.Black
            font.pixelSize: root.implicitSize * 0.8
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: 8
            horizontalAlignment: Text.AlignHCenter
        }

        Row {
            id: contentRow
            anchors.centerIn: parent
            spacing: 4

            Digit {
                text: mainRect.hour[0]
                color: mainRect.color1
            }
            Digit {
                text: mainRect.hour[1]
                color: mainRect.color2
            }
            Digit {
                text: mainRect.minute[0]
                color: mainRect.color3
            }
            Digit {
                text: mainRect.minute[1]
                color: mainRect.color4
            }
        }
    }
}
