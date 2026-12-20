import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import Lithic
import "Motion.js" as Motion
import "Morph.js" as Morph
import "Pen.js" as Pen

// one layer of a Card Studio plane, drawn in the plane's box (this Item fills the plane): a
// library shape or icon in the layer's colour, an imported picture, text, a drawn path or the
// reader's own QML, posed by the layer and its motion at `time`. It depends on nothing but
// (layer, time), so a baked frame is exactly what the editor showed at that moment
Item {
    id: root
    property var spec: null
    property var library: null
    property var parts: null
    property real time: 0
    property real loop: 2.4
    // what the reader's own QML may read besides the time
    property bool playing: false
    property var colors: null
    property var assetInfo: null
    // the imported picture's file URL, or the QML file's, for the kinds that have one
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
        var joint = Motion.joint(l, m, root.parts, root.width, root.height, root.time, root.loop);
        var rotation = (l.rotation + joint.rotation) * Math.PI / 180;
        var skew = Math.tan(Math.max(-80, Math.min(80, l.skewX + m.skewX)) * Math.PI / 180);
        var sx = (l.flipX ? -1 : 1) * m.scale, sy = (l.flipY ? -1 : 1) * m.scale;
        var c = Math.cos(rotation), s = Math.sin(rotation);
        return {
            cx: joint.x, cy: joint.y,
            w: Math.max(1, l.w * root.width), h: Math.max(1, l.h * root.height),
            rotation: rotation, skew: skew, sx: sx, sy: sy,
            a11: c * sx, a12: (c * skew - s) * sy, a21: s * sx, a22: (s * skew + c) * sy
        };
    }
    readonly property bool tinted: root.kind === "shape" || root.kind === "icon" || root.kind === "path" || (root.kind === "image" && !!root.spec.color)
    readonly property bool masked: (root.kind === "image" || root.kind === "qml") && !!root.spec.mask
    readonly property var fill: root.spec && root.spec.fill && !root.masked && (root.tinted || root.kind === "text") ? root.spec.fill : null
    readonly property var shadow: root.spec ? root.spec.shadow || null : null
    readonly property var adjust: root.spec ? root.spec.adjust || null : null
    readonly property real outlineWidth: root.pose && root.spec.outline ? root.spec.outline.width * Math.min(root.pose.w, root.pose.h) : 0
    readonly property real lineWidth: root.kind === "path" && root.spec.stroke > 0 ? root.spec.stroke * root.width / 1000 : 0
    readonly property bool ready: {
        if (root.masked && maskLoader.item && maskLoader.item.loading)
            return false;
        if (root.kind === "qml")
            return own.status !== Loader.Loading;
        if (root.kind === "image" && !root.vectorPicture)
            return raster.status !== Image.Loading;
        return root.kind === "text" || root.kind === "path" || vector.status !== Image.Loading;
    }
    // why the reader's QML does not draw, in Qt's own words
    readonly property string problem: own.status === Loader.Error ? Qt.createComponent(own.source).errorString().trim().replace(/file:\/\/\S*\//g, "") : ""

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
                smooth: !root.spec || !root.spec.pixelPerfect
                mipmap: smooth
                asynchronous: true
                cache: !!root.assetInfo && root.assetInfo.frames > 1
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
                readonly property int lines: words.text.split("\n").length
                anchors.fill: parent
                visible: root.kind === "text" && !root.spec.textPath
                text: words.visible ? root.spec.text : ""
                textFormat: Text.PlainText
                renderType: Text.QtRendering
                color: words.visible ? root.spec.color : "transparent"
                font.family: words.visible && root.spec.family ? root.spec.family : words.role.family
                font.weight: words.visible && root.spec.weight ? root.spec.weight : words.role.weight
                font.italic: words.visible && root.spec.italic === true
                font.pixelSize: Math.max(4, Math.round(words.height / words.lines))
                font.letterSpacing: words.visible && root.spec.spacing ? root.spec.spacing * words.height / words.lines : 0
                fontSizeMode: Text.Fit
                minimumPixelSize: 4
                horizontalAlignment: words.visible ? ({ left: Text.AlignLeft, right: Text.AlignRight })[root.spec.align] || Text.AlignHCenter : Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
            }
            Loader {
                anchors.fill: parent
                active: root.kind === "text" && !!root.spec.textPath
                sourceComponent: CurvedLetters { spec: root.spec; role: words.role }
            }
            Loader {
                id: contours
                active: root.kind === "path" && !!root.spec.pathTo && root.motion.morph !== undefined
                sourceComponent: MorphContours {
                    start: root.spec ? root.spec.path || "" : ""
                    end: root.spec ? root.spec.pathTo || "" : ""
                }
            }
            Loader {
                anchors.fill: parent
                active: root.kind === "path"
                sourceComponent: Shape {
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: root.lineWidth > 0 ? "transparent" : "white"
                        strokeColor: root.lineWidth > 0 ? "white" : "transparent"
                        strokeWidth: root.lineWidth > 0 ? root.lineWidth : -1
                        capStyle: ShapePath.RoundCap
                        joinStyle: ShapePath.RoundJoin
                        PathSvg {
                            path: contours.item && contours.item.match && root.motion
                                ? Morph.frame(contours.item.match, root.motion.morph || 0, box.width, box.height)
                                : Pen.scaled(root.spec ? root.spec.path : "", box.width, box.height)
                        }
                    }
                }
            }
            Loader {
                id: own
                anchors.fill: parent
                active: root.kind === "qml" && root.assetSource !== ""
                source: own.active ? root.assetSource : ""
            }
            Repeater {
                model: ["time", "loop", "playing", "colors"]
                delegate: Item {
                    required property string modelData
                    Binding {
                        when: own.status === Loader.Ready && modelData in own.item
                        target: own.item
                        property: modelData
                        value: modelData === "colors" ? root.colors || ({}) : root[modelData]
                    }
                }
            }
        }
        // a line is drawn half its width outside its box
        ShaderEffectSource {
            id: silhouette
            readonly property real pad: Math.ceil(root.lineWidth / 2)
            x: -silhouette.pad
            y: -silhouette.pad
            width: box.width + 2 * silhouette.pad
            height: box.height + 2 * silhouette.pad
            sourceRect: Qt.rect(-silhouette.pad, -silhouette.pad, silhouette.width, silhouette.height)
            opacity: 0
            sourceItem: body
            hideSource: true
        }
        Loader {
            id: maskLoader
            anchors.fill: silhouette
            active: root.masked
            sourceComponent: Item {
                readonly property alias texture: maskShape
                readonly property bool loading: maskImage.status === Image.Loading
                Image {
                    id: maskImage
                    anchors.fill: parent
                    source: root.library ? root.library.url(root.spec.mask) : ""
                    sourceSize.width: root.texels(box.width)
                    sourceSize.height: root.texels(box.height)
                    fillMode: Image.Stretch
                    asynchronous: true
                }
                ShaderEffectSource {
                    id: maskShape
                    anchors.fill: parent
                    opacity: 0
                    sourceItem: maskImage
                    hideSource: true
                }
            }
        }
        Loader {
            anchors.fill: silhouette
            active: !!root.shadow && root.shadow.strength > 0
            sourceComponent: Item {
                MultiEffect {
                    x: root.shadow.x * box.height
                    y: root.shadow.y * box.height
                    width: parent.width
                    height: parent.height
                    opacity: root.shadow.strength
                    source: silhouette
                    maskEnabled: root.masked
                    maskSource: maskLoader.item ? maskLoader.item.texture : null
                    maskThresholdMin: 0.5
                    maskSpreadAtMin: 1
                    colorization: 1
                    colorizationColor: root.shadow.color
                    brightness: 1
                    blurEnabled: root.shadow.blur > 0
                    blurMax: 64
                    blurMultiplier: 1
                    blur: root.shadow.blur
                }
            }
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
                x: silhouette.x + Math.cos(angle) * root.outlineWidth * ring / outline.rings
                y: silhouette.y + Math.sin(angle) * root.outlineWidth * ring / outline.rings
                width: silhouette.width
                height: silhouette.height
                source: silhouette
                maskEnabled: root.masked
                maskSource: maskLoader.item ? maskLoader.item.texture : null
                maskThresholdMin: 0.5
                maskSpreadAtMin: 1
                colorization: 1
                colorizationColor: root.spec.outline.color
            }
        }
        // the gradient covers the box and shows through the silhouette
        Loader {
            id: gradient
            anchors.fill: silhouette
            active: !!root.fill
            sourceComponent: Item {
                readonly property alias texture: gradientTexture
                Shape {
                    id: gradientBox
                    anchors.fill: parent
                    readonly property real turn: root.fill ? root.fill.angle * Math.PI / 180 : 0
                    // half the box as seen along the angle, so the two colours end at its edges
                    readonly property real reach: (Math.abs(Math.cos(turn)) * width + Math.abs(Math.sin(turn)) * height) / 2
                    ShapePath {
                        strokeColor: "transparent"
                        fillGradient: root.fill && root.fill.kind === "radial" ? radial : linear
                        PathPolyline { path: [Qt.point(0, 0), Qt.point(gradientBox.width, 0), Qt.point(gradientBox.width, gradientBox.height), Qt.point(0, gradientBox.height), Qt.point(0, 0)] }
                    }
                    LinearGradient {
                        id: linear
                        x1: gradientBox.width / 2 - Math.cos(gradientBox.turn) * gradientBox.reach
                        y1: gradientBox.height / 2 - Math.sin(gradientBox.turn) * gradientBox.reach
                        x2: gradientBox.width / 2 + Math.cos(gradientBox.turn) * gradientBox.reach
                        y2: gradientBox.height / 2 + Math.sin(gradientBox.turn) * gradientBox.reach
                        GradientStop { position: 0; color: root.spec ? root.spec.color : "transparent" }
                        GradientStop { position: 1; color: root.fill ? root.fill.color : "transparent" }
                    }
                    RadialGradient {
                        id: radial
                        centerX: gradientBox.width / 2
                        centerY: gradientBox.height / 2
                        focalX: centerX
                        focalY: centerY
                        centerRadius: Math.max(gradientBox.width, gradientBox.height) / 2
                        GradientStop { position: 0; color: root.spec ? root.spec.color : "transparent" }
                        GradientStop { position: 1; color: root.fill ? root.fill.color : "transparent" }
                    }
                }
                ShaderEffectSource {
                    id: gradientTexture
                    anchors.fill: parent
                    opacity: 0
                    sourceItem: gradientBox
                    hideSource: true
                }
            }
        }
        MultiEffect {
            id: tone
            anchors.fill: silhouette
            source: gradient.item ? gradient.item.texture : silhouette
            maskEnabled: root.masked || !!root.fill
            maskSource: root.masked ? (maskLoader.item ? maskLoader.item.texture : null) : silhouette
            maskThresholdMin: 0.5
            maskSpreadAtMin: 1
            colorization: root.tinted && !root.fill ? 1 : 0
            colorizationColor: root.tinted && !root.fill ? root.spec.color : "transparent"
            brightness: root.adjust ? root.adjust.brightness : 0
            contrast: root.adjust ? root.adjust.contrast : 0
            saturation: root.adjust ? root.adjust.saturation : 0
            layer.enabled: !!root.adjust && root.adjust.blur > 0
            layer.effect: MultiEffect {
                blurEnabled: true
                blurMax: 64
                blur: root.adjust ? root.adjust.blur : 0
            }
        }
    }
}
