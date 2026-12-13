pragma ComponentBehavior: Bound
import QtQuick
import Lithic

// Shared by the desktop and the picker's two-thumbnail preview. The picker
// embeds this file and its siblings under the same relative resource paths.
ShaderEffect {
    id: effect

    required property variant oldTex
    required property variant newTex
    property var spec: null
    property real progress: 0
    property bool failed: false
    onSpecChanged: failed = false

    readonly property var frame: !failed && spec ? spec : ({})
    readonly property var sand: frame.sand || null
    readonly property int kind: kindCode(frame.kind)
    readonly property real angle: frame.angle ?? 0
    readonly property real waveAmp: frame.waveAmp ?? 0
    readonly property real originX: frame.originX ?? 0.5
    readonly property real originY: frame.originY ?? 0.5
    readonly property real edgeSoftness: frame.edgeSoftness ?? 0.002
    readonly property real seed: frame.seed ?? 0
    readonly property vector2d res: Qt.vector2d(Math.max(1, width), Math.max(1, height))

    readonly property color paper: Lithic.ground
    readonly property color ink: Lithic.fg
    readonly property color stone: Lithic.stone3
    readonly property color accent: Lithic.container
    readonly property color accentAlt: Lithic.sel
    readonly property color warm: Lithic.jasper
    readonly property color cool: Lithic.lapis

    readonly property int sandStyle: sand ? sand.style : -1
    readonly property vector2d grid: {
        if (!sand)
            return Qt.vector2d(1, 1);
        const budget = sand.quality === "full" ? 150000 : sand.quality === "low" ? 24000 : 64000;
        const scale = Math.min(0.5, Math.sqrt(budget / (res.x * res.y)), 1024 / Math.max(res.x, res.y));
        return Qt.vector2d(Math.max(1, Math.floor(res.x * scale)), Math.max(1, Math.floor(res.y * scale)));
    }

    // Resolve the URL from one snapshot. Separate bindings for the shader
    // and its Sand parameters can briefly combine two consecutive picks.
    fragmentShader: Qt.resolvedUrl(frame.sand ? "skwd/sand-base.frag.qsb"
        : frame.shader ? "skwd/" + frame.shader + ".frag.qsb" : "reveal.frag.qsb")
    function checkBackend() {
        if (status === ShaderEffect.Error || grains.status === Loader.Error)
            failed = true;
    }
    onStatusChanged: {
        if (status === ShaderEffect.Error && frame.shader)
            Qt.callLater(checkBackend);
    }

    // Load the particle renderer only for Sand. A missing module during an
    // upgrade still leaves the two captured frames available for a fade.
    Loader {
        id: grains
        anchors.fill: parent
        readonly property var reveal: effect
        active: effect.visible && !!effect.sand && effect.progress > 0 && effect.progress < 1
        source: "skwd/SandLayer.qml"
        onStatusChanged: {
            if (status === Loader.Error)
                Qt.callLater(effect.checkBackend);
        }
    }

    function kindCode(k) {
        switch (k) {
        case "fade":
            return 0;
        case "wipe":
            return 1;
        case "wave":
            return 2;
        case "center":
            return 3;
        case "grow":
            return 4;
        case "any":
            return 5;
        case "outer":
            return 6;
        case "pixelate":
            return 7;
        case "dissolve":
            return 8;
        case "ripple":
            return 9;
        case "shatter":
            return 10;
        case "glitch":
            return 11;
        case "crt":
            return 12;
        case "stripes":
            return 13;
        case "melt":
            return 14;
        case "peel":
            return 15;
        }
        return 0;
    }
}
