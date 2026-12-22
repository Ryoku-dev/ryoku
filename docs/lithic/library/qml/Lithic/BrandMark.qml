import QtQuick
import QtQuick.Templates as T

T.AbstractButton {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property real markSize: root._s.size.brandMark
    property string previewState: ""
    // the host's own mark in onSel, with at most one jasper accent; null draws Ryoport's octagon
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
              ? Lithic.hoverFill(Lithic.sel, 1) : Lithic.sel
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
                function onOnSelChanged() { octagon.requestPaint() }
                function onJasperChanged() { octagon.requestPaint() }
            }

            onPaint: {
                const context = getContext("2d")
                context.reset()
                const side = Math.min(width, height)
                const centerX = width / 2
                const centerY = height / 2
                const apothem = side * root._s.size.brandOctagonApothemRatio
                const diagonal = apothem * (Math.SQRT2 - 1)

                context.strokeStyle = Lithic.onSel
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
                context.fillStyle = Lithic.onSel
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
