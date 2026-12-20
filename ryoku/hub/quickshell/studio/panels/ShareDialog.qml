pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components/about"
import "../editor" as Editor

// the open design on its way out: as a moving GIF or a still for any chat, no review asked, or
// on to the review that puts it on friends' machines
Dialog {
    id: root
    property var project: null
    property var library: null
    property var host: null
    readonly property bool linked: root.free && hosting.linked
    readonly property bool free: !!(root.project && root.project.data && root.project.data.card.sticker && root.project.data.card.sticker.enabled)
    signal reviewRequested()
    signal projectRequested()

    title: I18n.tr("Share your card")
    dialogWidth: 560
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]
    onAboutToShow: {
        hosting.linked = false;
        share.message = "";
        share.error = "";
    }

    component Way: SettingRow {
        id: way
        property bool still: false
        property bool sticker: false
        readonly property bool mine: share.job !== "" && share.still === way.still && share.stickerOnly === way.sticker
        width: parent ? parent.width : 0
        Row {
            spacing: LithicTokens.space.s2
            Plaque {
                small: true
                kind: way.still || root.free ? "line" : "gold"
                glyph: "content_copy"
                text: I18n.tr("Copy")
                accessibleName: I18n.tr("Copy: %1").replace("%1", way.title)
                busy: way.mine && share.job === "copy"
                enabled: share.job === ""
                onClicked: share.take("copy", way.still, way.sticker, root.linked && !way.sticker)
            }
            Plaque {
                small: true
                kind: "line"
                glyph: "download"
                text: I18n.tr("Save")
                accessibleName: I18n.tr("Save: %1").replace("%1", way.title)
                busy: way.mine && share.job === "save"
                enabled: share.job === ""
                onClicked: share.take("save", way.still, way.sticker, root.linked && !way.sticker)
            }
        }
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s4

        Flow {
            visible: root.free
            width: parent.width
            spacing: LithicTokens.space.s2
            Plaque {
                text: I18n.tr("Copy playable file")
                glyph: "attach_file"
                kind: "gold"
                enabled: !share.job
                busy: share.job === "copyFile"
                onClicked: share.take("copyFile", true)
            }
            Plaque {
                text: I18n.tr("Save playable card")
                glyph: "download"
                kind: "line"
                busy: share.job === "portable"
                enabled: !share.job
                onClicked: share.take("portable", true, false)
            }
            Plaque {
                visible: !root.linked
                text: I18n.tr("Include front code")
                glyph: "qr_code"
                kind: share.frontCode ? "on" : "quiet"
                enabled: !share.job
                onClicked: share.frontCode = !share.frontCode
            }
        }
        Slab {
            width: parent.width
            Column {
                width: parent.width
                LinkImagesRow {
                    id: hosting
                    visible: root.free
                    enabled: !share.job
                    onLinkedChanged: if (linked) share.frontCode = false
                }
                Way {
                    first: !root.free
                    title: root.linked ? I18n.tr("Linked GIF") : I18n.tr("Animated GIF")
                    detail: root.linked ? I18n.tr("Moves in chat. Paste a frame with the whole sticker into Binder to play.")
                        : I18n.tr("Moves in chat and opens as a still in Binder.")
                }
                Way {
                    still: true
                    title: root.linked ? I18n.tr("Linked PNG") : root.free ? I18n.tr("Interactive PNG") : I18n.tr("Still PNG")
                    detail: root.linked ? I18n.tr("The original plays offline. Binder can recover the scene from the front sticker if chat resizes it.")
                        : root.free ? I18n.tr("Includes your profile and specs in the pixels. Paste the original PNG into a binder to play. Resizing can remove the data.") : I18n.tr("A picture, for chats that refuse GIFs")
                }
                Way {
                    visible: root.free
                    sticker: true
                    still: true
                    title: I18n.tr("System sticker")
                    detail: I18n.tr("Includes your card identity and specs. Paste upright on one design. Keep the whole sticker intact.")
                }
            }
        }
        Label {
            width: parent.width
            visible: text !== ""
            text: share.error !== "" ? share.error : share.job !== "" ? (share.still ? I18n.tr("Drawing the card") : I18n.tr("Drawing the moving card, a few seconds")) : share.message
            typeRole: "detail"
            ink: share.error !== "" ? Lithic.jasper : Lithic.fg2
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Slab {
            width: parent.width
            Column {
                width: parent.width
                SettingRow {
                    width: parent.width
                    first: true
                    title: I18n.tr("Editable project")
                    detail: I18n.tr("Includes layers and source pictures. Send this only to someone you want to edit a copy.")
                    Plaque {
                        small: true
                        kind: "line"
                        glyph: "save"
                        text: I18n.tr("Save project")
                        enabled: !share.job
                        onClicked: {
                            root.close();
                            root.projectRequested();
                        }
                    }
                }
                SettingRow {
                    width: parent.width
                    title: I18n.tr("Submit for review")
                    detail: root.free ? I18n.tr("Review uses the classic layout. Share a picture to keep the free canvas. Friends need a sticker-aware Ryoku version.") : I18n.tr("A person looks at it first. Once approved it shows on your card in friends' binders.")
                    Plaque {
                        small: true
                        kind: "line"
                        glyph: "publish"
                        text: I18n.tr("Get it ready")
                        enabled: share.job === ""
                        onClicked: {
                            root.close();
                            root.reviewRequested();
                        }
                    }
                }
            }
        }

        // the design drawn a second time, so the frames it steps through never move the canvas
        Item {
            width: 1
            height: 1
            clip: true
            Loader {
                id: drawn
                active: root.visible || share.job !== ""
                sourceComponent: Editor.LiveDesign {
                    project: root.project
                    library: root.library
                }
            }
            CardShare {
                id: share
                hub: root.host
                host: drawn.item
            }
        }
    }
}
