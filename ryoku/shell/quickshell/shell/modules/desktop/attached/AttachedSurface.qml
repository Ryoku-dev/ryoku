pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects

// A small click-through window stitched to the desktop's own, holding just the
// region one moving part paints. A frame here repaints that region instead of the
// whole monitor. The compositor keeps it directly above its parent, so it can
// never slip behind the wallpaper or over an app (docs/stage.md, "Parts with a
// window of their own").
WindowContainer {
    id: root

    required property rect area
    // The desktop's size: the look is laid out in a box that big, so it places
    // and lights itself exactly as it does on the desktop.
    required property size desktop
    property Component look: null
    // What the desktop paints over the look, drawn again here. It fills the
    // desktop, reports `settled`, and holds still while `live` is false.
    property Component cover: null
    property bool live: false
    property bool blurred: false
    property real blur: 0
    property int blurMax: 0

    // The look shows only once its cover can hide what belongs hidden, and is
    // `ready` when it has been on screen: a swap comes only after the compositor
    // took the frame before it, and the first may still lack the look.
    readonly property int settledSwaps: 3
    readonly property bool covered: root.cover === null
        || (coverLoader.item !== null && coverLoader.item.settled === true)
    property int swaps: 0
    Component.onCompleted: root.shown = root.covered
    readonly property bool ready: root.covered && root.swaps >= root.settledSwaps
    // A cover that reloads never takes the look with it: the look stays up here
    // until the desktop has it back.
    property bool shown: false
    onCoveredChanged: {
        root.shown = root.shown || root.covered;
        root.swaps = 0;
        surface.update();
    }

    x: root.area.x
    y: root.area.y
    width: root.area.width
    height: root.area.height

    window: Window {
        id: surface
        color: "transparent"
        flags: Qt.FramelessWindowHint | Qt.WindowTransparentForInput
            | Qt.WindowDoesNotAcceptFocus
        onFrameSwapped: {
            if (!root.covered || root.ready)
                return;
            root.swaps += 1;
            surface.update();
        }

        Item {
            anchors.fill: parent
            visible: root.shown
            layer.enabled: root.blurred
            layer.effect: MultiEffect {
                blurEnabled: true
                blur: root.blur
                blurMax: root.blurMax
                autoPaddingEnabled: false
            }
            Item {
                anchors.fill: parent
                layer.enabled: root.cover !== null
                layer.effect: ShaderEffect {
                    property var over: coverTexture
                    fragmentShader: Qt.resolvedUrl("cover.frag.qsb")
                }
                Loader {
                    x: -root.area.x
                    y: -root.area.y
                    width: root.desktop.width
                    height: root.desktop.height
                    sourceComponent: root.look
                }
            }
        }

        // Hidden by its texture rather than by `visible`: an invisible item's
        // texture keeps its first frame and misses the cut fading in.
        ShaderEffectSource {
            id: coverTexture
            anchors.fill: parent
            visible: false
            sourceItem: root.cover ? coverPlane : null
            hideSource: true
        }
        Item {
            id: coverPlane
            anchors.fill: parent
            Loader {
                id: coverLoader
                x: -root.area.x
                y: -root.area.y
                width: root.desktop.width
                height: root.desktop.height
                sourceComponent: root.cover
                Binding {
                    target: coverLoader.item
                    property: "live"
                    value: root.live
                    when: coverLoader.item !== null
                }
            }
        }
    }
}
