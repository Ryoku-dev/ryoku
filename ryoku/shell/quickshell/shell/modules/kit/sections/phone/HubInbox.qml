pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "phone.js" as Phone

Column {
    id: root

    required property var panel
    readonly property var store: panel.store
    readonly property real s: panel.s
    property string preview: ""
    property bool confirming: false
    readonly property var latest: store.latest
    readonly property var files: store.received.filter(r => Phone.matches(panel.query, [r.name, r.from]))
    readonly property var waiting: store.waiting.filter(r => Phone.matches(panel.query, [r.name]))
    readonly property var first: files[0] || null
    spacing: LithicTokens.space.s3 * s

    function dismiss() {
        if (!preview && !confirming) return false;
        preview = "";
        confirming = false;
        return true;
    }
    function stamp(at) {
        const when = new Date(at * 1000);
        const day = when.toDateString() === new Date().toDateString() ? "" : when.toLocaleDateString(TimeFormat.locale, I18n.tr("MMM d")) + " · ";
        return day + TimeFormat.format(when);
    }
    function size(bytes) {
        if (bytes < 1024) return bytes + " B";
        if (bytes < 1048576) return (bytes / 1024).toFixed(1) + " KiB";
        return (bytes / 1048576).toFixed(1) + " MiB";
    }
    function glyph(name) {
        const ext = name.split(".").pop().toLowerCase();
        if (["png", "jpg", "jpeg", "webp", "gif", "avif", "heic"].includes(ext)) return "image";
        if (["opus", "mp3", "ogg", "flac", "wav", "aac", "m4a"].includes(ext)) return "music_note";
        if (["mp4", "mov", "webm", "mkv"].includes(ext)) return "movie";
        if (["zip", "7z", "rar", "gz", "xz"].includes(ext)) return "folder_zip";
        return "description";
    }

    readonly property string clipID: latest?.id || ""
    readonly property string deviceID: store.device?.id || ""
    onClipIDChanged: preview = ""
    onDeviceIDChanged: dismiss()
    onVisibleChanged: {
        if (visible) enter.play();
        else dismiss();
    }
    Reveal { id: enter; item: root; order: 1 }
    Connections {
        target: root.store
        function onRevealed(id, text) {
            if (!root.visible || root.clipID !== id) return;
            root.preview = text;
            hide.interval = Math.max(1, Math.min(20000, Math.floor(root.latest.expires * 1000 - Date.now())));
            hide.restart();
        }
    }
    Timer { id: hide; onTriggered: root.preview = "" }

    RowLayout {
        width: parent.width
        Label { Layout.fillWidth: true; typeRole: "section"; text: I18n.tr("Transfers") }
        Plaque {
            visible: root.store.received.length > 0
            kind: "quiet"
            glyph: "folder_open"
            text: I18n.tr("Open folder")
            small: true
            onClicked: root.panel.act("downloads")
        }
        IconPlaque {
            visible: !!(root.latest || root.store.received.length)
            kind: "quiet"
            small: true
            glyph: "delete_sweep"
            accessibleName: I18n.tr("Clear history")
            onClicked: root.confirming = !root.confirming
        }
    }
    Slab {
        width: parent.width
        visible: root.confirming
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                text: I18n.tr("Clear this phone’s history? Your files stay on disk.")
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Plaque {
                    text: I18n.tr("Clear history")
                    kind: "dangerLine"
                    small: true
                    enabled: !root.store.busy
                    onClicked: {
                        root.dismiss();
                        root.store.command(["clear", root.deviceID], I18n.tr("History cleared"));
                    }
                }
                Plaque { text: I18n.tr("Cancel"); kind: "quiet"; small: true; onClicked: root.dismiss() }
            }
        }
    }
    Slab {
        width: parent.width
        visible: !!root.latest && !root.panel.query
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            RowLayout {
                width: parent.width
                Glyph { name: "content_paste"; size: 20; ink: Lithic.sel }
                Label { typeRole: "row"; Layout.fillWidth: true; text: I18n.tr("Shared text") }
                Label { typeRole: "detail"; numeric: true; text: root.latest ? root.stamp(root.latest.at) : "" }
            }
            Label {
                width: parent.width
                maximumLineCount: 5
                wrapMode: Text.Wrap
                typeRole: root.preview ? "body" : "detail"
                text: root.preview || I18n.tr("Available for two minutes or until your clipboard changes.")
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Plaque {
                    kind: "line"
                    text: root.preview ? I18n.tr("Hide") : I18n.tr("Reveal")
                    small: true
                    enabled: !root.store.busy
                    onClicked: {
                        if (root.preview) root.preview = "";
                        else root.store.reveal(root.clipID);
                    }
                }
                Plaque {
                    visible: !!root.preview
                    kind: "quiet"
                    small: true
                    glyph: "content_copy"
                    text: I18n.tr("Copy")
                    onClicked: {
                        Quickshell.clipboardText = root.preview;
                        root.preview = "";
                        root.panel.hud(I18n.tr("Copied"));
                    }
                }
            }
        }
    }

    Slab {
        visible: !root.files.length && !root.waiting.length && (!root.latest || !!root.panel.query)
        width: parent.width
        Empty {
            width: parent.width
            glyph: root.panel.query ? "search" : "move_to_inbox"
            title: root.panel.query ? I18n.tr("No matching files") : I18n.tr("Nothing received yet")
            body: root.panel.query ? I18n.tr("Search for another file name.")
                : root.store.state.files ? I18n.tr("On your phone, choose Share → Ryoku Hub to send a file to this computer.")
                : I18n.tr("Turn on Files under Access to exchange files with your phone.")
        }
    }

    component FileLine: RowLayout {
        id: line
        required property var modelData
        property bool queued: false
        spacing: LithicTokens.space.s3 * root.s
        width: root.width
        Glyph {
            size: 24
            name: line.queued ? "outbox" : root.glyph(line.modelData.name)
            ink: line.queued ? Lithic.fg2 : Lithic.sel
        }
        Column {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s1 * root.s
            Label { width: parent.width; typeRole: "row"; text: line.modelData.name }
            Label {
                width: parent.width
                typeRole: "detail"
                numeric: true
                text: root.size(line.modelData.size || 0) + (line.queued ? "" : " · " + root.stamp(line.modelData.at) + " · " + line.modelData.from)
            }
        }
        IconPlaque {
            glyph: line.queued ? "close" : "folder_open"
            kind: "quiet"
            enabled: !line.queued || !root.store.busy
            accessibleName: line.queued ? I18n.tr("Withdraw %1").arg(line.modelData.name) : I18n.tr("Show %1 in folder").arg(line.modelData.name)
            onClicked: {
                if (line.queued)
                    root.store.command(["withdraw", root.deviceID, line.modelData.id], I18n.tr("Removed from the queue"));
                else
                    root.panel.openFolder(line.modelData.folder);
            }
        }
    }

    Label {
        visible: !!root.waiting.length
        width: parent.width
        typeRole: "group"
        stamp: true
        ink: Lithic.fg2
        text: I18n.tr("Waiting for your phone")
    }
    Repeater { model: root.waiting; delegate: FileLine { queued: true } }
    Column {
        visible: !!root.files.length
        width: parent.width
        spacing: LithicTokens.space.s4 * root.s
        Label {
            visible: !!root.waiting.length
            typeRole: "group"
            stamp: true
            ink: Lithic.fg2
            text: I18n.tr("Received")
        }
        Repeater { model: root.files; delegate: FileLine {} }
    }
}
