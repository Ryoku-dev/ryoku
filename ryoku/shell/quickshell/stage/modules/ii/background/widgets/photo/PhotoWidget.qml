import QtQuick
import QtQuick.Layouts
import Quickshell
import stage
import stage.services
import stage.modules.common
import stage.modules.common.functions
import stage.modules.common.widgets
import stage.modules.ii.background.widgets
import Qt5Compat.GraphicalEffects

AbstractBackgroundWidget {
    id: root

    configEntryName: "photo"

    implicitWidth: 260
    implicitHeight: 260

    readonly property color expressiveInnerShape: WidgetColorScheme.innerShapeColor
    readonly property int imageFillMode:
        (Config.options.background.widgets.photo.fitMode ?? "crop") === "fit"
            ? Image.PreserveAspectFit : Image.PreserveAspectCrop

    StyledDropShadow {
        target: outerCircle
        visible: Config.options.background.widgets.enableShadows ?? true
    }

    Rectangle {
        id: outerCircle
        anchors.fill: parent
        color: WidgetColorScheme.tintBackground(WidgetColorScheme.cardBgColor)
        radius: width / 2
    }

    readonly property string cleanSource: {
        let path = root.instanceImagePath !== undefined ? root.instanceImagePath : Config.options.background.widgets.photo.imagePath;
        if (!path || path === "") return "";
        const qIdx = path.indexOf("?");
        if (qIdx !== -1) path = path.substring(0, qIdx);
        return path.startsWith("file://") ? path : ("file://" + path);
    }

    // Only GIFs go through AnimatedImage: most webps are stills.
    readonly property bool isAnimated: root.cleanSource.toLowerCase().endsWith(".gif")

    readonly property bool shouldPlay: {
        return root.live && root.isAnimated
            && !GlobalStates.screenLocked
            && !root.activeWorkspaceHasWindows();
    }

    // The photo is minified straight down to the widget box by the GPU's 2x2 tap,
    // which aliases badly past ~2x. Cap the decode so the JPEG decoder does that
    // downscale properly instead, and the texture arrives at the size it is shown.
    // The window's DPR churns while the window is set up (2 -> 1.5 -> 1) and every
    // change re-decodes the file, so keep its high-water mark. The box itself still
    // follows the widget: latching that too would leave an oversized texture to
    // undersample again after scaling down.
    readonly property real windowDpr: Math.max(1, (QsWindow.window as QsWindow)?.devicePixelRatio ?? 1)
    property real dprLatched: 1
    function updateDpr() {
        if (root.windowDpr > root.dprLatched) root.dprLatched = root.windowDpr;
    }

    // Quantised so small box changes don't re-decode, and frozen outright while
    // the resize grip runs: this widget resizes through the widgetSize path,
    // which rewrites its layout box on every 5% step, and a decode per step
    // drops the picture back to its placeholder mid-drag. It rides the gesture
    // at the resolution it already had and is re-decoded once, on release.
    readonly property real decodeScale: root.dprLatched * root.renderScale
    property int decodeWidth: 0
    property int decodeHeight: 0
    function updateDecodeBox() {
        if (root._resizeActive || root.width <= 0 || root.height <= 0) return;
        root.decodeWidth = Math.ceil(root.width * root.decodeScale / 64) * 64;
        root.decodeHeight = Math.ceil(root.height * root.decodeScale / 64) * 64;
    }

    // The window is not attached yet at completion, so latch the DPR on both.
    onWindowDprChanged: root.updateDpr()
    onDecodeScaleChanged: root.updateDecodeBox()
    onWidthChanged: root.updateDecodeBox()
    onHeightChanged: root.updateDecodeBox()
    on_ResizeActiveChanged: root.updateDecodeBox()
    Component.onCompleted: {
        root.updateDpr();
        root.updateDecodeBox();
    }

    Item {
        anchors.fill: outerCircle
        anchors.margins: 8

        MaterialShape {
            id: photoShape
            anchors.fill: parent
            shape: MaterialShape.Shape.Cookie12Sided
            color: WidgetColorScheme.tintBackground(WidgetColorScheme.innerShapeColor)
        }

        // Static Image loader (hardware-accelerated, zero QMovie overhead)
        Image {
            id: staticImg
            anchors.fill: parent
            source: (root.decodeWidth <= 0 || root.isAnimated) ? "" : root.cleanSource
            sourceSize: Qt.size(root.decodeWidth, root.decodeHeight)
            fillMode: root.imageFillMode
            asynchronous: true
            // Hold the frame already on screen across a re-decode instead of
            // falling back to the placeholder for the frames it takes.
            retainWhileLoading: true
            property bool everLoaded: false
            onStatusChanged: if (status === Image.Ready) staticImg.everLoaded = true
            visible: !root.isAnimated && (status === Image.Ready || staticImg.everLoaded)

            layer.enabled: true
            layer.smooth: true
            layer.effect: OpacityMask {
                maskSource: MaterialShape {
                    width: staticImg.width
                    height: staticImg.height
                    shape: MaterialShape.Shape.Cookie12Sided
                }
            }
        }

        // Animated GIF loader (only active when isAnimated is true)
        AnimatedImage {
            id: photoImage
            anchors.fill: parent
            source: root.isAnimated ? root.cleanSource : ""
            fillMode: root.imageFillMode
            playing: root.shouldPlay
            paused: !root.shouldPlay
            asynchronous: true
            cache: false
            visible: root.isAnimated && status === Image.Ready

            layer.enabled: true
            layer.smooth: true
            layer.effect: OpacityMask {
                maskSource: MaterialShape {
                    width: photoImage.width
                    height: photoImage.height
                    shape: MaterialShape.Shape.Cookie12Sided
                }
            }
        }
    }

    PhotoDropArea {
        anchors.fill: outerCircle
        entryName: root.configEntryName
        shapeMode: "circle"
    }
}
