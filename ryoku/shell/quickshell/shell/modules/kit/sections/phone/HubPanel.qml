pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons

Item {
    id: root

    required property HubStore store
    required property real s
    required property string query
    property bool adding: false
    readonly property real lithicScale: s
    readonly property bool setup: !store.device || adding
    readonly property bool canSend: !setup && store.running && store.state.files === true
    readonly property string status: store.error || devicePane.hint || (!store.ready ? I18n.tr("Checking sharing…")
        : store.running ? store.state.name + " · " + I18n.tr("Ryoku Hub") : I18n.tr("Sharing is off"))
    readonly property var primaryAction: !store.ready || store.busy ? null
        : store.invite ? action("cancel", I18n.tr("Cancel pairing"), "close")
        : !store.running ? action("start", I18n.tr("Start sharing"), "power_settings_new")
        : setup ? store.network ? action("pair", I18n.tr("Show QR code"), "qr_code_2") : null
        : query && inbox.first ? action("folder", I18n.tr("Show in folder"), "folder_open")
        : canSend ? action("send", I18n.tr("Send file"), "upload_file") : null
    readonly property var actions: {
        const rows = [action("settings", I18n.tr("Phone settings"), "settings")];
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
        if (id === "settings") { settings(); return; }
        if (store.busy) return;
        switch (id) {
        case "add":
            adding = true;
            if (store.running && store.networks.length === 1) store.pair();
            break;
        case "start": store.start(); break;
        case "pair": store.pair(); break;
        case "cancel": store.cancel(); adding = false; break;
        case "send":
        case "photo":
            if (!canSend) return;
            picker.target = store.device.id;
            picker.chooseFiles = id === "send";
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
        if (store.invite || adding) { act("cancel"); return true; }
        return inbox.dismiss();
    }
    function move(delta) {
        const next = scroll.contentY + delta * 64 * s;
        scroll.contentY = Math.max(0, Math.min(scroll.contentHeight - scroll.height, next));
    }
    onSetupChanged: scroll.contentY = 0
    onQueryChanged: { scroll.contentY = 0; inbox.dismiss(); }
    Connections {
        target: root.store
        function onNotice(text) { root.hud(text); }
        function onErrorChanged() { if (root.store.error) root.alert(root.store.error); }
        function onInviteChanged() { if (!root.store.invite && root.store.device) root.adding = false; }
    }
    Ui.PathChooser {
        id: picker
        property string target: ""
        title: !chooseFiles ? I18n.tr("Save the phone photo here") : I18n.tr("Send to %1").arg(root.store.device?.name || "")
        onAccepted: {
            const url = String(chooseFiles ? selectedFile : selectedFolder);
            if (!url.startsWith("file:///") || !root.canSend || target !== root.store.device.id) return;
            const path = decodeURIComponent(url.slice(7));
            root.store.command([chooseFiles ? "send" : "capture", path, target], !chooseFiles
                ? I18n.tr("Open Ryoku Hub to take the photo.") : I18n.tr("Ready to save on your phone."));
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
            readonly property real pad: Math.round((scroll.width > 680 * root.s ? 32 : 16) * root.s)
            readonly property real verticalPad: Math.round(10 * root.s)
            y: root.setup ? Math.max(verticalPad, Math.round((scroll.height - implicitHeight) / 2)) : verticalPad
            width: Math.min(scroll.width - 2 * pad, (root.setup ? 874 : 1060) * root.s)
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: LithicTokens.space.s4 * root.s

            Label {
                visible: !!root.store.error
                width: parent.width
                text: root.store.error
                ink: Lithic.jasper
                wrapMode: Text.Wrap
            }
            HubPair {
                visible: root.setup && root.store.ready
                width: parent.width
                panel: root
            }
            GridLayout {
                id: split
                visible: !root.setup
                width: parent.width
                columns: width / root.s >= 748 ? 2 : 1
                columnSpacing: LithicTokens.space.s6 * root.s
                rowSpacing: LithicTokens.space.s5 * root.s

                HubDevice {
                    id: devicePane
                    panel: root
                    Layout.alignment: Qt.AlignTop
                    Layout.fillWidth: split.columns === 1
                    Layout.preferredWidth: split.columns === 1 ? split.width : Math.min(split.width * 0.43, 404 * root.s)
                }
                HubInbox {
                    id: inbox
                    panel: root
                    Layout.alignment: Qt.AlignTop
                    Layout.fillWidth: true
                }
            }
            Label {
                width: parent.width
                visible: !root.store.ready && !root.store.error
                horizontalAlignment: Text.AlignHCenter
                typeRole: "detail"
                text: I18n.tr("Checking sharing…")
            }
        }
    }
    ScrollRail { anchors.right: parent.right; height: parent.height; flickable: scroll }
}
