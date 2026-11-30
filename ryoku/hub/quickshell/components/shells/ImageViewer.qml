import QtQuick
import QtQuick.Controls as C
import Lithic
import Ryoku.Ui.Singletons

// one picture of a set, large, inside the dialog that shows it: the wheel zooms where the
// pointer is (from fitted to 400%), a drag pans a zoomed picture, a double click goes between
// fitted and actual size, a pinch zooms; the arrows, Left and Right and the strip move through
// the set. It never opens a window of its own
Item {
    id: root
    objectName: "hub-image-viewer"

    property var images: []
    property int currentIndex: 0
    property string title: ""
    // keys reach it only while it shows
    property bool active: false
    // the control at the head: Back to the details, or Close when the dialog is only this viewer
    property string backText: I18n.tr("Back")
    property string backGlyph: "arrow_back"
    signal backRequested()

    readonly property bool imageReady: picture.status === Image.Ready
    readonly property real natWidth: picture.implicitWidth
    readonly property real natHeight: picture.implicitHeight
    // fitted shrinks a large picture into the stage and shows a small one at its actual size
    readonly property real fitScale: natWidth > 0 && natHeight > 0 && stage.width > 0 && stage.height > 0
        ? Math.min(1, stage.width / natWidth, stage.height / natHeight) : 1
    readonly property real maxScale: 4
    readonly property int zoomPercent: Math.round(root.goalZoom * 100)
    readonly property bool canPan: natWidth * goalZoom > stage.width + 0.5 || natHeight * goalZoom > stage.height + 0.5

    // where the picture is going; the shown values ease after them
    property real goalZoom: 1
    property real goalX: 0
    property real goalY: 0
    property bool fitted: true
    property bool easing: true

    function show(index) {
        if (index < 0 || index >= root.images.length)
            return;
        root.currentIndex = index;
        root.fit(false);
    }
    function step(delta) {
        if (root.images.length < 2)
            return;
        root.show((root.currentIndex + delta + root.images.length) % root.images.length);
    }

    function place(zoom, x, y, ease) {
        var w = root.natWidth * zoom, h = root.natHeight * zoom;
        root.easing = ease;
        root.goalZoom = zoom;
        root.goalX = w <= stage.width ? (stage.width - w) / 2 : Math.min(0, Math.max(stage.width - w, x));
        root.goalY = h <= stage.height ? (stage.height - h) / 2 : Math.min(0, Math.max(stage.height - h, y));
    }
    function fit(ease) {
        root.fitted = true;
        root.place(root.fitScale, 0, 0, ease);
    }
    // zoom keeping the point (px, py) of the stage under the pointer
    function zoomAt(zoom, px, py, ease) {
        var z = Math.max(root.fitScale, Math.min(root.maxScale, zoom));
        var k = root.goalZoom > 0 ? z / root.goalZoom : 1;
        root.fitted = Math.abs(z - root.fitScale) < 0.0005;
        root.place(z, px - (px - root.goalX) * k, py - (py - root.goalY) * k, ease);
    }
    function toggleActual(px, py) {
        if (root.fitted)
            root.zoomAt(root.fitScale < 1 ? 1 : root.fitScale * 2, px, py, true);
        else
            root.fit(true);
    }

    // a picture that finishes loading, or a stage that changes size, refits while fitted
    onFitScaleChanged: if (root.fitted) root.fit(false)
    onNatWidthChanged: if (root.fitted) root.fit(false)
    onNatHeightChanged: if (root.fitted) root.fit(false)
    onImagesChanged: root.show(Math.min(root.currentIndex, Math.max(0, root.images.length - 1)))

    Shortcut { sequence: "Left"; enabled: root.active && root.images.length > 1; onActivated: root.step(-1) }
    Shortcut { sequence: "Right"; enabled: root.active && root.images.length > 1; onActivated: root.step(1) }

    Item {
        id: head
        width: parent.width
        height: Math.max(back.height, fitPlaque.height)

        IconPlaque {
            id: back
            kind: "quiet"
            glyph: root.backGlyph
            accessibleName: root.backText
            anchors.verticalCenter: parent.verticalCenter
            onClicked: root.backRequested()
        }
        Label {
            anchors.left: back.right
            anchors.leftMargin: LithicTokens.space.s2
            anchors.right: tools.left
            anchors.rightMargin: LithicTokens.space.s3
            anchors.verticalCenter: parent.verticalCenter
            text: root.images.length > 1
                ? I18n.tr("%1 · %2 / %3").arg(root.title).arg(root.currentIndex + 1).arg(root.images.length)
                : root.title
            typeRole: "sentence"
            inkRole: "fg"
            elide: Text.ElideRight
        }
        Row {
            id: tools
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            spacing: LithicTokens.space.s3

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: root.zoomPercent + "%"
                typeRole: "caption"
                inkRole: "fg2"
                Accessible.name: I18n.tr("Zoom %1%").arg(root.zoomPercent)
            }
            Plaque {
                id: fitPlaque
                anchors.verticalCenter: parent.verticalCenter
                kind: "line"
                small: true
                glyph: "fit_screen"
                text: I18n.tr("Fit")
                enabled: !root.fitted
                onClicked: root.fit(true)
            }
        }
    }

    CutRect {
        id: frame
        anchors.top: head.bottom
        anchors.topMargin: LithicTokens.space.s3
        anchors.bottom: strip.visible ? strip.top : parent.bottom
        anchors.bottomMargin: strip.visible ? LithicTokens.space.s3 : 0
        width: parent.width
        fill: Lithic.field
        strokeColor: Lithic.vein
        strokeWidth: LithicTokens.size.hairline
        cut: LithicTokens.cut.small

        Item {
            id: stage
            anchors.fill: parent
            anchors.margins: LithicTokens.size.hairline
            clip: true
            // a zoomed picture keeps its place, clamped to the new edges
            onWidthChanged: if (!root.fitted) root.place(root.goalZoom, root.goalX, root.goalY, false)
            onHeightChanged: if (!root.fitted) root.place(root.goalZoom, root.goalX, root.goalY, false)

            Image {
                id: picture
                objectName: "hub-image-viewer-picture"
                property real shownZoom: root.goalZoom
                property real shownX: root.goalX
                property real shownY: root.goalY
                ChiselNumberBehavior on shownZoom { enabled: root.easing }
                ChiselNumberBehavior on shownX { enabled: root.easing }
                ChiselNumberBehavior on shownY { enabled: root.easing }
                x: shownX
                y: shownY
                width: root.natWidth * shownZoom
                height: root.natHeight * shownZoom
                source: root.visible ? root.images[root.currentIndex] || "" : ""
                fillMode: Image.Stretch
                asynchronous: true
                smooth: true
                opacity: picture.status === Image.Ready ? 1 : 0
                ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
                Accessible.role: Accessible.Graphic
                Accessible.name: root.title
            }

            Label {
                anchors.centerIn: parent
                visible: picture.status === Image.Loading || picture.status === Image.Error
                text: picture.status === Image.Error ? I18n.tr("This screenshot could not be loaded.") : I18n.tr("Loading screenshot…")
                inkRole: "fg2"
            }

            MouseArea {
                id: pointer
                anchors.fill: parent
                acceptedButtons: Qt.LeftButton
                hoverEnabled: false
                cursorShape: root.canPan ? (pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor) : Qt.ArrowCursor
                property real lastX: 0
                property real lastY: 0
                onPressed: mouse => {
                    pointer.lastX = mouse.x;
                    pointer.lastY = mouse.y;
                }
                onPositionChanged: mouse => {
                    if (!root.canPan)
                        return;
                    root.place(root.goalZoom, root.goalX + mouse.x - pointer.lastX, root.goalY + mouse.y - pointer.lastY, false);
                    pointer.lastX = mouse.x;
                    pointer.lastY = mouse.y;
                }
                onReleased: root.easing = true
                onDoubleClicked: mouse => root.toggleActual(mouse.x, mouse.y)
                onWheel: wheel => {
                    var notches = wheel.angleDelta.y !== 0 ? wheel.angleDelta.y / 120 : wheel.pixelDelta.y / 120;
                    if (notches !== 0)
                        root.zoomAt(root.goalZoom * Math.pow(1.2, notches), wheel.x, wheel.y, true);
                    wheel.accepted = true;
                }
            }

            PinchHandler {
                target: null
                property real startZoom: 1
                onActiveChanged: {
                    if (active)
                        startZoom = root.goalZoom;
                    else
                        root.easing = true;
                }
                onActiveScaleChanged: if (active) root.zoomAt(startZoom * activeScale, centroid.position.x, centroid.position.y, false)
            }
        }
    }

    Item {
        id: strip
        visible: root.images.length > 1
        anchors.bottom: parent.bottom
        width: parent.width
        height: visible ? Math.max(prev.height, 54) : 0

        IconPlaque {
            id: prev
            kind: "line"
            glyph: "chevron_left"
            accessibleName: I18n.tr("Previous")
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            onClicked: root.step(-1)
        }
        ListView {
            id: thumbs
            anchors.left: prev.right
            anchors.leftMargin: LithicTokens.space.s2
            anchors.right: next.left
            anchors.rightMargin: LithicTokens.space.s2
            height: parent.height
            orientation: ListView.Horizontal
            spacing: LithicTokens.space.s2
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: root.images
            currentIndex: root.currentIndex
            highlightFollowsCurrentItem: false
            keyNavigationEnabled: false
            onCurrentIndexChanged: thumbs.positionViewAtIndex(thumbs.currentIndex, ListView.Contain)
            delegate: C.AbstractButton {
                id: thumb
                required property string modelData
                required property int index
                readonly property bool current: thumb.index === root.currentIndex
                width: 96
                height: thumbs.height
                // Qt still draws a CutRect wholly outside a clip, so a thumbnail scrolled out of the
                // strip is hidden; one partly in view is clipped as usual
                visible: thumb.x + thumb.width > thumbs.contentX && thumb.x < thumbs.contentX + thumbs.width
                activeFocusOnTab: true
                Accessible.name: I18n.tr("View screenshot %1 of %2").arg(thumb.index + 1).arg(root.images.length)
                background: CutRect {
                    fill: thumb.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                    strokeColor: thumb.current ? Lithic.sel : Lithic.vein
                    strokeWidth: thumb.current ? LithicTokens.size.focusRingWidth : LithicTokens.size.hairline
                    cut: LithicTokens.cut.small
                    ChiselColorBehavior on strokeColor { duration: LithicTokens.motion.select }
                }
                contentItem: Image {
                    source: thumb.modelData
                    asynchronous: true
                    fillMode: Image.PreserveAspectFit
                    sourceSize.height: 108
                    opacity: thumb.current ? 1 : 0.72
                    ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
                }
                padding: LithicTokens.space.s1
                onClicked: root.show(thumb.index)
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                FocusRing { anchors.fill: parent; keyboardFocusVisible: thumb.visualFocus }
            }
        }
        IconPlaque {
            id: next
            kind: "line"
            glyph: "chevron_right"
            accessibleName: I18n.tr("Next")
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            onClicked: root.step(1)
        }
    }
}
