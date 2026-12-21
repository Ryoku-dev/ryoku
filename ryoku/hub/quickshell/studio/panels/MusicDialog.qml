pragma ComponentBehavior: Bound

import QtCore
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"

Dialog {
    id: root
    required property var project
    property Item overlayParent: null
    readonly property string design: root.project?.projectId || ""
    readonly property var sticker: root.project?.data?.card?.sticker || ({})
    readonly property bool free: !!root.sticker.enabled
    property string job: ""
    property string message: ""
    property int session: 0
    property int pending: 0
    property string owner: ""
    property string song: ""
    property var track: ({})
    property int start: 0
    property int span: 0
    property bool listening: false
    readonly property var preview: output.item
    readonly property int total: track.durationMs || 0
    readonly property bool editing: !!song
    readonly property bool saving: job === "set" || job === "remove"

    title: I18n.tr("Music clip")
    dialogWidth: 620
    // On a wide display leave the character visible while auditioning a cut.
    x: !parent ? 0 : parent.width < 1480 ? (parent.width - width) / 2
        : I18n.rtl ? Lithic.style.size.dialogMargin : parent.width - width - Lithic.style.size.dialogMargin
    compact: true
    closePolicy: root.saving ? Dialog.NoAutoClose : Dialog.CloseOnEscape | Dialog.CloseOnPressOutside
    actions: [
        { text: root.editing ? I18n.tr("Cancel") : I18n.tr("Done"), kind: "quiet", enabled: !root.saving }
    ].concat(root.editing ? [{ text: I18n.tr("Save clip"), kind: "gold", glyph: "check", busy: root.saving, enabled: !root.job, closeOnTrigger: false }] : [])
    onActionTriggered: index => {
        if (index === 1)
            root.command("set", [String(root.start), String(root.span), root.track.revision]);
    }
    onAboutToShow: {
        root.owner = root.design;
        page.contentY = 0;
        root.command("get", []);
    }
    onDesignChanged: if (root.visible && root.owner !== root.design) root.close()
    onAboutToHide: {
        root.session++;
        if (root.editing)
            root.discard(root.owner, root.track.revision);
        root.load({}, "");
        root.job = root.message = "";
    }

    function clock(ms) {
        const tenths = Math.round(ms / 100);
        return Math.floor(tenths / 600) + ":" + String(Math.floor(tenths / 10) % 60).padStart(2, "0") + "." + tenths % 10;
    }
    function stop() {
        root.listening = false;
        if (root.preview)
            root.preview.stop();
    }
    // A late inspect result can still own a private preview after the dialog
    // has closed. Let its revision-specific cleanup finish before Studio exits.
    function finish(done) {
        root.stop();
        if (!root.pending && root.visible)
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
        Changes.run(["ryoku-hub", "studio", "music"].concat(args), (ok, out, err) => {
            try {
                if (done)
                    done(ok, out, err);
            } finally {
                root.pending--;
            }
        }, { timeout: 120000 });
    }
    function select(start, span) {
        root.stop();
        root.span = Math.round(Math.max(5000, Math.min(root.total, 60000, span)));
        root.start = Math.round(Math.max(0, Math.min(root.total - root.span, start)));
    }
    function load(track, name) {
        root.stop();
        output.active = false;
        root.track = track;
        root.song = name;
        root.start = 0;
        root.span = name ? Math.min(root.total, 15000) : root.total;
        output.active = !!track.source;
    }
    function discard(id, revision) {
        if (revision)
            root.run(["cancel", id, revision], null);
    }
    function command(action, args) {
        if (root.job || !root.owner || root.owner !== root.design)
            return;
        root.stop();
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
                root.message = data?.error || String(err || "").trim() || I18n.tr("The clip could not be opened.");
                return;
            }
            root.load(data, action === "inspect" ? args[0].split("/").pop() : "");
            if (action === "set")
                root.message = I18n.tr("Clip saved to this design.");
        });
    }

    Connections {
        target: root.preview
        function onPositionChanged() {
            if (root.listening && root.preview.position >= root.start + root.span && root.start + root.span < root.preview.duration)
                root.preview.position = root.start;
        }
        function onEndedChanged() {
            if (root.preview.ended)
                Qt.callLater(() => {
                    if (root.listening && root.preview?.ended) {
                        root.preview.position = root.start;
                        root.preview.play();
                    }
                });
        }
        function onFailedChanged() {
            if (root.preview.failed) {
                root.listening = false;
                root.message = I18n.tr("Audio preview unavailable. Try another song.");
            }
        }
    }

    component Note: Label {
        width: parent.width
        typeRole: "detail"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    component TimeControl: Row {
        id: control
        required property string caption
        required property int from
        required property int to
        required property int ms
        signal adjusted(int value)
        width: parent.width
        spacing: LithicTokens.space.s2

        Label {
            width: 74
            text: control.caption
            anchors.verticalCenter: parent.verticalCenter
        }
        IconPlaque {
            id: minus
            kind: "quiet"
            small: true
            glyph: "remove"
            accessibleName: I18n.tr("Decrease %1 by 0.1 seconds").arg(control.caption)
            enabled: control.ms > control.from
            autoRepeat: true
            onClicked: control.adjusted(control.ms - 100)
        }
        Slider {
            width: parent.width - minus.width * 2 - 74 - parent.spacing * 3
            anchors.verticalCenter: parent.verticalCenter
            accessibleName: control.caption
            enabled: control.to > control.from
            from: control.from
            to: Math.max(control.from + 1, control.to)
            stepSize: 100
            Binding on value { value: control.ms }
            onMoved: control.adjusted(Math.round(value / 100) * 100)
        }
        IconPlaque {
            kind: "quiet"
            small: true
            glyph: "add"
            accessibleName: I18n.tr("Increase %1 by 0.1 seconds").arg(control.caption)
            enabled: control.ms < control.to
            autoRepeat: true
            onClicked: control.adjusted(control.ms + 100)
        }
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
                    stacked: width > 0 && width < 370
                    title: root.song || (root.total ? I18n.tr("Saved clip") : I18n.tr("Choose a local track"))
                    detail: root.editing ? I18n.tr("Track length %1").arg(root.clock(root.total))
                        : root.total ? I18n.tr("Choose the original song again to change the cut.")
                        : I18n.tr("MP3, M4A, AAC, OGG, Opus, WAV or FLAC. 5 seconds to 10 minutes, up to 128 MiB.")
                    Plaque {
                        small: true
                        kind: root.total ? "line" : "gold"
                        glyph: "music_note"
                        text: root.total ? I18n.tr("Change song") : I18n.tr("Choose song")
                        busy: root.job === "inspect" || root.job === "get"
                        enabled: !root.job
                        onClicked: {
                            root.stop();
                            files.open();
                        }
                    }
                }
                Note {
                    visible: !!root.message
                    text: root.message
                    ink: Lithic.fg
                }
                Column {
                    width: parent.width
                    visible: root.total > 0
                    enabled: !root.job
                    spacing: LithicTokens.space.s2
                    Row {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        IconPlaque {
                            id: play
                            glyph: root.listening ? "stop" : "play_arrow"
                            accessibleName: root.listening ? I18n.tr("Stop preview") : I18n.tr("Loop selection")
                            enabled: !!root.preview?.seekable && root.preview.hasAudio
                            onClicked: {
                                if (root.listening) {
                                    root.stop();
                                } else {
                                    root.preview.position = root.start;
                                    root.listening = true;
                                    root.preview.play();
                                }
                            }
                        }
                        Label {
                            width: parent.width - play.width - size.width - 2 * parent.spacing
                            numeric: true
                            anchors.verticalCenter: parent.verticalCenter
                            text: root.clock(root.start) + "  –  " + root.clock(root.start + root.span)
                        }
                        Label {
                            id: size
                            numeric: true
                            anchors.verticalCenter: parent.verticalCenter
                            typeRole: "detail"
                            text: I18n.tr("%1 s · ~%2 kB").arg((root.span / 1000).toFixed(1)).arg(Math.ceil(root.span * .0121))
                        }
                    }
                    MusicWaveform {
                        width: parent.width
                        peaks: root.track.peaks || []
                        total: root.total
                        start: root.start
                        span: root.span
                        playhead: root.listening ? root.preview.position : -1
                        editable: root.editing
                        onMoved: (start, span) => root.select(start, span)
                    }
                    Note {
                        visible: root.editing
                        text: I18n.tr("Drag the selection or its edges. Use Start to jump across the track.")
                    }
                    TimeControl {
                        visible: root.editing
                        caption: I18n.tr("Start")
                        from: 0
                        to: root.total - root.span
                        ms: root.start
                        onAdjusted: value => root.select(value, root.span)
                    }
                    TimeControl {
                        visible: root.editing
                        caption: I18n.tr("Length")
                        from: 5000
                        to: Math.min(60000, root.total)
                        ms: root.span
                        onAdjusted: value => root.select(root.start, value)
                    }
                    Plaque {
                        visible: !root.editing
                        kind: "line"
                        small: true
                        glyph: "delete"
                        text: I18n.tr("Remove clip")
                        onClicked: root.command("remove", [root.track.revision])
                    }
                }
                Note {
                    text: I18n.tr("Only your 5–60 second clip travels in signed Free canvas PNGs and GIFs. Friends can listen in Binder. Classic, hosted and legacy shares stay silent.")
                }
                Plaque {
                    visible: !root.free
                    small: true
                    kind: "line"
                    text: I18n.tr("Switch to Free canvas")
                    onClicked: {
                        root.project.previewBack = false;
                        const sticker = { enabled: true };
                        if (!root.sticker.finish && !root.sticker.x && !root.sticker.y)
                            Object.assign(sticker, { finish: "orbit", back: true, x: .5, y: .5 });
                        root.project.setCard({ sticker }, "");
                    }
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
        title: I18n.tr("Choose a song")
        currentFolder: StandardPaths.writableLocation(StandardPaths.MusicLocation)
        chooseFiles: true
        onAccepted: if (root.visible) root.command("inspect", [files.localPath(files.selectedFile)])
    }

    // Loading Qt Multimedia is optional. A missing decoder should never
    // prevent someone from opening Studio, or even removing a saved clip.
    Loader {
        id: output
        active: false
        source: Qt.resolvedUrl("../../components/about/CardMusicPlayer.qml")
        onLoaded: item.source = "file://" + root.track.source.split("/").map(s => encodeURIComponent(s)).join("/")
        onStatusChanged: if (status === Loader.Error) root.message = I18n.tr("Install Qt Multimedia to preview music.")
    }
}
