pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// Never hand a sticker, a remote URL or a sender's stream to Qt Multimedia. The
// helper verifies the selected revision and prepares the recipient's local copy.
Plaque {
    id: root
    required property bool activeView
    property bool owner: false
    property var entry: null
    property string cacheRoot: ""
    property bool compact: false
    readonly property var card: root.activeView ? (root.owner ? Badge.live : root.entry) : null
    readonly property string revision: (root.owner ? Badge.video?.revision : root.card?.videoRev) || ""
    readonly property bool available: typeof root.card?.id === "string" && (root.owner
        ? /^[0-9a-f]{12}$/.test(root.card.id) && /^[0-9a-f]{24}$/.test(root.revision)
        : root.card.sceneOriginal === true && /^[0-9a-f]{16}$/.test(root.card.id) && /^[0-9a-f]{12}$/.test(root.revision))
    readonly property bool focused: !!root.Window.window && root.Window.window.active && root.Window.window.visible
    readonly property bool software: root.GraphicsInfo.api === GraphicsInfo.Software

    visible: root.available
    part: root.compact ? "iconButton" : "button"
    small: true
    width: root.compact ? implicitHeight : implicitWidth
    leftPadding: root.compact ? 0 : sideInset
    rightPadding: leftPadding
    glyph: "play_arrow"
    accessibleName: I18n.tr("Play video")
    text: root.compact ? "" : accessibleName
    onClicked: {
        if (root.visible && root.focused && !viewer.active)
            viewer.active = true;
    }

    onCardChanged: viewer.item?.close()
    onRevisionChanged: viewer.item?.close()
    onVisibleChanged: if (!visible) viewer.item?.close()
    onFocusedChanged: if (!focused) viewer.item?.close()

    Loader {
        id: viewer
        active: false
        onLoaded: item.open()
        sourceComponent: Dialog {
            id: dialog
            objectName: "cardVideoDialog"
            parent: root.Window.contentItem
            opener: root
            compact: true
            readonly property real maxVideoHeight: Math.max(0, Math.min(900,
                (parent?.height || 0) - 2 * Lithic.style.size.dialogMargin
                - topPadding - bottomPadding - controls.height - LithicTokens.space.s2))
            readonly property real aspect: player.item?.sourceRect.height > 0
                ? player.item.sourceRect.width / player.item.sourceRect.height : 16 / 9
            dialogWidth: ready ? Math.min(1152, Math.max(400, leftPadding + rightPadding + maxVideoHeight * aspect)) : 460
            y: parent ? (parent.height - height) / 2 : 0
            property int request: 0
            property bool unavailable: false
            readonly property bool failed: root.software || unavailable || player.status === Loader.Error || !!player.item?.failed
            readonly property bool ready: !failed && !!player.item?.ready
            readonly property bool waiting: !failed && !ready

            onAboutToShow: prepare()
            onAboutToHide: {
                request++;
                player.item?.stop();
            }
            onClosed: viewer.active = false

            function prepare() {
                if (!root.available || !root.focused || root.software)
                    return;
                player.active = false;
                unavailable = false;
                const ticket = ++request;
                const id = root.card.id;
                const revision = root.revision;
                const base = root.owner ? root.card.dir : root.cacheRoot;
                const path = base + (root.owner ? "/video/video.mp4" : "/ryoku/team/card-video-" + id + "-" + revision + ".mp4");
                const command = root.owner ? ["ryoku-hub", "studio", "video", "get", id]
                    : ["ryoku-hub", "cards", "video", id, revision];
                Changes.run(command, (ok, out) => {
                    if (!dialog || dialog.request !== ticket)
                        return;
                    let media;
                    try { if (ok) media = JSON.parse(out); } catch (_) {}
                    if (media?.source !== path || !base || !path.startsWith("/") || /\/(\.\.?)?\//.test(path)
                            || (root.owner && media.revision !== revision)) {
                        dialog.unavailable = true;
                        return;
                    }
                    player.active = true;
                    if (player.item)
                        player.item.start("file://" + path.split("/").map(encodeURIComponent).join("/"));
                }, { timeout: 180000 });
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s2
                Item {
                    width: parent.width
                    visible: dialog.ready
                    height: Math.min(dialog.maxVideoHeight, width / dialog.aspect)
                    CutRect {
                        anchors.fill: parent
                        part: "card"
                        fill: Lithic.ground
                    }
                    Loader {
                        id: player
                        objectName: "cardVideoPlayer"
                        anchors.fill: parent
                        source: Qt.resolvedUrl("CardVideoPlayer.qml")
                        active: false
                    }
                }
                Row {
                    id: controls
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    IconPlaque {
                        id: play
                        objectName: "cardVideoPlay"
                        anchors.verticalCenter: parent.verticalCenter
                        busy: dialog.waiting
                        enabled: !busy && !root.software && player.status !== Loader.Error
                        glyph: dialog.failed || player.item?.ended ? "replay" : player.item?.playing ? "pause" : "play_arrow"
                        accessibleName: dialog.failed ? I18n.tr("Retry video") : player.item?.ended ? I18n.tr("Replay video")
                            : player.item?.playing ? I18n.tr("Pause video") : I18n.tr("Play video")
                        onClicked: dialog.failed ? dialog.prepare() : player.item.toggle()
                    }
                    Label {
                        visible: !dialog.ready
                        anchors.verticalCenter: parent.verticalCenter
                        width: controls.width - play.width - dismiss.width - 2 * controls.spacing
                        horizontalAlignment: Text.AlignHCenter
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                        text: root.software ? I18n.tr("Video playback needs accelerated graphics.")
                            : player.status === Loader.Error ? I18n.tr("Video playback needs Qt Multimedia.")
                            : dialog.failed ? I18n.tr("This video could not be verified or played.")
                            : root.owner ? I18n.tr("Opening video…") : I18n.tr("Verifying and preparing video…")
                    }
                    Slider {
                        id: seek
                        objectName: "cardVideoSeek"
                        visible: dialog.ready
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(0, controls.width - play.width - dismiss.width - 2 * controls.spacing
                            - (controls.width >= 340 ? clock.width + controls.spacing : 0)
                            - (player.item?.hasAudio ? sound.width + controls.spacing : 0))
                        accessibleName: I18n.tr("Video position")
                        enabled: !dialog.failed && !!player.item?.seekable
                        from: 0
                        to: Math.max(1, player.item?.duration || 0)
                        live: false
                        Binding on value { when: !seek.pressed; restoreMode: Binding.RestoreNone; value: player.item?.position || 0 }
                        onMoved: if (!pressed) player.item.position = value
                        onPressedChanged: if (!pressed && enabled) player.item.position = value
                    }
                    Label {
                        id: clock
                        visible: dialog.ready && controls.width >= 340
                        anchors.verticalCenter: parent.verticalCenter
                        typeRole: "detail"
                        numeric: true
                        text: time(seek.position * seek.to) + " / " + time(seek.to)
                        function time(ms) {
                            return Math.floor(ms / 60000) + ":" + String(Math.floor(ms / 1000) % 60).padStart(2, "0");
                        }
                    }
                    IconPlaque {
                        id: sound
                        objectName: "cardVideoSound"
                        kind: "quiet"
                        visible: dialog.ready && !!player.item?.hasAudio
                        glyph: player.item?.muted ? "volume_off" : "volume_up"
                        accessibleName: player.item?.muted ? I18n.tr("Unmute video") : I18n.tr("Mute video")
                        onClicked: player.item.muted = !player.item.muted
                    }
                    IconPlaque {
                        id: dismiss
                        objectName: "cardVideoClose"
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "quiet"
                        glyph: "close"
                        accessibleName: I18n.tr("Close video")
                        onClicked: dialog.close()
                    }
                }
            }
        }
    }
}
