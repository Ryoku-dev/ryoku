import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root
    readonly property var _s: Lithic.styleOf(root)
    // Lithic keeps the accent for the one main action
    readonly property color _plane: root._s.look.layer ? Lithic.sel : Lithic.field
    readonly property color _ink: root._s.look.layer ? Lithic.onSel : Lithic.fg

    property real markSize: root._s.size.brandMark
    property string previewState: ""
    // the host's own mark in onSel (fg in Lithic), with at most one jasper accent; null draws Ryoport's octagon
    property Component mark: null
    readonly property bool forcedHover: previewState === "hover"
    readonly property bool forcedPress: previewState === "pressed"

    implicitWidth: markSize
    implicitHeight: markSize
    activeFocusOnTab: true
    hoverEnabled: true
    Accessible.name: Lithic.tr("Home")
    Accessible.role: Accessible.Button
    opacity: enabled ? 1 : Lithic.style.alpha.disabled
    Keys.onReturnPressed: event => visible ? click() : (event.accepted = false)
    Keys.onEnterPressed: event => visible ? click() : (event.accepted = false)

    HoverHandler { cursorShape: Qt.PointingHandCursor }

    background: CutRect {
        id: brandSurface
        fill: root.hovered || root.forcedHover
              ? Lithic.hoverFill(root._plane, 1) : root._plane
        cut: Math.min(width, height) * root._s.size.brandCutRatio
        ChiselColorBehavior on fill {
            duration: root.hovered || root.forcedHover
                      ? Lithic.style.motion.hoverIn
                      : Lithic.style.motion.hoverOut
        }

        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root.visualFocus || root.previewState === "focus"
            cut: brandSurface.cut
        }
    }

    contentItem: Item {
        y: root.down || root.forcedPress ? Lithic.pressSink : 0

        // the host's mark fits inside the square, inset by its cut
        Loader {
            readonly property real inset: Math.min(root.width, root.height) * root._s.size.brandCutRatio
            x: inset
            y: inset
            width: Math.max(0, parent.width - inset * 2)
            height: Math.max(0, parent.height - inset * 2)
            active: root.mark !== null
            sourceComponent: root.mark
        }

        Canvas {
            id: octagon
            anchors.fill: parent
            visible: root.mark === null
            antialiasing: true

            onWidthChanged: requestPaint()
            onHeightChanged: requestPaint()
            Connections {
                target: Lithic
                function onJasperChanged() { octagon.requestPaint() }
            }
            Connections {
                target: root
                function on_InkChanged() { octagon.requestPaint() }
            }

            onPaint: {
                const context = getContext("2d")
                context.reset()
                const side = Math.min(width, height)
                const centerX = width / 2
                const centerY = height / 2
                const apothem = side * root._s.size.brandOctagonApothemRatio
                const diagonal = apothem * (Math.SQRT2 - 1)

                context.strokeStyle = root._ink
                context.lineWidth = root._s.size.brandOutline
                context.lineJoin = "miter"
                context.beginPath()
                context.moveTo(centerX - diagonal, centerY - apothem)
                context.lineTo(centerX + diagonal, centerY - apothem)
                context.lineTo(centerX + apothem, centerY - diagonal)
                context.lineTo(centerX + apothem, centerY + diagonal)
                context.lineTo(centerX + diagonal, centerY + apothem)
                context.lineTo(centerX - diagonal, centerY + apothem)
                context.lineTo(centerX - apothem, centerY + diagonal)
                context.lineTo(centerX - apothem, centerY - diagonal)
                context.closePath()
                context.stroke()

                const pointRadius = side * root._s.size.brandPointRatio
                context.fillStyle = root._ink
                context.fillRect(centerX - pointRadius, centerY - pointRadius,
                                 pointRadius * 2, pointRadius * 2)

                context.fillStyle = Lithic.jasper
                context.beginPath()
                context.moveTo(centerX + side * root._s.size.brandPointerNearRatio,
                               centerY + side * root._s.size.brandPointerNearRatio)
                context.lineTo(centerX + side * root._s.size.brandPointerFarRatio,
                               centerY + side * root._s.size.brandPointerMidRatio)
                context.lineTo(centerX + side * root._s.size.brandPointerMidRatio,
                               centerY + side * root._s.size.brandPointerFarRatio)
                context.closePath()
                context.fill()
            }
        }
    }
}
