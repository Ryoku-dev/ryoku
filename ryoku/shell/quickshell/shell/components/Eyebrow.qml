import QtQuick
import shell.services
import Ryoku.Ui.Singletons

// section eyebrow, the website's `.eyebrow`: a short vermilion tick, then the
// 力 seal, then a mono uppercase label with wide tracking. the pill surfaces'
// header idiom, replacing the bare "力 LABEL" row. scales with `s`.
Row {
    id: eye

    property string label: ""
    property real s: 1
    property bool mark: true           // lead with the 力 seal after the tick
    property color tick: Theme.primary
    property color labelColor: Theme.onSurfaceVariant
    // 0 keeps the natural width every existing caller expects; a positive
    // limit caps the row so a long translation elides instead of spilling
    // into a neighbouring column.
    property real maxWidth: 0

    spacing: 9 * eye.s

    // tick + gap + (optional seal + gap): space the label cannot use.
    readonly property real leadWidth: tickBar.width + eye.spacing
        + (seal.visible ? seal.width + eye.spacing : 0)

    Rectangle {                        // the vermilion tick
        id: tickBar
        anchors.verticalCenter: parent.verticalCenter
        width: 20 * eye.s
        height: 1.5 * eye.s
        color: eye.tick
    }

    BrandMark {
        id: seal
        visible: eye.mark
        anchors.verticalCenter: parent.verticalCenter
        size: 13 * eye.s
        color: eye.tick
        opacity: 0.9
    }

    Text {
        anchors.verticalCenter: parent.verticalCenter
        // Text only elides with an explicit width; use what the caller left
        // after the tick and seal, never more than the label's natural width.
        width: eye.maxWidth > 0
            ? Math.min(implicitWidth, Math.max(0, eye.maxWidth - eye.leadWidth))
            : implicitWidth
        text: I18n.tr(eye.label)
        color: eye.labelColor
        font.family: Theme.mono
        font.pixelSize: 9.5 * eye.s
        font.weight: Font.DemiBold
        font.letterSpacing: 2.6 * eye.s
        font.capitalization: Font.AllUppercase
        elide: Text.ElideRight
    }
}
