import QtQuick
import QtQuick.Layouts
import stage
import stage.services
import stage.modules.common
import stage.modules.common.functions
import stage.modules.common.widgets
import stage.modules.ii.background.widgets
import Qt5Compat.GraphicalEffects

AbstractBackgroundWidget {
    id: root

    configEntryName: "date"

    implicitWidth: 240
    implicitHeight: 240

    readonly property color expressiveMonthRect: WidgetColorScheme.innerShapeColor
    readonly property color expressiveDayNumber: WidgetColorScheme.accentColor

    StyledRectangularShadow {
        id: bgShadow
        target: bgRect
        visible: Config.options.background.widgets.enableShadows ?? true
    }

    Rectangle {
        id: bgRect
        anchors.fill: parent
        color: WidgetColorScheme.tintBackground(WidgetColorScheme.cardBgColor)
        radius: Appearance.rounding.windowRounding

        // Recorte da camada ativado apenas se a sombra interna estiver ligada
        layer.enabled: Config.options.background.widgets.enableInnerShadow ?? true
        layer.smooth: true
        layer.effect: OpacityMask {
            maskSource: Rectangle {
                width: bgRect.width
                height: bgRect.height
                radius: bgRect.radius
                antialiasing: true
            }
        }

        ColumnLayout {
            anchors.fill: parent
            anchors.margins: 10
            spacing: 0

            Rectangle {
                id: monthRect
                Layout.fillWidth: true
                Layout.preferredHeight: 70
                color: WidgetColorScheme.tintBackground(root.expressive ? root.expressiveMonthRect : WidgetColorScheme.innerShapeColor)
                radius: Appearance.rounding.normal

                StyledText {
                    anchors.centerIn: parent
                    text: {
                        let monthStr = Qt.locale().toString(DateTime.clock.date, "MMM").replace(".", "").substring(0, 3);
                        return (Config.options.background.widgets.date.uppercaseMonth ?? true)
                            ? monthStr.toUpperCase() : monthStr;
                    }
                    font {
                        pixelSize: 42
                        bold: true
                        family: Appearance.font.family.main
                    }
                    color: root.expressive ? WidgetColorScheme.onAccentColor : WidgetColorScheme.subtextColorOnBg
                }
            }

            Item {
                Layout.fillWidth: true
                Layout.fillHeight: true

                StyledText {
                    anchors.centerIn: parent
                    text: DateTime.clock.date.getDate().toString()
                    font {
                        pixelSize: 98
                        weight: Font.Black
                        family: Appearance.font.family.title
                        variableAxes: ({ "wght": 900 })
                    }
                    color: root.expressive ? root.expressiveDayNumber : WidgetColorScheme.textColorOnBg
                }
            }
        }

        // Moldura do Canvas com recorte (furo) para projetar a sombra para dentro
        Canvas {
            id: shadowMaskCanvas
            x: -80
            y: -80
            width: bgRect.width + 160
            height: bgRect.height + 160
            visible: false

            onPaint: {
                var ctx = getContext("2d");
                ctx.reset();
                ctx.fillStyle = "black";
                ctx.beginPath();
                ctx.rect(0, 0, width, height);
                
                var rx = 80;
                var ry = 80;
                var rw = bgRect.width;
                var rh = bgRect.height;
                // Reduzimos o raio do cutout na moldura para compensar a sobreposição da sombra nos cantos
                var r = Math.max(0, bgRect.radius - 8);
                
                ctx.moveTo(rx + r, ry);
                ctx.arcTo(rx, ry, rx, ry + r, r);
                ctx.lineTo(rx, ry + rh - r);
                ctx.arcTo(rx, ry + rh, rx + r, ry + rh, r);
                ctx.lineTo(rx + rw - r, ry + rh);
                ctx.arcTo(rx + rw, ry + rh, rx + rw, ry + rh - r, r);
                ctx.lineTo(rx + rw, ry + r);
                ctx.arcTo(rx + rw, ry, rx + rw - r, ry, r);
                ctx.lineTo(rx + r, ry);
                
                ctx.closePath();
                ctx.fill("evenodd");
            }

            onWidthChanged: requestPaint()
            onHeightChanged: requestPaint()
        }

        DropShadow {
            id: innerShadow
            x: -80
            y: -80
            width: shadowMaskCanvas.width
            height: shadowMaskCanvas.height
            source: shadowMaskCanvas
            radius: 24 // Soft blur equilibrado para o tamanho do widget
            samples: 49
            color: Qt.rgba(0, 0, 0, 0.35)
            horizontalOffset: 0
            verticalOffset: 0
            visible: Config.options.background.widgets.enableInnerShadow ?? true
        }
    }
}
