import QtQuick
import QtQuick.Effects
import Lithic

// Clips pictures to the style's shape: cut corners in Lithic, rounded in the
// others. The mask is a CutRect, so it asks the library for the corner.
Item {
    id: clip

    property real cut: LithicTokens.cut.mid
    default property alias content: inner.data

    Item {
        id: inner
        anchors.fill: parent
        layer.enabled: clip.visible && clip.width > 0 && clip.height > 0
        layer.smooth: true
        layer.effect: MultiEffect {
            maskEnabled: true
            maskSource: mask
            maskThresholdMin: 0.5
            maskSpreadAtMin: 1
        }
    }
    CutRect {
        id: mask
        anchors.fill: parent
        cut: clip.cut
        fill: "white"
        visible: false
        layer.enabled: true
        layer.smooth: true
    }
}
