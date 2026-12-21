pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components/about"
import "../editor" as Editor

// the open design on its way out: as a moving GIF or a still for any chat, no review asked, or
// on to the review that puts it on friends' machines
Dialog {
    id: root
    property var project: null
    property var library: null
    property var host: null
    readonly property bool free: !!root.project?.video || !!root.project?.data?.card?.sticker?.enabled
    signal reviewRequested()
    signal projectRequested()
    signal musicRequested()
    signal videoRequested()
    property int clipMs: 0

    title: I18n.tr("Share your card")
    dialogWidth: 560
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]
    onAboutToShow: {
        formats.advanced = false;
        scroll.contentY = 0;
        share.message = "";
        share.error = "";
        root.clipMs = 0;
        const id = root.project?.projectId;
        if (id && !root.project?.video)
            Changes.run(["ryoku-hub", "studio", "music", "get", id], (ok, out) => {
                if (ok && root.visible && root.project?.projectId === id) {
                    try { root.clipMs = JSON.parse(out).durationMs || 0; } catch (e) {}
                }
            });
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
                    video: !!root.project?.video
                    exporter: share
                    projectTools: true
                    onAdvancedChanged: if (!advanced) scroll.contentY = 0
                }
                SettingRow {
                    width: parent.width
                    stacked: width > 0 && width < 400
                    title: formats.video ? I18n.tr("Video · %1 s").arg((root.project.video.durationMs / 1000).toFixed(1)) : I18n.tr("Video")
                    detail: formats.video ? I18n.tr("%1 × %2 · %3 MiB · %4").arg(root.project.video.width).arg(root.project.video.height)
                        .arg((root.project.video.bytes / 1048576).toFixed(2)).arg(root.project.video.audio ? I18n.tr("With sound") : I18n.tr("Silent video"))
                        : I18n.tr("Choose a clip up to 60 seconds and pick its thumbnail.")
                    Plaque {
                        small: true
                        kind: "line"
                        glyph: "movie"
                        text: formats.video ? I18n.tr("Edit video") : I18n.tr("Add video")
                        enabled: !share.job
                        onClicked: {
                            root.close();
                            root.videoRequested();
                        }
                    }
                }
                SettingRow {
                    visible: !formats.video
                    width: parent.width
                    stacked: width > 0 && width < 400
                    title: root.clipMs ? I18n.tr("Music · %1 s").arg((root.clipMs / 1000).toFixed(1)) : I18n.tr("Music")
                    detail: !root.free ? I18n.tr("Switch to Free canvas to share audio.")
                        : root.clipMs ? I18n.tr("Signed PNGs and GIFs include this clip for playback in Binder.")
                        : I18n.tr("Add a 5–60 second clip for friends to play in Binder.")
                    Plaque {
                        small: true
                        kind: "line"
                        glyph: "music_note"
                        text: root.clipMs ? I18n.tr("Listen or edit") : I18n.tr("Add music")
                        enabled: !share.job
                        onClicked: {
                            root.close();
                            root.musicRequested();
                        }
                    }
                }
                Slab {
                    visible: formats.advanced && !formats.video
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
