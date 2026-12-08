import QtQuick
import QtQuick.Shapes as QS
import Lithic

// Oni's mark (ryoku/oni/app/packaging/dev.ryoku.oni.svg), in one role ink
Item {
    id: root
    property real size: 18
    property color ink: Look.markInk
    width: size; height: size
    Accessible.ignored: true
    QS.Shape {
        width: 64; height: 64
        scale: root.size / 64
        transformOrigin: Item.TopLeft
        antialiasing: true
        preferredRendererType: QS.Shape.CurveRenderer
        QS.ShapePath {
            fillColor: root.ink; strokeColor: "transparent"; fillRule: QS.ShapePath.OddEvenFill
            PathSvg { path: "M28 3H35L31 12H24Z M16 12H48L50 14V36L48 38H16L14 36V14Z M19 17H30V23H19Z M34 17H45V23H34Z M19 27H30V33H19Z M34 27H45V33H34Z M20 38H27L16 60H8Z M30 38H35V53H54V47L59 42V58H32L30 56Z M45 39H51L45 45H52V49H38V46Z" }
        }
    }
}
