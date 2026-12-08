import QtQuick
import Lithic

// A plane of the helper: a cut in Lithic, the design's corner in the others.
// The cut scales with the nearest lithicScale (CutRect's own rule).
CutRect {
    property real cutSize: Look.cutRow
    cut: cutSize
    fill: "transparent"
    strokeColor: "transparent"
    strokeWidth: 0
}
