pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import ".."
import "../look"

Item {
    id: root

    required property Item card
    readonly property real s: root.card.s
    readonly property real cut: Math.round(12 * root.s)
    readonly property real headH: Math.round(34 * root.s)
    readonly property real pad: Math.round(10 * root.s)
    readonly property real contentTop: root.headH + ruler.implicitHeight + Math.round(8 * root.s)
    readonly property real contentPad: root.pad

    // Sweeping landing shine (runs once per mount when motion allowed)
    property real shine: -0.35
    SequentialAnimation {
        id: shineAnim
        PauseAnimation { duration: Math.min(root.card.appearIndex, 6) * 45 + 120 }
        NumberAnimation {
            target: root
            property: "shine"
            from: -0.35
            to: 1.35
            duration: 680
            easing.type: Easing.OutCubic
        }
    }
    Component.onCompleted: {
        if (!GameBarTone.reduceMotion && root.card.barOpen)
            shineAnim.restart();
    }

    // Outer chamfered stone2 plate with EdgeLight
    CutRect {
        anchors.fill: parent
        design: "lithic"
        cut: root.cut
        fill: root.card.barOpen ? GameBarTone.pane : Lithic.alpha(GameBarTone.pane, 0.88)
        strokeColor: root.card.dragging || root.card.resizing ? GameBarTone.select
            : (root.card.pinned && !root.card.barOpen ? Lithic.alpha(GameBarTone.gold, 0.5) : GameBarTone.paneStroke)
        strokeWidth: LithicTokens.size.hairline
        lit: root.card.barOpen
        ChiselColorBehavior on strokeColor { duration: GameBarTone.dur(120) }
    }

    // One-shot landing metallic shine clipped inside the chamfered outline
    Shape {
        anchors.fill: parent
        visible: root.shine > -0.3 && root.shine < 1.3
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            strokeColor: "transparent"
            fillGradient: LinearGradient {
                x1: root.shine * root.width - 42 * root.s
                y1: 0
                x2: root.shine * root.width + 42 * root.s
                y2: root.height * 0.45
                GradientStop { position: 0; color: "transparent" }
                GradientStop {
                    position: 0.5
                    color: GameBarTone.dark ? Lithic.alpha(GameBarTone.ink, 0.065) : Lithic.alpha(GameBarTone.overlay, 0.7)
                }
                GradientStop { position: 1; color: "transparent" }
            }
            PathPolyline {
                path: [
                    Qt.point(root.cut, 0), Qt.point(root.width - root.cut, 0),
                    Qt.point(root.width, root.cut), Qt.point(root.width, root.height - root.cut),
                    Qt.point(root.width - root.cut, root.height), Qt.point(root.cut, root.height),
                    Qt.point(0, root.height - root.cut), Qt.point(0, root.cut),
                    Qt.point(root.cut, 0)
                ]
            }
        }
    }

    // Corner print crop marks when dragging or pinned
    Repeater {
        model: root.card.dragging || root.card.pinned
            ? [{ sx: 1, sy: 1 }, { sx: -1, sy: 1 }, { sx: -1, sy: -1 }, { sx: 1, sy: -1 }]
            : []
        delegate: Item {
            required property var modelData
            readonly property real off: Math.round(3 * root.s)
            readonly property real arm: Math.round(10 * root.s)
            readonly property real t: Math.max(1.5, Math.round(1.5 * root.s))
            readonly property color ink: root.card.dragging ? GameBarTone.select : Lithic.alpha(GameBarTone.gold, 0.7)
            readonly property real cx: modelData.sx > 0 ? -off : root.width + off
            readonly property real cy: modelData.sy > 0 ? -off : root.height + off

            Rectangle {
                x: modelData.sx > 0 ? cx : cx - arm
                y: modelData.sy > 0 ? cy : cy - t
                width: arm; height: t; color: ink
            }
            Rectangle {
                x: modelData.sx > 0 ? cx : cx - t
                y: modelData.sy > 0 ? cy : cy - arm
                width: t; height: arm; color: ink
            }
        }
    }

    // Recessed ground header band
    CutRect {
        id: headerBand
        x: LithicTokens.size.hairline
        y: LithicTokens.size.hairline
        width: parent.width - LithicTokens.size.hairline * 2
        height: root.headH
        design: "lithic"
        cutTopLeft: Math.max(0, root.cut - 1)
        cutTopRight: Math.max(0, root.cut - 1)
        cutBottomLeft: 0
        cutBottomRight: 0
        fill: root.card.barOpen ? GameBarTone.side : Lithic.alpha(GameBarTone.side, 0.86)

        Row {
            id: headLeft
            anchors.left: parent.left
            anchors.leftMargin: root.pad
            anchors.right: headActions.visible ? headActions.left : parent.right
            anchors.rightMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(7 * root.s)
            clip: true

            Label {
                visible: root.card.ordinal.length > 0
                anchors.verticalCenter: parent.verticalCenter
                text: "§ " + root.card.ordinal
                typeRole: "monoSm"
                ink: root.card.pinned ? GameBarTone.gold : GameBarTone.select
                font.letterSpacing: 0.8
            }

            GameBarGlyph {
                anchors.verticalCenter: parent.verticalCenter
                size: 15
                ink: root.card.pinned ? GameBarTone.gold : GameBarTone.ink2
                symbol: root.card.host ? root.card.host.symbolFor(root.card.cardId) : ""
                brand: root.card.iconGlyph
            }

            Label {
                id: titleLbl
                anchors.verticalCenter: parent.verticalCenter
                text: root.card.title
                typeRole: "monoSm"
                font.capitalization: Font.AllUppercase
                font.weight: Font.Bold
                font.letterSpacing: 1.2
                ink: GameBarTone.ink
            }

            Label {
                visible: GameBarTone.showGloss && root.card.gloss.length > 0
                    && (headLeft.x + titleLbl.x + titleLbl.implicitWidth + implicitWidth + 16 * root.s < headActions.x)
                anchors.verticalCenter: parent.verticalCenter
                text: root.card.gloss
                typeRole: "caption"
                font.pixelSize: Math.round(10.5 * root.s)
                inkRole: "fg3"
            }
        }

        Row {
            id: headActions
            anchors.right: parent.right
            anchors.rightMargin: Math.round(6 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(2 * root.s)
            opacity: root.card.barOpen ? 1 : 0
            visible: opacity > 0
            ChiselNumberBehavior on opacity { duration: GameBarTone.dur(120) }

            IconPlaque {
                small: true
                kind: root.card.pinned ? "on" : "quiet"
                glyph: "push_pin"
                notchTone: root.card.pinned ? "alive" : ""
                Accessible.name: root.card.pinned ? I18n.tr("Unpin card") : I18n.tr("Pin card")
                onClicked: if (root.card.cardId.length > 0) GameBarStore.togglePinned(root.card.cardId)
            }

            Item {
                width: Math.round(30 * root.s)
                height: Math.round(30 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                CutRect {
                    anchors.fill: parent
                    design: "lithic"
                    cut: 3 * root.s
                    fill: lCloseArea.containsMouse ? GameBarTone.hoverWash : "transparent"
                }
                Glyph {
                    anchors.centerIn: parent
                    name: "close"
                    size: 15
                    ink: lCloseArea.containsMouse ? GameBarTone.ink : GameBarTone.ink2
                    rotation: lCloseArea.containsMouse && !GameBarTone.reduceMotion ? 90 : 0
                    ChiselNumberBehavior on rotation { duration: 220 }
                }
                MouseArea {
                    id: lCloseArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: if (root.card.cardId.length > 0) GameBarStore.closeCard(root.card.cardId)
                }
                Accessible.role: Accessible.Button
                Accessible.name: I18n.tr("Close card")
            }
        }
    }

    // Lithic engraved tick ruler separating header from instrument body
    GameBarTickRuler {
        id: ruler
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.leftMargin: root.pad
        anchors.rightMargin: root.pad
        anchors.top: headerBand.bottom
        fillRatio: root.card.dragging || root.card.resizing ? 1 : (root.card.pinned ? 0.25 : -1)
        accent: root.card.dragging || root.card.resizing ? GameBarTone.select : GameBarTone.gold
    }

    // Live mono coordinate / size tag during drag or resize
    CutRect {
        visible: root.card.dragging || root.card.resizing
        anchors.left: parent.left
        anchors.bottom: parent.bottom
        anchors.leftMargin: root.pad
        anchors.bottomMargin: Math.round(6 * root.s)
        width: tagLbl.implicitWidth + Math.round(12 * root.s)
        height: Math.round(20 * root.s)
        design: "lithic"
        cut: 3 * root.s
        fill: GameBarTone.overlay
        strokeColor: GameBarTone.select
        strokeWidth: 1
        z: 10

        Label {
            id: tagLbl
            anchors.centerIn: parent
            text: root.card.resizing
                ? Math.round(root.card.width / root.s) + " × " + Math.round(root.card.height / root.s)
                : "X " + Math.round(root.card.parent ? root.card.parent.x : 0)
                    + " · Y " + Math.round(root.card.parent ? root.card.parent.y : 0)
            typeRole: "monoSm"
            ink: GameBarTone.select
            numeric: true
        }
    }

    // Chamfered etched resize ticks
    Canvas {
        visible: root.card.resizable && root.card.barOpen
        width: Math.round(18 * root.s)
        height: width
        x: parent.width - width - Math.round(2 * root.s)
        y: parent.height - height - Math.round(2 * root.s)
        opacity: root.card.resizing ? 1 : 0.45
        property color ink: root.card.resizing ? GameBarTone.select : GameBarTone.ink3
        onInkChanged: requestPaint()
        onWidthChanged: requestPaint()
        onPaint: {
            const c = getContext("2d");
            c.reset();
            c.strokeStyle = ink;
            c.lineWidth = Math.max(1, root.s);
            const offs = [4, 8, 12];
            for (let i = 0; i < offs.length; i++) {
                const o = offs[i] * root.s;
                c.beginPath();
                c.moveTo(width - o, height - 2);
                c.lineTo(width - 2, height - o);
                c.stroke();
            }
        }
    }
}
