pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// A video occupies the canvas. Leave the editable layers intact underneath.
Item {
    id: root
    required property var project
    property Item overlayParent: null
    signal editRequested()
    readonly property var video: root.project.video
    readonly property bool free: !!root.project.data?.card.sticker?.enabled

    Flickable {
        id: scroll
        anchors.fill: parent
        clip: true
        contentHeight: body.implicitHeight
        boundsBehavior: Flickable.StopAtBounds

        Column {
            id: body
            width: scroll.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s3
            Label {
                typeRole: "title"
                text: I18n.tr("Video card")
            }
            Label {
                width: parent.width
                text: root.video ? I18n.tr("%1 s · %2 MiB · %3").arg((root.video.durationMs / 1000).toFixed(1))
                    .arg((root.video.bytes / 1048576).toFixed(2)).arg(root.video.audio ? I18n.tr("With sound") : I18n.tr("Silent video")) : ""
                typeRole: "detail"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Plaque {
                small: true
                glyph: "movie"
                text: I18n.tr("Preview or edit video")
                onClicked: root.editRequested()
            }
            Label {
                width: parent.width
                text: I18n.tr("Your thumbnail appears in chat. Send the original PNG so friends can play the clip in Binder.")
                typeRole: "detail"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                visible: !root.free
                text: I18n.tr("Classic designs use an Orbit sticker on the back of a video. Switching to Free canvas lets you edit the sticker and keeps that layout when you remove the video.")
                typeRole: "detail"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Plaque {
                visible: !root.free
                small: true
                kind: "line"
                text: I18n.tr("Switch to Free canvas")
                onClicked: root.project.setCard({ sticker: { enabled: true, finish: "orbit", back: true, x: 1, y: 1 } }, "")
            }
            StickerControls {
                width: parent.width
                visible: root.free
                project: root.project
                overlayParent: root.overlayParent
                swatches: root.project.data ? [
                    { label: I18n.tr("Accent"), color: root.project.data.card.palette.accent },
                    { label: I18n.tr("Border"), color: root.project.data.card.palette.rim }
                ] : []
            }
        }
    }
    ScrollRail {
        flickable: scroll
        anchors.top: scroll.top
        anchors.bottom: scroll.bottom
        anchors.right: scroll.right
    }
}
