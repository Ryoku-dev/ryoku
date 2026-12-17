import QtQuick
import QtQuick.Effects
import QtQuick.Layouts
import Ryoku.Ui.Singletons

// Floating colour picker styled as a bare folio plate: a saturation/brightness
// field, a hue rail, a hex field and a row of swatches. The caller positions
// and dismisses it; picked() fires on release, hex commit and swatch clicks.
Item {
    id: picker

    property string value: "#FFFFFF"

    signal picked(string hex)

    property var draftHsv: ({ h: 0, s: 0, v: 1 })
    property string draftHex: "#FFFFFF"
    property string hexDraft: "#FFFFFF"
    property bool _drag: false

    readonly property var swatches: [
        "#FFFFFF", "#E6E1E5", "#8C8791", "#2B2930",
        "#F28B82", "#F6AE6D", "#F7D774", "#9AD29A",
        "#7FD1C7", "#7FAEE8", "#A895E8", "#E89AB9"
    ]

    implicitWidth: 264 * Theme.scale
    implicitHeight: body.implicitHeight + 32 * Theme.scale
    height: implicitHeight

    Component.onCompleted: picker._syncFromValue()
    onValueChanged: if (!picker._drag) picker._syncFromValue()
    onVisibleChanged: if (visible) picker._syncFromValue()
    onDraftHsvChanged: {
        svCanvas.requestPaint()
        hueCanvas.requestPaint()
    }

    function normalized(text) {
        var s = String(text || "").trim()
        if (s.charAt(0) !== "#")
            s = "#" + s
        return /^#[0-9a-fA-F]{6}$/.test(s) ? s.toUpperCase() : "#FFFFFF"
    }

    function toHsv(hex) {
        var c = Qt.color(picker.normalized(hex))
        var r = c.r, g = c.g, b = c.b
        var max = Math.max(r, g, b), min = Math.min(r, g, b)
        var d = max - min, h = 0
        if (d > 0) {
            if (max === r)
                h = 60 * (((g - b) / d) % 6)
            else if (max === g)
                h = 60 * (((b - r) / d) + 2)
            else
                h = 60 * (((r - g) / d) + 4)
        }
        if (h < 0)
            h += 360
        return { h: h, s: max === 0 ? 0 : d / max, v: max }
    }

    function toHex(hsv) {
        var c = Qt.hsva((Number(hsv.h) || 0) / 360,
                        picker._clamp01(Number(hsv.s) || 0),
                        picker._clamp01(isNaN(Number(hsv.v)) ? 1 : Number(hsv.v)), 1)
        function part(v) {
            var s = Math.round(v * 255).toString(16).toUpperCase()
            return s.length < 2 ? "0" + s : s
        }
        return "#" + part(c.r) + part(c.g) + part(c.b)
    }

    function _clamp01(x) { return Math.max(0, Math.min(1, Number(x))) }

    function _rgbString(h, s, v) {
        var c = Qt.hsva((((Number(h) % 360) + 360) % 360) / 360,
                        picker._clamp01(s), picker._clamp01(v), 1)
        return "rgb(" + Math.round(c.r * 255) + "," + Math.round(c.g * 255) + "," + Math.round(c.b * 255) + ")"
    }

    function _syncFromValue() {
        var h = picker.normalized(picker.value)
        picker.draftHex = h
        picker.hexDraft = h
        picker.draftHsv = picker.toHsv(h)
    }

    function _refreshFromHsv() {
        picker.draftHex = picker.toHex(picker.draftHsv)
        picker.hexDraft = picker.draftHex
    }

    function _setHue(degrees) {
        var h = ((Number(degrees) % 360) + 360) % 360
        picker.draftHsv = ({
            h: h,
            s: Number(picker.draftHsv.s) || 0,
            v: isNaN(Number(picker.draftHsv.v)) ? 1 : Number(picker.draftHsv.v)
        })
        picker._refreshFromHsv()
    }

    function _setSv(saturation, brightness) {
        picker.draftHsv = ({
            h: Number(picker.draftHsv.h) || 0,
            s: picker._clamp01(saturation),
            v: picker._clamp01(brightness)
        })
        picker._refreshFromHsv()
    }

    function _commit() {
        picker.picked(picker.draftHex)
    }

    function applyHex(text) {
        var s = String(text || "").trim()
        if (!/^#?[0-9a-fA-F]{6}$/.test(s)) {
            picker.hexDraft = picker.draftHex
            return
        }
        var h = picker.normalized(s)
        picker.draftHex = h
        picker.hexDraft = h
        picker.draftHsv = picker.toHsv(h)
        picker.picked(h)
    }

    function _roundRect(ctx, x, y, w, h, r) {
        ctx.beginPath()
        ctx.moveTo(x + r, y)
        ctx.lineTo(x + w - r, y)
        ctx.quadraticCurveTo(x + w, y, x + w, y + r)
        ctx.lineTo(x + w, y + h - r)
        ctx.quadraticCurveTo(x + w, y + h, x + w - r, y + h)
        ctx.lineTo(x + r, y + h)
        ctx.quadraticCurveTo(x, y + h, x, y + h - r)
        ctx.lineTo(x, y + r)
        ctx.quadraticCurveTo(x, y, x + r, y)
        ctx.closePath()
    }

    function _marker(ctx, x, y, r) {
        ctx.lineWidth = 1
        ctx.strokeStyle = "rgba(0,0,0,0.9)"
        ctx.beginPath()
        ctx.arc(x, y, r + 1.5 * Theme.scale, 0, Math.PI * 2, false)
        ctx.stroke()
        ctx.lineWidth = 2
        ctx.strokeStyle = "rgba(255,255,255,0.95)"
        ctx.beginPath()
        ctx.arc(x, y, r, 0, Math.PI * 2, false)
        ctx.stroke()
    }

    RectangularShadow {
        anchors.fill: panel
        offset.y: 7 * Theme.scale
        blur: 20 * Theme.scale
        color: Qt.rgba(0, 0, 0, 0.42)
        cached: true
    }

    Rectangle {
        id: panel
        anchors.fill: parent
        radius: Theme.radius
        color: Theme.withAlpha(Theme.surface, 0.99)
        border.width: 1
        border.color: Theme.withAlpha(Theme.outline, 0.6)
    }

    // Swallow clicks on the plate so the backdrop only dismisses outside it.
    MouseArea { anchors.fill: parent }

    Column {
        id: body
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 16 * Theme.scale
        spacing: 12 * Theme.scale

        Item {
            id: svArea
            width: parent.width
            height: 168 * Theme.scale

            Canvas {
                id: svCanvas
                anchors.fill: parent
                renderTarget: Canvas.FramebufferObject
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()

                onPaint: {
                    var ctx = getContext("2d")
                    ctx.reset()
                    if (width <= 0 || height <= 0)
                        return
                    var h = Number(picker.draftHsv.h) || 0
                    var s = Number(picker.draftHsv.s) || 0
                    var v = Number(picker.draftHsv.v)
                    if (isNaN(v)) v = 1
                    var r = 5 * Theme.scale
                    ctx.save()
                    picker._roundRect(ctx, 0, 0, width, height, r)
                    ctx.clip()
                    var hg = ctx.createLinearGradient(0, 0, width, 0)
                    hg.addColorStop(0, "#FFFFFF")
                    hg.addColorStop(1, picker._rgbString(h, 1, 1))
                    ctx.fillStyle = hg
                    ctx.fillRect(0, 0, width, height)
                    var vg = ctx.createLinearGradient(0, 0, 0, height)
                    vg.addColorStop(0, "rgba(0,0,0,0)")
                    vg.addColorStop(1, "rgba(0,0,0,1)")
                    ctx.fillStyle = vg
                    ctx.fillRect(0, 0, width, height)
                    ctx.restore()

                    var rr = 7 * Theme.scale
                    var mx = Math.max(rr, Math.min(width - rr, s * width))
                    var my = Math.max(rr, Math.min(height - rr, (1 - v) * height))
                    picker._marker(ctx, mx, my, rr)
                }
            }

            Rectangle {
                anchors.fill: parent
                radius: 5 * Theme.scale
                color: "transparent"
                border.width: 1
                border.color: Theme.withAlpha(Theme.outline, 0.55)
            }

            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.LeftButton
                cursorShape: Qt.CrossCursor
                onPressed: (mouse) => {
                    picker._drag = true
                    picker._setSv(mouse.x / width, 1 - mouse.y / height)
                }
                onPositionChanged: (mouse) => {
                    if (pressed)
                        picker._setSv(mouse.x / width, 1 - mouse.y / height)
                }
                onReleased: {
                    if (picker._drag) {
                        picker._drag = false
                        picker._commit()
                    }
                }
                onCanceled: picker._drag = false
            }
        }

        Item {
            id: hueArea
            width: parent.width
            height: 18 * Theme.scale

            readonly property real _inset: 8 * Theme.scale

            Canvas {
                id: hueCanvas
                anchors.fill: parent
                renderTarget: Canvas.FramebufferObject
                onWidthChanged: requestPaint()
                onHeightChanged: requestPaint()

                onPaint: {
                    var ctx = getContext("2d")
                    ctx.reset()
                    if (width <= 0 || height <= 0)
                        return
                    var pad = hueArea._inset
                    var trackW = Math.max(1, width - 2 * pad)
                    var trackH = Math.max(8 * Theme.scale, height - 8 * Theme.scale)
                    var y = (height - trackH) / 2
                    var r = trackH / 2
                    ctx.save()
                    picker._roundRect(ctx, pad, y, trackW, trackH, r)
                    ctx.clip()
                    var g = ctx.createLinearGradient(pad, 0, pad + trackW, 0)
                    var stops = [0, 60, 120, 180, 240, 300, 360]
                    for (var i = 0; i < stops.length; ++i)
                        g.addColorStop(i / (stops.length - 1), picker._rgbString(stops[i], 1, 1))
                    ctx.fillStyle = g
                    ctx.fillRect(pad, y, trackW, trackH)
                    ctx.restore()

                    var hue = Number(picker.draftHsv.h) || 0
                    var rr = 7 * Theme.scale
                    var mx = Math.max(rr, Math.min(width - rr, pad + (hue / 360) * trackW))
                    picker._marker(ctx, mx, height / 2, rr)
                }
            }

            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.LeftButton
                cursorShape: Qt.SizeHorCursor
                function _hueAt(x) {
                    var pad = hueArea._inset
                    var span = Math.max(1, width - 2 * pad)
                    return Math.max(0, Math.min(1, (x - pad) / span)) * 360
                }
                onPressed: (mouse) => {
                    picker._drag = true
                    picker._setHue(_hueAt(mouse.x))
                }
                onPositionChanged: (mouse) => {
                    if (pressed)
                        picker._setHue(_hueAt(mouse.x))
                }
                onReleased: {
                    if (picker._drag) {
                        picker._drag = false
                        picker._commit()
                    }
                }
                onCanceled: picker._drag = false
            }
        }

        RowLayout {
            width: parent.width
            spacing: 8 * Theme.scale

            Rectangle {
                Layout.preferredWidth: 32 * Theme.scale
                Layout.preferredHeight: 32 * Theme.scale
                radius: Theme.radius
                color: picker.draftHex
                border.width: 1
                border.color: Theme.withAlpha(Theme.outline, 0.6)
                Behavior on color { ColorAnimation { duration: Theme.fast } }
            }

            TextField {
                id: hexField
                Layout.fillWidth: true
                variant: "field"
                text: picker.hexDraft
                placeholder: I18n.tr("#RRGGBB")
                onEdited: (text) => picker.hexDraft = text
                onCommitted: (text) => {
                    picker.hexDraft = text
                    picker.applyHex(text)
                }
            }
        }

        Text {
            text: I18n.tr("Swatches")
            font.family: Theme.sans
            font.weight: Font.Medium
            font.pixelSize: Theme.fontFine
            color: Theme.withAlpha(Theme.surfaceText, 0.55)
            renderType: Text.NativeRendering
        }

        Flow {
            width: parent.width
            spacing: 7 * Theme.scale

            Repeater {
                model: picker.swatches
                delegate: Rectangle {
                    required property string modelData
                    readonly property bool current: picker.draftHex === String(modelData).toUpperCase()

                    width: 20 * Theme.scale
                    height: 20 * Theme.scale
                    radius: width / 2
                    color: modelData
                    border.width: current ? 2 : 1
                    border.color: current ? Theme.withAlpha(Theme.surfaceText, 0.9)
                                                                : Theme.withAlpha(Theme.outline, 0.5)
                    opacity: swatchMouse.containsMouse ? 0.82 : 1

                    MouseArea {
                        id: swatchMouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: picker.applyHex(parent.modelData)
                    }
                }
            }
        }
    }
}
