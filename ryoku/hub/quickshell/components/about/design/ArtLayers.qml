import QtQuick
import Lithic

Item {
    id: root
    property var layers: []
    // Card Studio's art planes drawn live instead of `layers`: [{item, depth, blend}]
    property var planes: []
    readonly property var entries: root.planes.length > 0 ? root.planes : root.layers
    property bool live: false
    property vector2d tilt: Qt.vector2d(0, 0)
    property real time: 0
    property real glitch: 0
    property string epithet: ""
    property color ink: Lithic.fg
    // seconds into a shared moving card's loop, or -1 (see DesignImage)
    property real at: -1
    readonly property bool ready: image0.ready && image1.ready && image2.ready && image3.ready
    readonly property bool moves: image0.moves || image1.moves || image2.moves || image3.moves
    function file(index) { return root.planes.length === 0 && root.layers[index] ? "file://" + root.layers[index].image : ""; }
    function depth(index) { return root.entries[index] ? root.entries[index].depth : 0; }
    function blend(index) { var b = root.entries[index] ? root.entries[index].blend : "normal"; return b === "screen" ? 1 : b === "add" ? 2 : 0; }
    function aspect(index) {
        if (root.planes.length > 0) {
            var plane = root.planes[index] ? root.planes[index].item : null;
            return plane && plane.height > 0 ? plane.width / plane.height : 1;
        }
        var image = [image0, image1, image2, image3][index];
        return image.sourceSize.height > 0 ? image.sourceSize.width / image.sourceSize.height : 1;
    }
    function zoom(depth) { return 1.025 + depth * 0.12; }
    // where a picture of this aspect, at this depth, lands in this box with the card untilted
    // (the inverse of design-art.frag's coords)
    function planeRect(aspect, depth) {
        var boxAspect = root.width / Math.max(1, root.height);
        var coverX = aspect > boxAspect ? boxAspect / aspect : 1;
        var coverY = aspect > boxAspect ? 1 : aspect / boxAspect;
        var w = root.width * root.zoom(depth) / coverX;
        var h = root.height * root.zoom(depth) / coverY;
        return Qt.rect((root.width - w) / 2, (root.height - h) / 2, w, h);
    }
    DesignImage { id: image0; width: root.width; height: root.height; opacity: 0; source: root.file(0); live: root.live && root.visible; at: root.at }
    DesignImage { id: image1; width: root.width; height: root.height; opacity: 0; source: root.file(1); live: root.live && root.visible; at: root.at }
    DesignImage { id: image2; width: root.width; height: root.height; opacity: 0; source: root.file(2); live: root.live && root.visible; at: root.at }
    DesignImage { id: image3; width: root.width; height: root.height; opacity: 0; source: root.file(3); live: root.live && root.visible; at: root.at }
    ShaderEffectSource { id: plane0; width: root.width; height: root.height; opacity: 0; sourceItem: root.planes.length > 0 ? root.planes[0].item : null }
    ShaderEffectSource { id: plane1; width: root.width; height: root.height; opacity: 0; sourceItem: root.planes.length > 1 ? root.planes[1].item : null }
    ShaderEffectSource { id: plane2; width: root.width; height: root.height; opacity: 0; sourceItem: root.planes.length > 2 ? root.planes[2].item : null }
    ShaderEffectSource { id: plane3; width: root.width; height: root.height; opacity: 0; sourceItem: root.planes.length > 3 ? root.planes[3].item : null }
    Item {
        id: inscription
        anchors.fill: parent
        Text {
            x: 14; y: 16; width: parent.width - 28
            text: root.epithet
            textFormat: Text.PlainText
            renderType: Text.QtRendering
            color: Lithic.alpha(root.ink, 0.12)
            font.family: Lithic.font.sans
            font.weight: Font.Black
            font.capitalization: Font.AllUppercase
            font.pixelSize: 110
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: 30
            horizontalAlignment: Text.AlignHCenter
        }
    }
    ShaderEffectSource {
        id: inscriptionTexture
        sourceItem: inscription
        hideSource: true
        live: true
    }
    ShaderEffect {
        anchors.fill: parent
        visible: root.entries.length > 0
        readonly property bool livePlanes: root.planes.length > 0
        property var source0: livePlanes ? plane0 : image0
        property var source1: root.entries.length > 1 ? (livePlanes ? plane1 : image1) : source0
        property var source2: root.entries.length > 2 ? (livePlanes ? plane2 : image2) : source0
        property var source3: root.entries.length > 3 ? (livePlanes ? plane3 : image3) : source0
        property var lettering: inscriptionTexture
        property vector4d aspects: Qt.vector4d(root.aspect(0), root.aspect(1), root.aspect(2), root.aspect(3))
        property vector4d depths: Qt.vector4d(root.depth(0), root.depth(1), root.depth(2), root.depth(3))
        property vector4d blends: Qt.vector4d(root.blend(0), root.blend(1), root.blend(2), root.blend(3))
        property vector2d shift: root.tilt
        property real aspect: width / Math.max(1, height)
        property real count: root.entries.length
        property real time: root.time
        property real glitch: root.live || root.at >= 0 ? root.glitch : 0
        fragmentShader: Qt.resolvedUrl("../../../shaders/design-art.frag.qsb")
    }
}
