pragma ComponentBehavior: Bound
import QtQuick
import "../stage"

// What this desktop paints over a part that has its own window, drawn once more
// for that window: the wallpaper's cut layers and the frost, in the desktop's
// order.
Item {
    id: root

    property var desktop: null
    // The desktop's own cut layers; null when the part sits in front of them all.
    property Repeater layers: null
    // The part's own place in the scene: a layer behind it is not copied.
    property real above: -Infinity
    // Off while the part shows nothing. The copies then hold still, or an idle
    // drift would repaint a window that shows nothing.
    property bool live: false

    readonly property bool settled: {
        for (let i = 0; i < copies.count; i++) {
            const copy = copies.itemAt(i);
            if (!copy || !copy.settled)
                return false;
        }
        return true;
    }

    Repeater {
        id: copies
        model: root.layers ? root.layers.count : 0
        delegate: StageLayer {
            id: copy
            required property int index
            readonly property var original: root.layers ? root.layers.itemAt(copy.index) : null

            layerIndex: copy.index + 1
            screenName: root.desktop.monitorName
            wallPath: root.desktop.wallpaperPath
            mode: root.desktop.stageMode
            url: copy.original && copy.original.z > root.above ? copy.original.url : ""
            fit: root.desktop.wallpaperFit
            spatial: root.desktop.stageSpatial
            z: copy.original ? copy.original.z : 0
            follows: QtObject {
                id: held
                property real shiftX: 0
                property real shiftY: 0
                property real animT: 0
            }

            Binding {
                target: held; property: "shiftX"; value: copy.original?.shiftX ?? 0
                when: root.live; restoreMode: Binding.RestoreNone
            }
            Binding {
                target: held; property: "shiftY"; value: copy.original?.shiftY ?? 0
                when: root.live; restoreMode: Binding.RestoreNone
            }
            Binding {
                target: held; property: "animT"; value: copy.original?.animT ?? 0
                when: root.live; restoreMode: Binding.RestoreNone
            }
        }
    }

    DeckFrost {
        anchors.fill: parent
        z: 10
        focusRect: root.desktop.deckFocusRect
        floorAlpha: root.desktop.deckFrostFloor
        strength: root.desktop.deckFrost
    }
}
