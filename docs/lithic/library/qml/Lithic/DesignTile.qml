import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root
    readonly property var _s: Lithic.styleOf(root)
    readonly property bool _layer: root._s.look.layer

    property alias title: root.text
    property string status: ""
    // "", "light", "standard" or "heavy": what running the look costs
    property string resource: ""
    property url source: ""
    // the preview moves (an animated WebP or GIF of the look at work): it floats on the
    // tile's own plane, fitted whole, plays only while the tile is on screen and holds its
    // first frame under reduced motion
    property bool animated: false
    property bool current: false
    property bool selected: false
    property string unavailable: ""
    property bool busy: false
    property string actionText: ""
    property string actionKind: "line"
    property string actionGlyph: ""
    property bool focusVisible: false
    property string previewState: ""

    signal actionTriggered()

    readonly property bool _hoverActive: enabled && !selected && (hovered || previewState === "hover")
    readonly property bool _pressActive: enabled && (down || previewState === "pressed")
    readonly property bool _focusActive: visualFocus || focusVisible || previewState === "focus"
    readonly property bool _onSel: selected || current
    readonly property real _inset: LithicTokens.space.s1
    readonly property real _previewCut: _layer ? Math.max(0, root._s.corner.tile - _inset)
        : Math.round(LithicTokens.cut.small - _inset * (2 - Math.SQRT2))
    readonly property real _previewWidth: Math.max(0, width - _inset * 2)
    readonly property real _previewHeight: Math.round(_previewWidth / root._s.size.designPreviewRatio)
    readonly property real _textTop: _inset + _previewHeight
    readonly property color _baseFill: selected ? Lithic.paint(_layer ? "rowOn" : "chipOn", root._s)
        : _layer ? Lithic.paint("card", root._s) : Lithic.slab
    readonly property color _ink: _onSel ? Lithic.paint("rowOnInk", root._s) : Lithic.fg
    readonly property color _quietInk: _onSel ? (_layer ? _ink : Lithic.onSel2) : Lithic.fg2
    readonly property bool _showImage: source.toString().length > 0
                                       && (animated ? motion.status === Image.Ready : image.status === Image.Ready)
    readonly property bool _playing: animated && visible && Window.window !== null && Window.window.visible
                                     && !Lithic.reduceMotion

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    opacity: enabled ? 1 : Lithic.disabledOpacity
    implicitWidth: root._s.size.catalogueTileWidthMin
    implicitHeight: _textTop + LithicTokens.space.s2 * 2 + Lithic.typeStyle("row", root._s).lineHeight
                    + root._s.size.plaqueHeightSmall
    leftPadding: LithicTokens.space.s3
    rightPadding: LithicTokens.space.s3
    topPadding: _textTop + LithicTokens.space.s2
    bottomPadding: LithicTokens.space.s2

    Accessible.role: Accessible.Button
    Accessible.description: busy
                            ? Lithic.tr("%1, busy").arg(unavailable.length > 0 ? unavailable : status)
                            : unavailable.length > 0 ? unavailable : status
    Accessible.selected: selected
    Accessible.checkable: true
    Accessible.checked: current
    Accessible.name: text

    HoverHandler { cursorShape: Qt.PointingHandCursor }

    background: Item {
        FocusRing {
            x: -outset
            y: -outset
            width: root.width + outset * 2
            height: root.height + outset * 2
            keyboardFocusVisible: root._focusActive
            part: "tile"
        }

        CutRect {
            id: plane
            anchors.fill: parent
            part: "tile"
            shadow: "card"
            pressSource: root
            pressInk: root._ink
            fill: root._pressActive ? Lithic.pressRow(root._baseFill)
                : root._hoverActive ? Lithic.mix(root._baseFill, Lithic.fg, Lithic.style.alpha.hoverPlane)
                : root._baseFill
            strokeColor: root._layer ? Lithic.paint("cardStroke", root._s) : Lithic.vein
            strokeWidth: root.selected ? 0 : root._s.size.hairline

            ChiselColorBehavior on fill {
                duration: root._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
            }
        }

        // the look in use: bone under the text block only
        CutRect {
            visible: root.current && !root.selected
            y: root._textTop
            width: root.width
            height: root.height - y
            fill: Lithic.paint("rowOn", root._s)
            part: "tile"
            cutTopLeft: 0
            cutTopRight: 0
        }

        CutClip {
            x: root._inset
            y: root._inset
            width: root._previewWidth
            height: root._previewHeight
            cut: root._previewCut
            behind: plane.fill
            squareBottom: true
            opacity: root.unavailable.length > 0 ? Lithic.disabledOpacity : 1

            // a hatch on field until there is a picture; a moving preview has no ground of
            // its own, so it lies on the tile's plane, or on the paper inside the bone frame
            // of a selected tile
            Rectangle {
                width: root._previewWidth
                height: root._previewHeight
                visible: !root._showImage || root.animated
                color: !root._showImage ? Lithic.field : root.selected ? root._layer ? Lithic.paint("card", root._s) : Lithic.slab : "transparent"

                Hatch {
                    anchors.fill: parent
                    visible: !root._showImage && root._s.look.engraved
                }
            }

            Image {
                id: image
                width: root._previewWidth
                height: root._previewHeight
                visible: root._showImage && !root.animated
                source: root.animated ? "" : root.source
                fillMode: Image.PreserveAspectCrop
                asynchronous: true
                cache: true
                sourceSize.width: Math.ceil(root._previewWidth * Screen.devicePixelRatio)
                sourceSize.height: Math.ceil(root._previewHeight * Screen.devicePixelRatio)
            }

            AnimatedImage {
                id: motion
                x: LithicTokens.space.s2
                y: LithicTokens.space.s2
                width: root._previewWidth - LithicTokens.space.s2 * 2
                height: root._previewHeight - LithicTokens.space.s2 * 2
                visible: root._showImage && root.animated
                source: root.animated ? root.source : ""
                fillMode: Image.PreserveAspectFit
                asynchronous: true
                cache: false
                smooth: true
                mipmap: true
                playing: root._playing
                onPlayingChanged: if (!playing && status === Image.Ready) currentFrame = 0
            }
        }
    }

    contentItem: Item {
        Label {
            id: titleLabel
            x: 0
            y: 0
            width: parent.width - (markLabel.visible ? markLabel.implicitWidth + LithicTokens.space.s2 : 0)
            text: root.text
            typeRole: "row"
            ink: root._ink
            maximumLineCount: 1
        }

        Label {
            id: markLabel
            visible: text.length > 0
            anchors.right: parent.right
            anchors.baseline: titleLabel.baseline
            text: root.resource === "light" ? Lithic.tr("Light")
                : root.resource === "standard" ? Lithic.tr("Standard")
                : root.resource === "heavy" ? Lithic.tr("Heavy") : ""
            typeRole: "detail"
            ink: root._onSel ? root._quietInk : root.resource === "heavy" ? Lithic.amber : Lithic.fg2
        }

        Item {
            id: statusLine
            x: 0
            y: titleLabel.height
            width: parent.width
            height: root._s.size.plaqueHeightSmall

            Working {
                id: working
                visible: root.busy
                active: root.busy
                size: Lithic.typeStyle("caption", root._s).lineHeight
                anchors.verticalCenter: parent.verticalCenter
            }

            // two caption lines fill the status line's height, so a narrow tile wraps its status, never cuts it
            Label {
                x: working.visible ? working.width + LithicTokens.space.s2 : 0
                anchors.verticalCenter: parent.verticalCenter
                width: Math.max(0, (action.visible ? action.x - LithicTokens.space.s2 : parent.width) - x)
                text: root.unavailable.length > 0 ? root.unavailable : root.status
                typeRole: "caption"
                ink: root._quietInk
                wrapMode: Text.Wrap
                maximumLineCount: 2
            }

            Plaque {
                id: action
                visible: root.actionText.length > 0
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                small: true
                // the selection fill IS the card's own colour now, so a button would vanish
                // into it; on a selected card the action sits on the paper instead
                kind: root._onSel ? "tonal" : root.actionKind
                text: root.actionText
                glyph: root.actionGlyph
                onClicked: root.actionTriggered()
            }
        }
    }
}
