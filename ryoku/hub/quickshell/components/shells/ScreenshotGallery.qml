import QtQuick
import QtQuick.Controls as C
import Lithic
import Ryoku.Ui.Singletons

// a set of pictures in the page or in a dialog: the first large (kept to its shape, no taller
// than heroMax) and a row of thumbnails. Choosing one asks the host to enlarge it, in the
// PictureDialog that holds this gallery or that the page keeps for it; the gallery opens nothing
Column {
    id: root
    objectName: "hub-screenshot-gallery"
    property var images: []
    property string title: ""
    property bool showCover: true
    property real heroMax: 360
    property int currentIndex: 0
    // the band of this gallery a scrolling host shows, in the gallery's coordinates: Qt still
    // draws a Shape (every CutRect) scrolled wholly out of a clip, so plates outside it hide
    property real shownTop: -Infinity
    property real shownBottom: Infinity
    signal enlarge(int index)
    function shown(top, height) {
        return top + height > root.shownTop && top < root.shownBottom;
    }
    spacing: LithicTokens.space.s2
    onImagesChanged: root.currentIndex = 0

    function show(index) {
        if (index < 0 || index >= root.images.length)
            return;
        root.currentIndex = index;
        root.enlarge(index);
    }

    C.AbstractButton {
        id: hero
        width: parent.width
        readonly property real ratio: heroImage.implicitWidth > 0 ? heroImage.implicitHeight / heroImage.implicitWidth : 9 / 16
        height: root.showCover ? Math.min(width * hero.ratio, root.heroMax) : 0
        visible: root.showCover && root.images.length > 0
        Accessible.name: I18n.tr("View screenshots of %1").arg(root.title)
        background: CutRect {
            visible: root.shown(hero.y, hero.height)
            fill: Lithic.field
            strokeColor: Lithic.vein
            strokeWidth: LithicTokens.size.hairline
            cut: LithicTokens.cut.small
        }
        contentItem: Image {
            id: heroImage
            source: root.images[root.currentIndex] || ""
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            opacity: status === Image.Ready ? 1 : 0
            ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
        }
        onClicked: root.show(root.currentIndex)
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        focusPolicy: Qt.StrongFocus
        FocusRing { anchors.fill: parent; keyboardFocusVisible: parent.visualFocus }
    }

    Label {
        width: parent.width
        visible: root.images.length > 0
        text: I18n.tr("Screenshots · select an image to enlarge")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Flow {
        id: strip
        width: parent.width
        spacing: LithicTokens.space.s2
        Repeater {
            model: root.images
            C.AbstractButton {
                id: thumb
                required property string modelData
                required property int index
                width: 112
                height: 63
                Accessible.name: I18n.tr("View screenshot %1 of %2").arg(index + 1).arg(root.images.length)
                background: CutRect {
                    visible: root.shown(strip.y + thumb.y, thumb.height)
                    fill: thumb.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                    strokeColor: Lithic.vein
                    strokeWidth: LithicTokens.size.hairline
                    cut: LithicTokens.cut.small
                    ChiselColorBehavior on fill { duration: thumb.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut }
                }
                contentItem: Image { source: thumb.modelData; asynchronous: true; fillMode: Image.PreserveAspectFit; sourceSize.height: 126 }
                onClicked: root.show(thumb.index)
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                focusPolicy: Qt.StrongFocus
                FocusRing { anchors.fill: parent; keyboardFocusVisible: parent.visualFocus }
            }
        }
    }
}
