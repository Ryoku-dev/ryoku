import QtQuick
import Ryoku.Ui.Singletons

// Lays its children on one card in the sheared box card.frag draws, with the title on the
// card's own bottom band. A filter roll brings the card in from its right edge with the image
// riding the moving edge; the children ride it at the full width, so words never reflow.
Item {
    id: overlay

    property rect cardRect
    property point shear
    property vector4d radii
    property real reveal: 1
    property string title
    default property alias content: rider.data

    readonly property real sx: overlay.shear.x * 0.5
    readonly property real ty: overlay.shear.y * 0.5
    readonly property real innerW: Math.max(overlay.cardRect.width - 2 * Math.abs(overlay.sx), 2)
    readonly property real innerH: Math.max(overlay.cardRect.height - 2 * Math.abs(overlay.ty), 2)
    readonly property real fullW: Math.max(overlay.cardRect.width / Math.max(overlay.reveal, 0.05)
                                           - 2 * Math.abs(overlay.sx), 2)

    Item {
        x: overlay.cardRect.x + (overlay.cardRect.width - overlay.innerW) * 0.5
        y: overlay.cardRect.y + (overlay.cardRect.height - overlay.innerH) * 0.5
        width: overlay.innerW
        height: overlay.innerH
        clip: true
        transform: Matrix4x4 {
            matrix: Qt.matrix4x4(1, -2 * overlay.sx / overlay.innerH, 0, overlay.sx,
                                 -2 * overlay.ty / overlay.innerW, 1, 0, overlay.ty,
                                 0, 0, 1, 0,
                                 0, 0, 0, 1)
        }

        // Cut to the card's corner arcs whatever the band height.
        Item {
            id: band
            visible: overlay.title.length > 0
                && overlay.innerW > 36 * Theme.scale && overlay.innerH > 22 * Theme.scale
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: titleText.implicitHeight + 12 * Theme.scale
            clip: true

            Rectangle {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: Math.max(parent.height, 2 * Math.max(overlay.radii.z, overlay.radii.w))
                color: Theme.withAlpha(Theme.background, 0.62)
                bottomRightRadius: overlay.radii.z
                bottomLeftRadius: overlay.radii.w
            }
        }

        Item {
            id: rider
            width: overlay.fullW
            height: parent.height

            Text {
                id: titleText
                visible: band.visible
                x: 12 * Theme.scale
                y: rider.height - band.height + (band.height - titleText.implicitHeight) * 0.5
                width: rider.width - 24 * Theme.scale
                text: overlay.title
                elide: Text.ElideRight
                font.family: Theme.sans
                font.weight: Font.DemiBold
                font.pixelSize: Theme.fontBody
                color: Theme.surfaceText
                renderType: Text.NativeRendering
            }
        }
    }
}
