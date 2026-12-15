pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell.Io
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "phone.js" as Phone

Item {
    id: root

    required property HubStore store
    required property real s
    required property string query
    property bool adding: false
    property string page: ""
    readonly property bool ownsText: page === "mirror" && mirror.ownsText
    readonly property real lithicScale: s
    readonly property bool setup: !store.device || adding
    readonly property bool canSend: !setup && store.running && store.state.files === true
    readonly property string status: page === "install" ? install.releases : page === "mirror" ? (mirror.desktop ? I18n.tr("Ryoku Hub · Desktop to phone") : I18n.tr("Ryoku Hub · Phone to desktop")) : store.error || devicePane.hint || (!store.ready ? I18n.tr("Checking sharing…")
        : store.running ? store.state.name + " · " + I18n.tr("Ryoku Hub") : I18n.tr("Sharing is off"))
    readonly property var primaryAction: page === "install" ? action("github", I18n.tr("Open GitHub"), "open_in_new")
        : page || !store.ready || store.busy ? null
        : store.invite ? action("cancel", I18n.tr("Cancel pairing"), "close")
        : !store.running ? action("start", I18n.tr("Start sharing"), "power_settings_new")
        : setup ? store.network ? action("pair", I18n.tr("Show QR code"), "qr_code_2") : null
        : query && inbox.first ? action("folder", I18n.tr("Show in folder"), "folder_open")
        : canSend ? action("send", I18n.tr("Send file"), "upload_file") : null
    readonly property var actions: {
        if (page) return [action("back", I18n.tr("Back to Phone"), "arrow_back")];
        const rows = [action("install", I18n.tr("Get Android app"), "android"), action("settings", I18n.tr("Phone settings"), "settings")];
        if (!store.invite) rows.push(action("mirror", I18n.tr("Mirror screen"), "cast"));
        if (!setup && store.state.updates) rows.push(action("update", I18n.tr("Choose APK"), "android"));
        if (store.ready && !setup && store.running) rows.push(action("add", I18n.tr("Pair another phone"), "qr_code_2"));
        if (canSend && store.state.controls) rows.push(action("tune", I18n.tr("Send current song"), "music_note"));
        if (canSend) rows.push(action("photo", I18n.tr("Take a photo here"), "photo_camera"));
        if (!setup && store.received.length) rows.push(action("downloads", I18n.tr("Open downloads"), "folder_open"));
        return rows;
    }
    signal hud(string text)
    signal alert(string text)
    signal closeRequested()
    signal settings()

    function action(id, label, glyph) { return { id: id, label: label, glyph: glyph, section: "" }; }
    function activate() { if (primaryAction) act(primaryAction.id); }
    function act(id) {
        if (picker.showing || review.visible || inspect.running) return;
        if (id === "settings") { settings(); return; }
        if (store.busy) return;
        switch (id) {
        case "install":
        case "mirror":
            inbox.dismiss();
            page = id;
            if (store.invite) store.cancel();
            break;
        case "github":
            Spawn.run(["xdg-open", install.releases]);
            closeRequested();
            break;
        case "back":
            page = "";
            break;
        case "add":
            adding = true;
            if (store.running && store.networks.length === 1) store.pair();
            break;
        case "start": store.start(); break;
        case "pair": store.pair(); break;
        case "cancel": store.cancel(); adding = false; break;
        case "send":
        case "photo":
        case "update":
            if (id === "update" ? !store.state.updates : !canSend) return;
            picker.task = id;
            picker.target = store.device.id;
            picker.chooseFiles = id !== "photo";
            picker.open();
            break;
        case "tune":
            if (canSend && store.state.controls)
                store.command(["tune", store.device.id], I18n.tr("Open Ryoku Hub on your phone to pick up this song."));
            break;
        case "folder": if (inbox.first) openFolder(inbox.first.folder); break;
        case "downloads": openFolder(store.state.folder); break;
        }
    }
    function openFolder(path) {
        if (!path || !path.startsWith("/")) return;
        Spawn.run(["xdg-open", path]);
        closeRequested();
    }
    function handleEscape() {
        if (review.visible) { review.close(); return true; }
        if (picker.showing) { picker.close(); return true; }
        if (page) { act("back"); return true; }
        if (store.invite || adding) { act("cancel"); return true; }
        return inbox.dismiss();
    }
    function move(delta) {
        const next = scroll.contentY + delta * 64 * s;
        scroll.contentY = Math.max(0, Math.min(scroll.contentHeight - scroll.height, next));
    }
    onPageChanged: scroll.contentY = 0
    onSetupChanged: scroll.contentY = 0
    onQueryChanged: { scroll.contentY = 0; inbox.dismiss(); if (query) page = ""; }
    Connections {
        target: root.store
        function onShownChanged() {
            if (!root.store.shown) {
                picker.close();
                picker.pending = "";
                review.close();
                root.page = "";
                root.adding = false;
                inbox.dismiss();
            }
        }
        function onNotice(text) { root.hud(text); }
        function onErrorChanged() { if (root.store.error) root.alert(root.store.error); }
        function onInviteChanged() { if (!root.page && !root.store.invite && root.store.device) root.adding = false; }
    }
    Ui.PathChooser {
        id: picker
        property string target: ""
        property string task: ""
        property string pending: ""
        onShowingChanged: {
            if (!showing && pending) {
                review.path = pending;
                pending = "";
                if (review.available) review.open();
            }
        }
        title: task === "update" ? I18n.tr("Choose a Ryoku Hub APK") : !chooseFiles ? I18n.tr("Save the phone photo here") : I18n.tr("Send to %1").arg(root.store.device?.name || "")
        onAccepted: {
            const url = String(chooseFiles ? selectedFile : selectedFolder);
            if (!url.startsWith("file:///")) return;
            const path = decodeURIComponent(url.slice(7));
            if (task === "update") {
                if (root.store.state.updates)
                    root.store.command(["update", path], I18n.tr("Update ready. Open About in Ryoku Hub on your phone."));
                return;
            }
            if (!root.canSend || target !== root.store.device.id) return;
            if (task === "send") pending = path;
            else root.store.command(["capture", path, target], I18n.tr("Open Ryoku Hub to take the photo."));
        }
    }
    Dialog {
        id: review
        parent: picker.windowOverlay
        property string path: ""
        property string stamp: ""
        property bool confirming: false
        property string error: ""
        readonly property bool available: root.store.shown && root.store.ready && root.canSend && picker.target === root.store.device?.id
        readonly property string file: path.slice(path.lastIndexOf("/") + 1)
        readonly property int bytes: Phone.fileBytes(stamp)
        readonly property string icon: inbox.glyph(file)
        title: I18n.tr("Send to %1?").arg(root.store.device?.name || "")
        actions: [
            { text: I18n.tr("Cancel"), kind: "quiet" },
            { text: I18n.tr("Send file"), kind: "gold", closeOnTrigger: false,
                enabled: available && bytes >= 0 && !error && !root.store.busy && !inspect.running }
        ]
        onAvailableChanged: if (!available) close()
        onOpened: inspect.running = true
        onActionTriggered: index => {
            if (index !== 1 || !available || !stamp || error || inspect.running || root.store.busy) return;
            confirming = true;
            inspect.running = true;
        }
        onAboutToHide: confirming = false
        onClosed: { path = ""; stamp = ""; error = ""; }

        Process {
            id: inspect
            environment: Spawn.env
            command: ["stat", "-L", "-c", "%f %s %d:%i %y %z", "--", review.path]
            stdout: StdioCollector { id: result }
            onExited: code => {
                if (!review.opened || !review.available) return;
                const checked = code === 0 ? result.text.trim() : "";
                const bytes = Phone.fileBytes(checked);
                if (bytes < 0)
                    review.error = I18n.tr("This file is unavailable. Choose another file.");
                else if (bytes > 512 * 1024 * 1024)
                    review.error = I18n.tr("Choose a file up to 512 MiB.");
                else if (!review.confirming)
                    review.stamp = checked;
                else if (!Phone.sendConfirmed(picker.target, root.store.device?.id, review.stamp, checked))
                    review.error = I18n.tr("This file changed. Choose it again to review the latest version.");
                else {
                    root.store.command(["send", review.path, picker.target], I18n.tr("Ready to save on your phone."));
                    review.close();
                }
            }
        }
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            Image {
                width: parent.width
                height: Math.min(194 * root.s, root.height * 0.33)
                visible: review.icon === "image" && !review.error && status !== Image.Error
                source: review.stamp && review.icon === "image" && !review.error ? picker.selectedFile : ""
                sourceSize: Qt.size(800, 440)
                asynchronous: true
                autoTransform: true
                cache: false
                fillMode: Image.PreserveAspectFit
            }
            RowLayout {
                width: parent.width
                spacing: LithicTokens.space.s3 * root.s
                Glyph { name: review.icon; ink: Lithic.sel; size: 30 }
                Column {
                    Layout.fillWidth: true
                    spacing: LithicTokens.space.s1 * root.s
                    Label {
                        width: parent.width
                        text: review.file
                        elide: Text.ElideMiddle
                    }
                    Label {
                        width: parent.width
                        typeRole: "detail"
                        numeric: true
                        ink: review.error ? Lithic.jasper : Lithic.fg2
                        text: review.error || (review.bytes >= 0 ? inbox.size(review.bytes) : I18n.tr("Checking file…"))
                        wrapMode: Text.Wrap
                    }
                }
            }
        }
    }

    Flickable {
        id: scroll
        anchors.fill: parent
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        contentWidth: width
        contentHeight: Math.max(height, body.implicitHeight + 2 * body.verticalPad)

        Column {
            id: body
            readonly property real pad: Math.round((scroll.width > 680 * root.s ? LithicTokens.space.s6 : LithicTokens.space.s4) * root.s)
            readonly property real verticalPad: Math.round(LithicTokens.space.s4 * root.s)
            readonly property bool centered: root.page === "install" || (root.page === "mirror" && !mirror.controls) || (!root.page && root.setup)
            y: centered ? Math.max(verticalPad, Math.round((scroll.height - implicitHeight) / 2)) : verticalPad
            width: Math.min(scroll.width - 2 * pad, (centered ? 874 : 1180) * root.s)
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: LithicTokens.space.s4 * root.s

            Label {
                visible: !root.page && !!root.store.error
                width: parent.width
                text: root.store.error
                ink: Lithic.jasper
                wrapMode: Text.Wrap
            }
            HubInstall {
                id: install
                visible: root.page === "install"
                width: parent.width
                panel: root
            }
            HubMirror {
                id: mirror
                visible: root.page === "mirror"
                width: parent.width
                panel: root
            }
            HubPair {
                visible: !root.page && root.setup && root.store.ready
                width: parent.width
                panel: root
            }
            HubDevice {
                id: devicePane
                panel: root
                visible: !root.page && !root.setup
                width: parent.width
            }
            GridLayout {
                id: split
                visible: !root.page && !root.setup
                width: parent.width
                columns: width / root.s >= 748 ? 2 : 1
                columnSpacing: LithicTokens.space.s6 * root.s
                rowSpacing: LithicTokens.space.s5 * root.s

                HubInbox {
                    id: inbox
                    panel: root
                    Layout.alignment: Qt.AlignTop
                    Layout.fillWidth: true
                    Layout.preferredWidth: split.columns === 1 ? split.width : split.width * 0.52
                }
                HubAccess {
                    panel: root
                    Layout.alignment: Qt.AlignTop
                    Layout.fillWidth: true
                    Layout.preferredWidth: split.columns === 1 ? split.width : split.width * 0.48
                }
            }
            Label {
                width: parent.width
                visible: !root.page && !root.store.ready && !root.store.error
                horizontalAlignment: Text.AlignHCenter
                typeRole: "detail"
                text: I18n.tr("Checking sharing…")
            }
        }
    }
    ScrollRail { anchors.right: parent.right; height: parent.height; flickable: scroll }
}
