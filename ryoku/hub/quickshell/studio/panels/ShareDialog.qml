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
    readonly property bool free: !!(root.project && root.project.data && root.project.data.card.sticker && root.project.data.card.sticker.enabled)
    signal reviewRequested()
    signal projectRequested()

    title: I18n.tr("Share your card")
    dialogWidth: 560
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]
    onAboutToShow: {
        formats.advanced = false;
        scroll.contentY = 0;
        share.message = "";
        share.error = "";
    }

    Item {
        width: parent.width
        implicitHeight: Math.min(scroll.contentHeight, Math.max(180, (root.parent ? root.parent.height : 800)
            - root.topPadding - root.bottomPadding - 2 * Lithic.style.size.dialogMargin - 140))

        Flickable {
            id: scroll
            anchors.fill: parent
            contentHeight: options.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            clip: true

            Column {
                id: options
                width: scroll.width - LithicTokens.space.s4
                spacing: LithicTokens.space.s3
                ShareImages {
                    id: formats
                    width: parent.width
                    free: root.free
                    exporter: share
                    projectTools: true
                    onAdvancedChanged: if (!advanced) scroll.contentY = 0
                }
                Slab {
                    visible: formats.advanced
                    width: parent.width
                    Column {
                        width: parent.width
                        SettingRow {
                            stacked: width < 400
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
                            stacked: width < 400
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
            }
        }
        ScrollRail {
            flickable: scroll
            anchors.top: scroll.top
            anchors.bottom: scroll.bottom
            anchors.right: scroll.right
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
                forceMoving: true
                hub: root.host
                host: drawn.item
            }
        }
    }
}
