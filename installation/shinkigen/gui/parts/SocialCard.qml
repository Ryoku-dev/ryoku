pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// a card for one place to find Ryoku: a cut slab (the design's card plane) with the
// platform's mark set inside it as a dot matrix (qrdots.frag), tilting toward the pointer
// with a foil sheen. The mark is `logo` (a single-colour SVG, white fill) when set, else
// `glyph` as text. The dots turn into a scannable QR of `url` either on their own, while
// the strip's cycle gives this card a window (`autoWindow`), or for good once the card is
// pinned (`showQr`): a click or Return/Space pins it, the next one unpins it back to the
// mark and the cycle, with a small camera burst each time. The caption under a pinned card
// decodes to the address (`captionAddress` off keeps the label, for cards too narrow for
// an address). The matrix stands on its grid even before any QR arrives. Without a shader
// backend it draws the mark flat in the ink and the QR as plain squares
Item {
    id: root

    property string label: ""
    property string url: ""
    // a Material Symbols name, or a single letter set in the sans
    property string glyph: ""
    // the platform's logo: a single-colour SVG with a white fill; wins over `glyph`
    property url logo: ""
    // the caption reads the address while the QR shows; off keeps the label
    property bool captionAddress: true
    // ["0101..."], '1' a dark module: a JS array, a list from a model, or a ListModel
    property var qrRows: []
    property real unit: 1
    // the glyph's dots
    property color ink: Lithic.fg
    property color accent: Lithic.sel
    // the QR always scans: its modules in the darker of ink and ground, on paper in the
    // lighter, whatever the mode
    readonly property bool _inkIsLight: root._luma(Lithic.fg) > root._luma(Lithic.ground)
    property color qrInk: root._inkIsLight ? Lithic.ground : Lithic.fg
    property color paper: root._inkIsLight ? Lithic.fg : Lithic.ground
    // pinned: the QR shows until the next click
    property bool showQr: false
    // the strip's cycle: the number of the QR window this card is in now, -1 between them
    property int autoWindow: -1
    // whether the QR shows now, pinned or in a window of the cycle
    readonly property bool qrShown: root.showQr || root.autoWindow >= 0 && root.autoWindow !== root._dismissed
    // the window an unpin closed early, so the card goes back to its mark at once
    property int _dismissed: -1

    readonly property real _side: Math.round(200 * root.unit)
    readonly property real _captionRoom: caption.anchors.topMargin + caption.implicitHeight
    // the slab: as wide as this item, and never taller than the room above the caption
    readonly property real _cardSide: Math.max(1, Math.min(root.width > 0 ? root.width : root._side,
        root.height > root._captionRoom ? root.height - root._captionRoom : root._side))
    readonly property real _pad: Math.round(Math.min(16 * root.unit, root._cardSide * 0.1))
    readonly property bool _hasLogo: root.logo.toString().length > 0
    // the logo's SVG text, so the flat fallback can draw it in the ink
    property string _svg: ""
    readonly property var _rows: root._readRows(root.qrRows)
    readonly property int _modules: root._rows.length
    // dots per side: the QR and its quiet zone, or a version 3 grid until one arrives
    readonly property int _grid: (root._modules > 0 ? root._modules : 29) + 2
    readonly property var _planes: Lithic.planes()
    readonly property bool _soft: GraphicsInfo.api === GraphicsInfo.Software
    readonly property string _address: root.url.replace(/^https?:\/\//, "").replace(/\/$/, "")
    property real _morph: root.qrShown ? 1 : 0
    property real _burst: 1

    implicitWidth: root._side
    implicitHeight: root._side + root._captionRoom

    activeFocusOnTab: true

    // pin the code (also when the cycle is showing it), or unpin it back to the mark
    function toggle() {
        if (root.showQr) {
            root._dismissed = root.autoWindow;
            root.showQr = false;
        } else {
            root.showQr = true;
        }
    }

    function _luma(c) {
        return 0.299 * c.r + 0.587 * c.g + 0.114 * c.b;
    }

    // the rows as plain strings, read by index and length only, whatever list holds them
    function _readRows(v) {
        const out = [];
        if (!v)
            return out;
        if (typeof v === "string")
            return v.split("\n").filter(r => r.length > 0);
        const n = typeof v.length === "number" ? v.length : typeof v.count === "number" ? v.count : 0;
        for (let i = 0; i < n; i++) {
            let row = typeof v.get === "function" && typeof v.length !== "number" ? v.get(i) : v[i];
            if (row !== null && typeof row === "object") {
                // a ListModel element: its one string role
                const keys = Object.keys(row);
                row = keys.length > 0 ? row[keys[0]] : "";
            }
            out.push(String(row === undefined || row === null ? "" : row));
        }
        return out;
    }

    onQrShownChanged: {
        if (!Lithic.reduceMotion && !Look.lite)
            burst.restart();
    }
    on_RowsChanged: qrSource.requestPaint()
    onLogoChanged: root._loadSvg()
    Component.onCompleted: root._loadSvg()

    // the flat fallback draws the logo from its text in the ink (a few hundred bytes; read
    // whatever the backend, which is not known before the card has a window)
    function _loadSvg() {
        root._svg = "";
        if (!root._hasLogo)
            return;
        const xhr = new XMLHttpRequest();
        xhr.onreadystatechange = () => {
            if (xhr.readyState === XMLHttpRequest.DONE)
                root._svg = xhr.responseText || "";
        };
        xhr.open("GET", root.logo);
        xhr.send();
    }

    // the logo as a data URL with its white fill turned to `c`
    function _tinted(c) {
        const hex = "#" + [c.r, c.g, c.b].map(v => ("0" + Math.round(v * 255).toString(16)).slice(-2)).join("");
        return "data:image/svg+xml;utf8," + encodeURIComponent(root._svg.replace(/#ffffff/gi, hex));
    }

    Behavior on _morph {
        NumberAnimation {
            // the lite film turns the card at once
            duration: Look.lite ? 0 : Lithic.duration(700)
            easing.type: Easing.InOutCubic
        }
    }

    Keys.onSpacePressed: root.toggle()
    Keys.onReturnPressed: root.toggle()
    Keys.onEnterPressed: root.toggle()

    // the camera flinches as the card turns
    SequentialAnimation {
        id: burst
        NumberAnimation {
            target: root
            property: "_burst"
            to: 0.97
            duration: 140
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.7, 0, 0.84, 0, 1, 1]
        }
        NumberAnimation {
            target: root
            property: "_burst"
            to: 1
            duration: 380
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
        }
    }

    Chase {
        id: tiltX
        rate: 12
        target: hover.hovered && !Lithic.reduceMotion && !Look.lite
            ? Math.max(-1, Math.min(1, (hover.point.position.x - card.width / 2) / (card.width / 2))) : 0
    }
    Chase {
        id: tiltY
        rate: 12
        target: hover.hovered && !Lithic.reduceMotion && !Look.lite
            ? Math.max(-1, Math.min(1, (hover.point.position.y - card.height / 2) / (card.height / 2))) : 0
    }

    Item {
        id: card
        x: Math.round((root.width - card.width) / 2)
        width: root._cardSide
        height: root._cardSide
        transform: [
            Rotation {
                origin.x: card.width / 2
                origin.y: card.height / 2
                axis { x: 1; y: 0; z: 0 }
                angle: -tiltY.value * 6
            },
            Rotation {
                origin.x: card.width / 2
                origin.y: card.height / 2
                axis { x: 0; y: 1; z: 0 }
                angle: tiltX.value * 8
            },
            Scale {
                origin.x: card.width / 2
                origin.y: card.height / 2
                xScale: root._burst
                yScale: root._burst
            }
        ]

        HoverHandler {
            id: hover
            cursorShape: Qt.PointingHandCursor
        }

        TapHandler {
            dragThreshold: 6
            gesturePolicy: TapHandler.DragThreshold
            onTapped: {
                root.forceActiveFocus();
                root.toggle();
            }
        }

        // the slab: the design's card plane, its edge taking the accent under focus
        CutRect {
            anchors.fill: parent
            fill: root._planes.card
            strokeWidth: 1
            strokeColor: root.activeFocus ? root.accent
                : Qt.colorEqual(root._planes.cardStroke, "transparent") ? Lithic.alpha(root.ink, 0.12)
                : root._planes.cardStroke
            cut: Lithic.cut.mid
        }

        // the mark, white on clear, for the shader to read as dot coverage
        Item {
            id: glyphSource
            width: 128
            height: 128

            Text {
                anchors.centerIn: parent
                visible: !root._hasLogo
                text: root.glyph
                color: "white"
                textFormat: Text.PlainText
                font.family: root.glyph.length > 1 ? Lithic.font.icons : Lithic.font.sans
                font.pixelSize: root.glyph.length > 1 ? 112 : 96
                font.weight: Font.Bold
                renderType: Text.QtRendering
            }

            Image {
                anchors.centerIn: parent
                visible: root._hasLogo
                width: 112
                height: 112
                source: root._hasLogo && !root._soft ? root.logo : ""
                sourceSize: Qt.size(112, 112)
                fillMode: Image.PreserveAspectFit
                smooth: true
            }
        }

        ShaderEffectSource {
            id: glyphTexture
            sourceItem: glyphSource
            hideSource: true
            live: true
            textureSize: Qt.size(128, 128)
            smooth: true
            visible: false
        }

        // the QR, one pixel a module, white for a dark module
        Canvas {
            id: qrSource
            width: Math.max(1, root._modules)
            height: Math.max(1, root._modules)
            renderTarget: Canvas.Image
            onWidthChanged: qrSource.requestPaint()
            onPaint: {
                const ctx = qrSource.getContext("2d");
                ctx.clearRect(0, 0, qrSource.width, qrSource.height);
                ctx.fillStyle = "white";
                const rows = root._rows;
                for (let y = 0; y < rows.length; y++) {
                    const row = rows[y];
                    for (let x = 0; x < row.length; x++)
                        if (row.charAt(x) === "1")
                            ctx.fillRect(x, y, 1, 1);
                }
            }
        }

        ShaderEffectSource {
            id: qrTexture
            sourceItem: qrSource
            hideSource: true
            live: true
            textureSize: Qt.size(qrSource.width, qrSource.height)
            smooth: false
            visible: false
        }

        // the matrix, inset in the slab
        ShaderEffect {
            id: face
            anchors.fill: parent
            anchors.margins: root._pad
            visible: !root._soft
            // the lite film draws the face once and repaints it only when the card turns
            layer.enabled: Look.lite

            property var glyph: glyphTexture
            property var qr: qrTexture
            // declared by the shader, unused by this look; kept so the uniform has a property
            property real time: 0
            property size size: Qt.size(face.width, face.height)
            property real grid: root._grid
            property real morph: root._morph
            // the glyph's ink turns to the QR's dark ink as the code arrives
            property color ink: Lithic.mix(root.ink, root.qrInk, root._morph)
            property color accent: root.accent
            property color paper: root.paper
            // the foil runs on the glyph and through the morph, then slides off the code so
            // nothing tints a module once it must scan
            property point tilt: Qt.point(tiltX.value + Math.max(0, (root._morph - 0.85) / 0.15) * 20, tiltY.value)

            fragmentShader: Qt.resolvedUrl("../shaders/qrdots.frag.qsb")
        }

        // without a shader: the mark flat in the ink, the QR as squares on paper
        Loader {
            anchors.fill: parent
            anchors.margins: root._pad
            active: root._soft
            sourceComponent: Item {
                Text {
                    anchors.centerIn: parent
                    visible: root._morph < 0.5 && !root._hasLogo
                    text: root.glyph
                    color: root.ink
                    textFormat: Text.PlainText
                    font.family: root.glyph.length > 1 ? Lithic.font.icons : Lithic.font.sans
                    font.pixelSize: Math.round(root._cardSide * 0.4)
                    font.weight: Font.Bold
                }
                Image {
                    anchors.centerIn: parent
                    visible: root._morph < 0.5 && root._hasLogo
                    width: Math.round(parent.width * 0.62)
                    height: width
                    source: root._svg.length > 0 ? root._tinted(root.ink) : ""
                    sourceSize: Qt.size(width, height)
                    fillMode: Image.PreserveAspectFit
                    smooth: true
                }
                Canvas {
                    id: flatQr
                    anchors.fill: parent
                    visible: root._morph >= 0.5
                    readonly property var rows: root._rows
                    onRowsChanged: flatQr.requestPaint()
                    onWidthChanged: flatQr.requestPaint()
                    onPaint: {
                        const ctx = flatQr.getContext("2d");
                        ctx.fillStyle = root.paper;
                        ctx.fillRect(0, 0, flatQr.width, flatQr.height);
                        const rows = flatQr.rows;
                        if (rows.length === 0)
                            return;
                        const n = rows.length + 2;
                        const m = Math.floor(flatQr.width / n);
                        const o = Math.floor((flatQr.width - m * n) / 2) + m;
                        ctx.fillStyle = root.qrInk;
                        for (let y = 0; y < rows.length; y++)
                            for (let x = 0; x < rows[y].length; x++)
                                if (rows[y].charAt(x) === "1")
                                    ctx.fillRect(o + x * m, o + y * m, m, m);
                    }
                }
            }
        }
    }

    Scramble {
        id: caption
        anchors.top: card.bottom
        anchors.topMargin: Math.round(12 * root.unit)
        anchors.horizontalCenter: card.horizontalCenter
        width: Math.min(implicitWidth, root.width > 0 ? root.width : root._cardSide)
        horizontalAlignment: Text.AlignHCenter
        mono: true
        typeRole: "mono"
        color: root.qrShown ? root.ink : Lithic.fg2
        accent: root.accent
        font.pixelSize: Math.max(8, Math.round(10 * root.unit))
        text: root.showQr && root.captionAddress ? root._address : root.label
    }
}
