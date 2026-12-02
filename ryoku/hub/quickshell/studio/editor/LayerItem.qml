import QtQuick
import QtQuick.Effects
import Lithic
import "Motion.js" as Motion

// one layer of a Card Studio plane, drawn in the plane's box (this Item fills the plane): a
// library shape or icon in the layer's colour, an imported picture, or text, posed by the
// layer and its motion at `time`. It depends on nothing but (layer, time), so a baked frame
// is exactly what the editor showed at that moment
Item {
    id: root
    property var spec: null
    property var library: null
    property real time: 0
    property real loop: 2.4
    property var assetInfo: null
    // the imported picture's file URL, for an image layer
    property string assetSource: ""
    // a picture brought in as a vector draws like a library item, crisp at any size, and
    // keeps its own colours until the layer is tinted
    readonly property bool vectorPicture: root.kind === "image" && /\.svg$/.test(root.spec.src || "")
    // the layer's mirror copy, reflected across the plane's vertical centre
    property bool mirrored: false

    readonly property string kind: root.spec ? root.spec.kind : ""
    readonly property var motion: root.spec ? Motion.at(root.spec, root.time, root.loop) : null
    // the pose in plane pixels, before the mirror: the box's centre and size, and the matrix
    // (rotation, skew, flips and motion scale) the box is drawn through about its centre
    readonly property var pose: {
        var l = root.spec, m = root.motion;
        if (!l || !m)
            return null;
        var rotation = (l.rotation + m.rotation) * Math.PI / 180;
        var skew = Math.tan(Math.max(-80, Math.min(80, l.skewX + m.skewX)) * Math.PI / 180);
        var sx = (l.flipX ? -1 : 1) * m.scale, sy = (l.flipY ? -1 : 1) * m.scale;
        var c = Math.cos(rotation), s = Math.sin(rotation);
        return {
            cx: (l.x + m.dx) * root.width, cy: (l.y + m.dy) * root.height,
            w: Math.max(1, l.w * root.width), h: Math.max(1, l.h * root.height),
            rotation: rotation, skew: skew, sx: sx, sy: sy,
            a11: c * sx, a12: (c * skew - s) * sy, a21: s * sx, a22: (s * skew + c) * sy
        };
    }
    readonly property bool tinted: root.kind === "shape" || root.kind === "icon" || (root.kind === "image" && !!root.spec.color)
    readonly property real outlineWidth: root.pose && root.spec.outline ? root.spec.outline.width * Math.min(root.pose.w, root.pose.h) : 0
    readonly property bool ready: root.kind === "image" && !root.vectorPicture ? raster.status !== Image.Loading
        : root.kind === "text" || vector.status !== Image.Loading

    // a vector is rasterised at twice its drawn size, in steps, so scaling it does not reload
    // it on every move
    function texels(px) { return Math.min(4096, Math.max(64, Math.ceil(px * 2 / 64) * 64)); }

    transform: Scale { origin.x: root.width / 2; xScale: root.mirrored ? -1 : 1 }

    Item {
        id: box
        readonly property var p: root.pose
        visible: !!box.p
        x: box.p ? box.p.cx - box.p.w / 2 : 0
        y: box.p ? box.p.cy - box.p.h / 2 : 0
        width: box.p ? box.p.w : 0
        height: box.p ? box.p.h : 0
        opacity: box.p ? Math.max(0, Math.min(1, root.spec.opacity * root.motion.opacity)) : 0
        transform: Matrix4x4 {
            matrix: box.p ? Qt.matrix4x4(
                box.p.a11, box.p.a12, 0, box.width / 2 - box.p.a11 * box.width / 2 - box.p.a12 * box.height / 2,
                box.p.a21, box.p.a22, 0, box.height / 2 - box.p.a21 * box.width / 2 - box.p.a22 * box.height / 2,
                0, 0, 1, 0,
                0, 0, 0, 1) : Qt.matrix4x4()
        }

        Item {
            id: body
            anchors.fill: parent

            Image {
                id: vector
                anchors.fill: parent
                visible: root.kind === "shape" || root.kind === "icon" || root.vectorPicture
                source: !vector.visible ? "" : root.vectorPicture ? root.assetSource
                    : root.library && root.spec.src ? root.library.url(root.spec.src) : ""
                sourceSize.width: root.texels(box.width)
                sourceSize.height: root.texels(box.height)
                fillMode: Image.Stretch
                smooth: true
                asynchronous: true
            }
            AnimatedImage {
                id: raster
                anchors.fill: parent
                visible: root.kind === "image" && !root.vectorPicture
                source: raster.visible ? root.assetSource : ""
                // frames follow the studio's clock, never their own playback
                playing: false
                fillMode: Image.Stretch
                smooth: true
                mipmap: true
                asynchronous: true
                cache: false
            }
            Binding {
                when: raster.frameCount > 1
                target: raster
                property: "currentFrame"
                value: (root.assetInfo ? Motion.assetFrame(root.assetInfo, root.time) : 0) % Math.max(1, raster.frameCount)
            }
            Text {
                id: words
                readonly property var role: Lithic.type[({ display: "name", text: "body", mono: "mono" })[root.spec ? root.spec.font : ""] || "body"]
                anchors.fill: parent
                visible: root.kind === "text"
                text: words.visible ? root.spec.text : ""
                textFormat: Text.PlainText
                renderType: Text.QtRendering
                color: words.visible ? root.spec.color : "transparent"
                font.family: words.role.family
                font.weight: words.role.weight
                font.pixelSize: Math.max(4, Math.round(words.height))
                fontSizeMode: Text.Fit
                minimumPixelSize: 4
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
            }
        }
        ShaderEffectSource {
            id: silhouette
            anchors.fill: parent
            opacity: 0
            sourceItem: body
            hideSource: true
        }
        // the outline: the silhouette in the outline's colour, set round in rings out to its width
        Repeater {
            id: outline
            readonly property int around: Math.min(24, Math.max(8, Math.ceil(2 * Math.PI * root.outlineWidth / 4)))
            readonly property int rings: Math.min(3, Math.max(1, Math.ceil(root.outlineWidth / 6)))
            model: root.outlineWidth > 0 ? outline.around * outline.rings : 0
            delegate: MultiEffect {
                required property int index
                readonly property int ring: Math.floor(index / outline.around) + 1
                readonly property real angle: (index % outline.around) * 2 * Math.PI / outline.around + ring * 0.5
                x: Math.cos(angle) * root.outlineWidth * ring / outline.rings
                y: Math.sin(angle) * root.outlineWidth * ring / outline.rings
                width: box.width
                height: box.height
                source: silhouette
                colorization: 1
                colorizationColor: root.spec.outline.color
            }
        }
        MultiEffect {
            anchors.fill: parent
            source: silhouette
            colorization: root.tinted ? 1 : 0
            colorizationColor: root.tinted ? root.spec.color : "transparent"
        }
    }
}
