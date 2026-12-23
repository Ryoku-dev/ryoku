import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// Where a widget sits against the wallpaper's cut-out: behind it or in front.
// The chosen plate glides between the two halves: neutral in Lithic, the accent elsewhere.
CutRect {
    id: control

    property bool front: false
    property bool compact: false

    signal chose(bool front)

    readonly property bool quiet: Lithic.design === "lithic"
    readonly property real segmentHeight: control.compact ? 26 : 30
    cut: LithicTokens.cut.small
    fill: Lithic.field
    strokeWidth: 1
    strokeColor: Lithic.edge
    implicitWidth: behind.width + ahead.width + 6
    implicitHeight: control.segmentHeight + 6
    opacity: control.enabled ? 1 : Lithic.disabledOpacity
    activeFocusOnTab: true
    Accessible.role: Accessible.Grouping
    Accessible.name: I18n.tr("Depth")
    Keys.onLeftPressed: control.chose(false)
    Keys.onRightPressed: control.chose(true)

    CutRect {
        id: glide
        x: control.front ? ahead.x : behind.x
        y: 3
        width: control.front ? ahead.width : behind.width
        height: control.segmentHeight
        cut: LithicTokens.cut.token + 1
        fill: control.quiet ? Lithic.paint("segmentOn") : Lithic.gold
        ChiselNumberBehavior on x { duration: Lithic.style.motion.select }
        ChiselNumberBehavior on width { duration: Lithic.style.motion.select }
    }

    component Half: Item {
        id: half
        property bool on: false
        property string glyph: ""
        property string label: ""
        signal picked()
        width: row.implicitWidth + (control.compact ? 16 : 22)
        height: control.segmentHeight
        y: 3
        Row {
            id: row
            anchors.centerIn: parent
            spacing: 6
            Glyph {
                anchors.verticalCenter: parent.verticalCenter
                name: half.glyph
                size: control.compact ? 14 : 16
                ink: half.on ? (control.quiet ? Lithic.paint("segmentOnInk") : Lithic.onGold) : (halfHover.hovered ? Lithic.fg : Lithic.fg2)
            }
            Text {
                visible: half.label !== ""
                anchors.verticalCenter: parent.verticalCenter
                text: half.label
                color: half.on ? (control.quiet ? Lithic.paint("segmentOnInk") : Lithic.onGold) : (halfHover.hovered ? Lithic.fg : Lithic.fg2)
                font.family: Lithic.font.sans
                font.pixelSize: control.compact ? 12 : 13
                font.weight: Font.DemiBold
            }
        }
        HoverHandler {
            id: halfHover
            enabled: control.enabled
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            enabled: control.enabled
            onTapped: half.picked()
        }
    }

    Half {
        id: behind
        x: 3
        on: !control.front
        glyph: "flip_to_back"
        label: control.compact ? I18n.tr("Behind") : I18n.tr("Behind subject")
        onPicked: control.chose(false)
    }
    Half {
        id: ahead
        x: behind.x + behind.width
        on: control.front
        glyph: "flip_to_front"
        label: I18n.tr("In front")
        onPicked: control.chose(true)
    }
}
