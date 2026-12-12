pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import shell.services

Item {
    id: root
    required property size screenSize
    required property point origin
    required property string wallpaper
    property string fit: "Cover"
    property real radius: 24
    property real tint: Preferences.get("glassTint") / 100
    property real liquid: Preferences.get("glassLiquid") / 100
    readonly property bool ready: image.status === Image.Ready && fx.status !== ShaderEffect.Error && !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software
    readonly property real margin: 48
    readonly property real cropX: Math.max(0, origin.x - margin)
    readonly property real cropY: Math.max(0, origin.y - margin)
    readonly property real cropW: Math.max(1, Math.min(screenSize.width, origin.x + width + margin) - cropX)
    readonly property real cropH: Math.max(1, Math.min(screenSize.height, origin.y + height + margin) - cropY)

    Item {
        id: mirror
        width: Math.max(1, root.screenSize.width)
        height: Math.max(1, root.screenSize.height)
        Image {
            id: image
            anchors.fill: parent
            source: root.visible && !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software ? root.wallpaper : ""
            sourceSize: ["Cover", "Contain", "Fill"].includes(root.fit)
                ? Qt.size(Math.max(1, Math.ceil(width)), Math.max(1, Math.ceil(height))) : Qt.size(-1,-1)
            asynchronous: true
            fillMode: root.fit === "Fill" ? Image.Stretch : root.fit === "Contain" ? Image.PreserveAspectFit
                : root.fit === "Center" ? Image.Pad : root.fit === "Tile" ? Image.Tile
                : root.fit === "ScaleDown" && sourceSize.width <= width && sourceSize.height <= height ? Image.Pad
                : root.fit === "ScaleDown" ? Image.PreserveAspectFit : Image.PreserveAspectCrop
        }
    }
    ShaderEffectSource {
        id: crop
        sourceItem: mirror
        sourceRect: Qt.rect(root.cropX, root.cropY, root.cropW, root.cropH)
        hideSource: true
        visible: false
        live: root.visible && root.ready
        mipmap: true
    }
    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: "#80666b72"
        border.color: "#48ffffff"
        border.width: 1
        visible: !root.ready
    }
    ShaderEffect {
        id: fx
        anchors.fill: parent
        visible: root.ready
        fragmentShader: Qt.resolvedUrl("dockglass.frag.qsb")
        property variant src: crop
        property vector2d itemSize: Qt.vector2d(width, height)
        property vector2d glassSize: itemSize
        property vector2d srcSize: Qt.vector2d(root.cropW, root.cropH)
        property vector2d srcOffset: Qt.vector2d(root.origin.x - root.cropX, root.origin.y - root.cropY)
        property real pad: 0
        property real radius: root.radius
        property real bezel: Math.min(height * 0.36, 26)
        property real thickness: 30 * root.liquid
        property real dispersion: 0.06 * root.liquid
        property real magnify: 0.08 * root.liquid
        property real blurPx: Preferences.get("glassBlur")
        property real tintMix: root.tint
        property real saturation: 1.25
        property real dark: 1
        property real debug: 0
        property real rim: 0.13
        property real grain: 0.008
        property real shadowAmt: 0
        property vector4d edgeTint: Qt.vector4d(1, 1, 1, 0)
        onStatusChanged: if (status === ShaderEffect.Error) console.warn(log)
    }
    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: "transparent"
        border.width: 1
        border.color: "#35ffffff"
        visible: root.ready
    }
}
