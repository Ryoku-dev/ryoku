import QtQuick
import QtMultimedia
import Quickshell.Widgets
import Qt5Compat.GraphicalEffects
import stage.modules.common.widgets as StageWidgets

Item {
    id: root
    required property var layout
    property string wallpaperUrl: ""
    property real dpr: 1
    property bool videoActive: false
    property bool locked: false
    property real unlockProgress: layout && layout.onlyWhenLocked && !locked ? 1 : 0
    Behavior on unlockProgress { NumberAnimation { duration: 700; easing.type: Easing.InOutCubic } }
    readonly property bool centeredVisible: layout && layout.mode === "centered" && unlockProgress < 1
    readonly property string centeredShape: {
        const name = layout && layout.shape ? layout.shape : "Circle"
        return name === "circle" ? "Circle" : name === "square" ? "Square" : name === "rounded" ? "Square" : name
    }
    readonly property alias videoOutput: centeredVideo
    function fileUrl(path) {
        return "file://" + encodeURI(path).replace(/#/g, "%23").replace(/\?/g, "%3F")
    }

    readonly property var tiles: {
        const result = [];
        if (!layout || layout.mode !== "collage" || !layout.tree) return result;
        const margin = Math.max(0, layout.margin || 0);
        const gap = Math.max(0, layout.gap || 0);
        const w = Math.max(1, width - margin * 2);
        const h = Math.max(1, height - margin * 2);
        function walk(node, x, y, width, height) {
            if (!node) return;
            if (node.t === "leaf") {
                result.push({ id: node.id, image: node.img || "", x: x, y: y, w: width, h: height });
            } else if (node.d === "v") {
                const split = width * node.r;
                walk(node.a, x, y, Math.max(1, split - gap / 2), height);
                walk(node.b, x + split + gap / 2, y, Math.max(1, width - split - gap / 2), height);
            } else {
                const split = height * node.r;
                walk(node.a, x, y, width, Math.max(1, split - gap / 2));
                walk(node.b, x, y + split + gap / 2, width, Math.max(1, height - split - gap / 2));
            }
        }
        walk(layout.tree, margin, margin, w, h);
        return result;
    }

    Rectangle {
        anchors.fill: parent
        visible: root.centeredVisible
        color: root.layout && root.layout.color ? root.layout.color : "#171717"
        opacity: Math.min(1, Math.max(0, (1 - root.unlockProgress) * 10))
    }
    Item {
        id: centered
        anchors.centerIn: parent
        visible: root.centeredVisible
        width: Math.max(1, Math.min(root.width, root.height, (root.layout && root.layout.size) || 360))
        height: width
        scale: 1 + root.unlockProgress * (4 * Math.hypot(root.width, root.height) / width - 1)
        opacity: Math.min(1, Math.max(0, (1 - root.unlockProgress) * 10))
        layer.enabled: visible
        layer.effect: OpacityMask {
            maskSource: StageWidgets.MaterialShape {
                width: centered.width
                height: centered.height
                color: "white"
                shapeString: root.centeredShape
            }
        }
        Image {
            anchors.fill: parent
            source: root.wallpaperUrl
            fillMode: Image.PreserveAspectCrop
            visible: !root.videoActive
            sourceSize.width: Math.ceil(Math.min(root.width, root.height) * root.dpr)
            asynchronous: true
        }
        VideoOutput {
            id: centeredVideo
            anchors.fill: parent
            visible: root.videoActive
            fillMode: VideoOutput.PreserveAspectCrop
        }
    }
    Repeater {
        model: root.tiles
        delegate: ClippingRectangle {
            id: tile
            required property var modelData
            x: modelData.x; y: modelData.y
            width: modelData.w; height: modelData.h
            radius: root.layout.radius || 0
            color: "#171717"
            Image {
                width: tile.width
                height: tile.height
                source: tile.modelData.image ? root.fileUrl(tile.modelData.image) : root.wallpaperUrl
                fillMode: Image.PreserveAspectCrop
                sourceSize.width: Math.ceil(tile.width * root.dpr)
                sourceSize.height: Math.ceil(tile.height * root.dpr)
                asynchronous: true
            }
        }
    }
}
