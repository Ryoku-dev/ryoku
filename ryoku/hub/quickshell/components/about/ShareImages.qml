pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// Both the current card and the open design use the same local share actions.
// Upload consent belongs to a single button press, never to a saved preference.
Column {
    id: root
    required property CardShare exporter
    required property bool free
    property bool video: !!Badge.video && !Badge.preview
    property bool projectTools: false
    property bool advanced: false
    onVisibleChanged: if (!visible) advanced = false
    spacing: LithicTokens.space.s3

    function send(job, still, sticker, linked) {
        if (!linked) {
            root.exporter.take(job, still, sticker);
            return;
        }
        root.exporter.hub.confirm({
            title: I18n.tr("Host this card on Ryoku?"),
            text: I18n.tr("Ryoku will host this card, including your profile and machine specs, for 30 days. Anyone with the image can play it in Binder. Uploads require a team badge or an Ember subscription."),
            actionText: job === "copy" ? I18n.tr("Upload and copy") : I18n.tr("Upload and save"),
            destructive: false
        }, () => root.exporter.take(job, still, false, true));
    }

    component Way: SettingRow {
        id: way
        property bool still: false
        property bool sticker: false
        property bool linked: false
        readonly property bool mine: root.exporter.still === way.still && root.exporter.stickerOnly === way.sticker
            && root.exporter.linked === way.linked
        width: way.parent ? way.parent.width : 0
        Grid {
            columns: way.width < 400 ? 1 : 2
            spacing: LithicTokens.space.s2
            Plaque {
                small: true
                kind: way.linked || way.sticker ? "line" : "gold"
                glyph: "content_copy"
                text: I18n.tr("Copy")
                accessibleName: I18n.tr("Copy: %1").replace("%1", way.title)
                busy: way.mine && root.exporter.job === "copy"
                enabled: !root.exporter.job
                onClicked: root.send("copy", way.still, way.sticker, way.linked)
            }
            Plaque {
                small: true
                kind: "line"
                glyph: "download"
                text: I18n.tr("Save")
                accessibleName: I18n.tr("Save: %1").replace("%1", way.title)
                busy: way.mine && root.exporter.job === "save"
                enabled: !root.exporter.job
                onClicked: root.send("save", way.still, way.sticker, way.linked)
            }
        }
    }

    Slab {
        width: parent.width
        Column {
            width: parent.width
            Way {
                first: true
                still: true
                title: I18n.tr("Share PNG")
                detail: root.video ? I18n.tr("Thumbnail in chat · Play video in Binder") : I18n.tr("Still picture in chat")
            }
            Way {
                visible: !root.video
                title: I18n.tr("Share GIF")
                detail: I18n.tr("Animated loop in chat")
            }
        }
    }
    Label {
        width: parent.width
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        text: root.video
            ? I18n.tr("Send the original PNG as a file. It includes your video, its sound, your profile and machine specs. A screenshot or a compressed preview loses playback.")
            : root.free
            ? I18n.tr("Send the original as an attachment. Both files include your profile, machine specs and any music clip. Binder verifies the signature, keeps your creator credit and lets friends tap to listen.")
            : I18n.tr("Both include your profile and machine specs. Friends can paste the picture into Binder to collect your classic card.")
    }
    Label {
        width: parent.width
        visible: text !== ""
        text: root.exporter.error || (root.exporter.job ? (root.exporter.still ? I18n.tr("Drawing the card") : I18n.tr("Drawing the moving card, a few seconds")) : root.exporter.message)
        typeRole: "detail"
        ink: root.exporter.error ? Lithic.jasper : Lithic.fg2
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        visible: !!root.exporter.error && !root.exporter.linked
        kind: "quiet"
        small: true
        glyph: "refresh"
        text: I18n.tr("Retry")
        onClicked: root.exporter.retry()
    }
    Plaque {
        visible: !root.video && (root.free || root.projectTools)
        small: true
        kind: "quiet"
        glyph: root.advanced ? "expand_less" : "expand_more"
        text: I18n.tr("Advanced")
        onClicked: root.advanced = !root.advanced
    }
    Slab {
        visible: !root.video && root.advanced && root.free
        width: parent.width
        Column {
            width: parent.width
            Way {
                first: true
                linked: true
                still: true
                title: I18n.tr("Hosted PNG")
                detail: I18n.tr("Let Binder retrieve custom artwork from a pasted sticker for 30 days.")
            }
            Way {
                linked: true
                title: I18n.tr("Hosted GIF")
                detail: I18n.tr("The same hosted playback with a loop in chat.")
            }
            Way {
                sticker: true
                still: true
                title: I18n.tr("Legacy sticker")
                detail: I18n.tr("Carries identity and specs only. Use Share PNG or Share GIF above for playback.")
            }
        }
    }
    Flow {
        visible: !root.video && root.advanced && root.free
        width: parent.width
        spacing: LithicTokens.space.s2
        Plaque {
            small: true
            text: I18n.tr("Copy .ryokucard")
            glyph: "attach_file"
            kind: "line"
            enabled: !root.exporter.job
            busy: root.exporter.job === "copyFile"
            onClicked: root.exporter.take("copyFile", true)
        }
        Plaque {
            small: true
            text: I18n.tr("Save .ryokucard")
            glyph: "download"
            kind: "line"
            enabled: !root.exporter.job
            busy: root.exporter.job === "portable"
            onClicked: root.exporter.take("portable", true)
        }
    }
}
