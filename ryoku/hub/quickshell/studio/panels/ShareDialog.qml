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
    signal reviewRequested()

    title: I18n.tr("Share your card")
    dialogWidth: 560
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]
    onAboutToShow: {
        share.message = "";
        share.error = "";
    }

    component Way: SettingRow {
        id: way
        property bool still: false
        readonly property bool mine: share.job !== "" && share.still === way.still
        width: parent ? parent.width : 0
        Row {
            spacing: LithicTokens.space.s2
            Plaque {
                small: true
                kind: way.still ? "line" : "gold"
                glyph: "content_copy"
                text: I18n.tr("Copy")
                accessibleName: I18n.tr("Copy: %1").replace("%1", way.title)
                busy: way.mine && share.job === "copy"
                enabled: share.job === ""
                onClicked: share.take("copy", way.still)
            }
            Plaque {
                small: true
                kind: "line"
                glyph: "download"
                text: I18n.tr("Save")
                accessibleName: I18n.tr("Save: %1").replace("%1", way.title)
                busy: way.mine && share.job === "save"
                enabled: share.job === ""
                onClicked: share.take("save", way.still)
            }
        }
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s4

        Slab {
            width: parent.width
            Column {
                width: parent.width
                Way {
                    first: true
                    title: I18n.tr("Moving card")
                    detail: I18n.tr("A GIF for any chat, your own QML included. In a friend's binder the card stands still.")
                }
                Way {
                    still: true
                    title: I18n.tr("Still card")
                    detail: I18n.tr("A picture, for chats that refuse GIFs")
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
            SettingRow {
                width: parent.width
                first: true
                title: I18n.tr("Send the design itself")
                detail: I18n.tr("A person looks at it first. Once approved it shows on your card in friends' binders.")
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
