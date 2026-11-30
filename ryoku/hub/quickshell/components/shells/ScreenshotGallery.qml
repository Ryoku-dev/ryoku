import QtQuick
import QtQuick.Controls as C
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    objectName: "hub-screenshot-gallery"
    property var screenshots: []
    property string title: ""
    property string cover: ""
    property bool showCover: true
    readonly property var images: root.screenshots.length > 0 ? root.screenshots : root.cover ? [root.cover] : []
    property int currentIndex: 0
    property bool actualPixels: false
    readonly property bool modalOpen: viewer.opened
    readonly property bool modalImageReady: viewer.opened && fullImage.status === Image.Ready
    spacing: LithicTokens.space.s2
    onImagesChanged: { root.currentIndex = 0; viewer.close(); }

    function show(index) {
        if (index < 0 || index >= root.images.length) return;
        root.actualPixels = false;
        root.currentIndex = index;
        viewer.open();
    }
    function step(delta) {
        root.actualPixels = false;
        root.currentIndex = (root.currentIndex + delta + root.images.length) % root.images.length;
    }

    C.AbstractButton {
        width: parent.width
        height: root.showCover ? Math.min(width * 9 / 16, 420) : 0
        visible: root.showCover
        enabled: root.images.length > 0
        Accessible.name: I18n.tr("View screenshots of %1").arg(root.title)
        background: CutRect { fill: Lithic.field; strokeColor: Lithic.vein; strokeWidth: LithicTokens.size.hairline; cut: LithicTokens.cut.small }
        contentItem: Image {
            source: root.images[root.currentIndex] || ""
            fillMode: Image.PreserveAspectFit
            asynchronous: true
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
        width: parent.width
        spacing: LithicTokens.space.s2
        Repeater {
            model: root.images
            C.AbstractButton {
                required property string modelData
                required property int index
                width: 112
                height: 63
                Accessible.name: I18n.tr("View screenshot %1 of %2").arg(index + 1).arg(root.images.length)
                background: CutRect { fill: Lithic.field; strokeColor: Lithic.vein; strokeWidth: LithicTokens.size.hairline; cut: LithicTokens.cut.small }
                contentItem: Image { source: modelData; asynchronous: true; fillMode: Image.PreserveAspectFit }
                onClicked: root.show(index)
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                focusPolicy: Qt.StrongFocus
                FocusRing { anchors.fill: parent; keyboardFocusVisible: parent.visualFocus }
            }
        }
    }

    Dialog {
        id: viewer
        objectName: "hub-screenshot-viewer"
        parent: C.Overlay.overlay
        title: I18n.tr("%1 · %2 / %3").arg(root.title).arg(root.currentIndex + 1).arg(root.images.length)
        dialogWidth: 1200
        actions: [{text: I18n.tr("Close"), kind: "line"}]
        onActionTriggered: viewer.close()
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            Shortcut { sequence: "Left"; enabled: viewer.opened && root.images.length > 1; onActivated: root.step(-1) }
            Shortcut { sequence: "Right"; enabled: viewer.opened && root.images.length > 1; onActivated: root.step(1) }
            Flickable {
                id: viewport
                width: parent.width
                height: Math.max(100, Math.min(width * 9 / 16, viewer.parent ? viewer.parent.height * 0.65 : 600))
                clip: true
                contentWidth: Math.max(width, fullImage.width)
                contentHeight: Math.max(height, fullImage.height)
                boundsBehavior: Flickable.StopAtBounds
                Image {
                    id: fullImage
                    objectName: "hub-screenshot-image"
                    width: root.actualPixels ? sourceSize.width : viewport.width
                    height: root.actualPixels ? sourceSize.height : viewport.height
                    x: (viewport.contentWidth - width) / 2
                    y: (viewport.contentHeight - height) / 2
                    source: viewer.visible ? root.images[root.currentIndex] || "" : ""
                    fillMode: Image.PreserveAspectFit
                    asynchronous: true
                    Accessible.role: Accessible.Graphic
                    Accessible.name: viewer.title
                }
                Label {
                    anchors.centerIn: parent
                    visible: fullImage.status === Image.Loading || fullImage.status === Image.Error
                    text: fullImage.status === Image.Error ? I18n.tr("This screenshot could not be loaded.") : I18n.tr("Loading screenshot…")
                    inkRole: "fg2"
                }
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2
                Plaque { visible: root.images.length > 1; text: I18n.tr("Previous"); kind: "line"; onClicked: root.step(-1) }
                Plaque { visible: root.images.length > 1; text: I18n.tr("Next"); kind: "line"; onClicked: root.step(1) }
                Plaque { text: I18n.tr("Fit"); kind: root.actualPixels ? "line" : "tonal"; onClicked: root.actualPixels = false }
                Plaque { text: "100%"; kind: root.actualPixels ? "tonal" : "line"; onClicked: root.actualPixels = true }
            }
        }
    }
}
