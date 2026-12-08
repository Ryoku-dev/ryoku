import QtQuick
import Lithic

Rectangle {
    property bool vertical: false
    implicitWidth: vertical ? 1 : 16
    implicitHeight: vertical ? 16 : 1
    // never fully opaque: an opaque lone rectangle in a layer (Unfold's clip) leaves the layer uncleared
    color: Lithic.alpha(Look.rule, 0.99)
}
