pragma ComponentBehavior: Bound

import QtCore
import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"

Dialog {
    id: root
    required property var project
    property Item overlayParent: null
    readonly property string design: root.project?.projectId || ""
    property string owner: ""
    property int session: 0
    property int pending: 0
    property string job: ""
    property string message: ""
    property var video: ({})
    property string draft: ""
    property int posterMs: 0
    readonly property int duration: video.durationMs || 0
    readonly property int lastFrame: Math.max(0, duration - 100)
    readonly property bool saving: job === "set" || job === "remove"
    readonly property var preview: output.item
    readonly property bool software: output.GraphicsInfo.api === GraphicsInfo.Software
    readonly property bool posterOnly: software || output.status === Loader.Error || !!preview?.failed
    readonly property bool playing: !!preview?.player.playing
    readonly property int playhead: playing ? preview.player.position : posterMs
    readonly property bool changed: !!draft || posterMs !== (video.posterMs || 0)

    title: I18n.tr("Video card")
    dialogWidth: 660
    compact: true
    y: parent ? Math.max(Lithic.style.size.dialogMargin, (parent.height - height) / 2) : 0
    closePolicy: root.saving ? Dialog.NoAutoClose : Dialog.CloseOnEscape | Dialog.CloseOnPressOutside
    actions: [
        { text: root.changed ? I18n.tr("Cancel") : I18n.tr("Done"), kind: "quiet", enabled: !root.saving }
    ].concat(root.duration ? [{
        text: root.draft ? I18n.tr("Save video") : I18n.tr("Save thumbnail"),
        kind: "gold", glyph: "check", busy: root.job === "set", closeOnTrigger: false,
        enabled: root.changed && !root.job && !root.playing
            && (root.posterOnly ? poster.status === Image.Ready : !!root.preview?.ready)
    }] : [])
    onActionTriggered: index => {
        if (index === 1)
            root.command("set", [String(root.posterMs), root.video.revision]);
    }
    onAboutToShow: {
        root.owner = root.design;
        page.contentY = 0;
        root.command("get", []);
    }
    onDesignChanged: if (root.visible && root.owner !== root.design) root.close()
    onAboutToHide: {
        root.session++;
        output.active = false;
        if (root.draft)
            root.discard(root.owner, root.video.revision);
        root.video = {};
        root.posterMs = 0;
        root.draft = root.job = root.message = "";
    }

    function clock(ms) {
        const t = Math.round(ms / 100);
        return Math.floor(t / 600) + ":" + String(Math.floor(t / 10) % 60).padStart(2, "0") + "." + t % 10;
    }
    function select(ms) {
        root.posterMs = Math.max(0, Math.min(root.lastFrame, Math.round(ms)));
        if (root.preview?.ready)
            root.preview.seek(root.posterMs);
    }
    function toggle() {
        if (!root.preview?.ready)
            return;
        if (root.playing)
            root.select(root.playhead);
        else
            root.preview.player.play();
    }
    function finish(done) {
        if (root.visible && !root.saving)
            root.close();
        if (!root.pending) {
            done();
            return;
        }
        root.pendingChanged.connect(function ready() {
            if (!root.pending) {
                root.pendingChanged.disconnect(ready);
                root.finish(done);
            }
        });
    }
    function run(args, done) {
        root.pending++;
        Changes.run(["ryoku-hub", "studio", "video"].concat(args), (ok, out, err) => {
            try {
                if (done)
                    done(ok, out, err);
            } finally {
                root.pending--;
            }
        }, { timeout: 180000 });
    }
    function discard(id, revision) {
        if (/^[0-9a-f]{24}$/.test(revision))
            root.run(["cancel", id, revision], null);
    }
    // The original file is input to inspect only. Never send a selection, a
    // URL or a project-supplied arbitrary path to the multimedia decoder.
    function localUrl(path) {
        return "file://" + path.split("/").map(s => encodeURIComponent(s)).join("/");
    }
    function valid(data, draft) {
        const cache = Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache");
        const folder = draft ? cache.replace(/\/+$/, "") + "/ryoku/studio-video/" + root.owner : root.project.dir + "/video";
        return folder.startsWith("/") && data.source === folder + "/video.mp4"
            && (!data.poster || data.poster === folder + "/poster.png")
            && /^[0-9a-f]{24}$/.test(data.revision) && data.durationMs > 0 && data.durationMs <= 60000;
    }
    function command(action, args) {
        if (root.job || !root.owner || root.owner !== root.design)
            return;
        if (root.playing)
            root.select(root.playhead);
        root.job = action;
        root.message = "";
        const id = root.owner;
        const request = root.session;
        root.run([action, id].concat(args), (ok, out, err) => {
            let data;
            try { data = JSON.parse(out); } catch (e) {}
            if (request !== root.session || root.design !== id) {
                if (action === "inspect")
                    root.discard(id, data?.revision);
                return;
            }
            root.job = "";
            if (!ok || !data || data.error) {
                root.message = data?.error || String(err || "").trim() || I18n.tr("The video could not be opened.");
                return;
            }
            if (action === "remove" || (action === "get" && !data.source)) {
                root.project.refreshVideo(null);
                if (action === "remove") {
                    root.project.previewBack = false;
                    root.close();
                }
                return;
            }
            if (!root.valid(data, action === "inspect")) {
                if (action === "inspect")
                    root.discard(id, data.revision);
                root.message = I18n.tr("Studio could not verify the local video. Choose another file.");
                return;
            }
            output.active = false;
            root.video = data;
            root.posterMs = data.posterMs || 0;
            root.draft = action === "inspect" ? args[0].split("/").pop() : "";
            if (action === "set" || action === "get")
                root.project.refreshVideo(data);
            if (action === "set") {
                root.project.previewBack = false;
                root.close();
                return;
            }
            output.active = !root.software;
        });
    }

    Connections {
        target: root.preview
        function onEndedChanged() {
            if (root.preview.ended)
                Qt.callLater(() => {
                    if (root.preview?.ended)
                        root.select(root.posterMs);
                });
        }
        function onFailedChanged() {
            if (root.preview.failed)
                root.message = I18n.tr("Video preview unavailable. Check your media codecs or choose another file.");
        }
    }
    component Note: Label {
        width: parent.width
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Item {
        width: parent.width
        implicitHeight: Math.min(page.contentHeight, Math.max(150, (root.parent ? root.parent.height : 800)
            - root.topPadding - root.bottomPadding - 2 * Lithic.style.size.dialogMargin - 120))

        Flickable {
            id: page
            anchors.fill: parent
            contentHeight: body.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            clip: true

            Column {
                id: body
                width: page.width - LithicTokens.space.s4
                spacing: LithicTokens.space.s3

                SettingRow {
                    width: parent.width
                    first: true
                    stacked: width > 0 && width < 400
                    title: root.job === "inspect" ? I18n.tr("Compressing on this device…")
                        : root.draft || (root.duration ? I18n.tr("Saved video") : I18n.tr("Choose a local video"))
                    detail: !root.duration || root.job === "inspect" ? I18n.tr("MP4, MOV or WebM · up to 60 seconds and 256 MiB")
                        : I18n.tr("%1 × %2 · %3 MiB · %4").arg(root.video.width).arg(root.video.height)
                            .arg((root.video.bytes / 1048576).toFixed(2)).arg(root.video.audio ? I18n.tr("With sound") : I18n.tr("Silent video"))
                    Plaque {
                        small: true
                        kind: root.duration ? "line" : "gold"
                        glyph: "movie"
                        text: root.duration ? I18n.tr("Replace") : I18n.tr("Choose video")
                        busy: root.job === "inspect" || root.job === "get"
                        enabled: !root.job
                        onClicked: {
                            if (root.playing)
                                root.select(root.playhead);
                            files.open();
                        }
                    }
                }
                Note {
                    visible: !!root.message
                    text: root.message
                    ink: Lithic.fg
                }
                Grid {
                    id: editor
                    width: parent.width
                    visible: root.duration > 0
                    enabled: !root.job
                    spacing: LithicTokens.space.s4
                    readonly property bool shortView: (root.parent?.height || 800) < 700
                    columns: width >= 500 && (shortView || root.video.height >= root.video.width) ? 2 : 1

                    Item {
                        id: screen
                        width: editor.columns === 2 ? Math.round(editor.width * 0.42) : editor.width
                        height: Math.min(editor.shortView ? 186 : 342,
                            Math.max(140, Math.round(width * (root.video.height || 1) / (root.video.width || 1))))
                        Loader {
                            id: output
                            anchors.fill: parent
                            active: false
                            source: Qt.resolvedUrl("VideoPreview.qml")
                            onLoaded: {
                                item.initialFrame = root.posterMs;
                                item.player.source = root.localUrl(root.video.source);
                            }
                        }
                        Image {
                            id: poster
                            anchors.fill: parent
                            visible: root.posterOnly
                            fillMode: Image.PreserveAspectFit
                            source: root.posterOnly && root.video.poster ? root.localUrl(root.video.poster) + "?v=" + root.video.revision : ""
                        }
                        TapHandler { enabled: !root.posterOnly; onTapped: root.toggle() }
                    }
                    Column {
                        width: editor.columns === 2 ? editor.width - screen.width - editor.spacing : editor.width
                        spacing: LithicTokens.space.s2
                        topPadding: editor.columns === 2 && !editor.shortView ? LithicTokens.space.s5 : 0
                        Label {
                            text: I18n.tr("Thumbnail")
                            typeRole: "label"
                        }
                        Row {
                            width: parent.width
                            spacing: LithicTokens.space.s2
                            IconPlaque {
                                id: play
                                glyph: root.playing ? "pause" : "play_arrow"
                                accessibleName: root.playing ? I18n.tr("Pause video") : I18n.tr("Play video")
                                enabled: !!root.preview?.ready
                                onClicked: root.toggle()
                            }
                            Label {
                                anchors.verticalCenter: parent.verticalCenter
                                numeric: true
                                text: root.clock(root.playhead) + " / " + root.clock(root.duration)
                            }
                        }
                        Row {
                            width: parent.width
                            enabled: !!root.preview?.ready
                            spacing: LithicTokens.space.s2
                            IconPlaque {
                                id: back
                                small: true
                                kind: "quiet"
                                glyph: "remove"
                                accessibleName: I18n.tr("Back 0.1 seconds")
                                enabled: root.playhead > 0
                                autoRepeat: true
                                onClicked: root.select(root.playhead - 100)
                            }
                            Slider {
                                width: parent.width - 2 * (back.width + parent.spacing)
                                anchors.verticalCenter: parent.verticalCenter
                                accessibleName: I18n.tr("Thumbnail time")
                                from: 0
                                to: Math.max(1, root.lastFrame)
                                stepSize: 100
                                Binding on value { value: root.playhead }
                                onMoved: root.select(value)
                            }
                            IconPlaque {
                                small: true
                                kind: "quiet"
                                glyph: "add"
                                accessibleName: I18n.tr("Forward 0.1 seconds")
                                enabled: root.playhead < root.lastFrame
                                autoRepeat: true
                                onClicked: root.select(root.playhead + 100)
                            }
                        }
                        Note {
                            text: root.software ? I18n.tr("Video previews need accelerated graphics. Your saved PNG will use the frame shown.")
                                : root.posterOnly ? I18n.tr("Preview needs Qt Multimedia. Your saved PNG will use the frame shown.")
                                : I18n.tr("Pause or drag to choose the thumbnail for your signed PNG.")
                        }
                        Plaque {
                            visible: !root.draft
                            kind: "line"
                            small: true
                            glyph: "delete"
                            text: I18n.tr("Remove video")
                            busy: root.job === "remove"
                            onClicked: root.command("remove", [root.video.revision])
                        }
                    }
                }
                Note {
                    text: I18n.tr("Anyone with the original PNG can play the full clip in Binder. Removing the video restores your artwork and music.")
                }
            }
        }
        ScrollRail {
            flickable: page
            anchors.top: page.top
            anchors.bottom: page.bottom
            anchors.right: page.right
        }
    }

    FolderChooser {
        id: files
        overlayParent: root.overlayParent
        title: I18n.tr("Choose a video")
        currentFolder: StandardPaths.writableLocation(StandardPaths.MoviesLocation)
        chooseFiles: true
        onAccepted: if (root.visible) root.command("inspect", [files.localPath(files.selectedFile)])
    }
}
