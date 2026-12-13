pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ryogami.Grains

Item {
    id: layer
    readonly property var reveal: parent.reveal
    // Bloom, Maelstrom and Murmuration exchange two overlapping showers.
    // The other shapes carry both images on a single set of grains.
    readonly property bool paired: reveal.sandStyle < 8

    component Shower: SandGrains {
        anchors.fill: parent
        progress: layer.reveal.progress
        style: layer.reveal.sandStyle
        grid: Qt.size(layer.reveal.grid.x, layer.reveal.grid.y)
        oldFrame: layer.reveal.oldTex
        newFrame: layer.reveal.newTex
        sharpen: !!layer.reveal.sand?.sharp && layer.reveal.sand?.quality !== "full"
    }

    Shower {
        visible: !layer.paired || progress < 0.54
    }
    Shower {
        visible: layer.paired && progress >= 0.37
        incoming: true
    }
}
