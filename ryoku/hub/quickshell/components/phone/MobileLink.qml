pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui as RU
import Ryoku.Ui.Singletons

Column {
    id: root

    required property var hub
    property alias highlighted: connection.highlighted
    readonly property alias settingRow: connection
    readonly property bool editable: mobile.ready && !mobile.busy && !mobile.link
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s1

    MobileStore {
        id: mobile
        shown: root.visible
    }

    RU.FileDialogHost {
        id: picker
        property string target
        property string phone
        title: I18n.tr("Send to %1").arg(phone)
        onAccepted: {
            const path = decodeURIComponent(String(selectedFile).replace(/^file:\/\//, ""));
            mobile.command(["send", path, target], function() {
                mobile.note = I18n.tr("Open Ryoku Hub on %1 to save the file.").arg(picker.phone);
            });
        }
    }

    Popover {
        id: sendActions
        parent: root.hub.overlayItem
        opener: anchorItem
        toggleItem: anchorItem
        onAboutToShow: actionMenu.focusedIndex = -1
        Menu {
            id: actionMenu
            focus: true
            items: [
                { label: I18n.tr("Send file"), glyph: "attach_file" },
                { label: I18n.tr("Send song"), glyph: "music_note" }
            ]
            onTriggered: index => {
                sendActions.close();
                if (!root.editable || !mobile.devices.some(d => d.id === picker.target))
                    return;
                if (index === 0) {
                    picker.open();
                } else if (index === 1) {
                    mobile.command(["tune", picker.target], function() {
                        mobile.note = I18n.tr("Tap Play on %1 to pick up the song.").arg(picker.phone);
                    });
                }
            }
        }
    }

    SettingRow {
        id: connection
        property Item settingRow: connection
        width: parent.width
        first: true
        title: I18n.tr("Connect Ryoku Hub")
        detail: mobile.running
            ? I18n.tr("Your phone will see this computer as %1.").arg(mobile.state.name)
            : mobile.enabled ? I18n.tr("The connection service is stopped.")
                             : I18n.tr("Share files, text and desktop controls over your local network or Tailscale.")
        activatable: root.editable
        onActivated: mobile.activate(!mobile.enabled)

        Toggle {
            id: service
            anchors.verticalCenter: parent.verticalCenter
            enabled: root.editable
            checked: mobile.enabled
            Accessible.name: connection.title
            onToggled: {
                const on = checked;
                checked = Qt.binding(() => mobile.enabled);
                mobile.activate(on);
            }
        }
    }

    SettingRow {
        id: route
        width: parent.width
        visible: mobile.running
        title: mobile.network ? I18n.tr("Pairing address") : I18n.tr("No pairing address")
        detail: mobile.network ? mobile.network.host : I18n.tr("Connect to a local network or turn on Tailscale.")
        activatable: networkPicker.visible && networkPicker.enabled
        onActivated: networkPicker.open()

        Picker {
            id: networkPicker
            anchors.verticalCenter: parent.verticalCenter
            visible: mobile.networks.length > 1 && !mobile.link
            width: Math.min(route.width * 0.55, mobile.multiAddress ? Lithic.style.size.settingsControlMax : implicitWidth)
            enabled: root.editable
            options: mobile.networks.map(n => mobile.networkName(n) + (mobile.multiAddress ? " · " + n.host : ""))
            overlayParent: root.hub.overlayItem
            Accessible.name: I18n.tr("Pairing network")
            Binding {
                target: networkPicker
                property: "currentIndex"
                value: mobile.networks.indexOf(mobile.network)
            }
            onActivated: index => {
                if (mobile.networks[index])
                    mobile.selectedHost = mobile.networks[index].host;
            }
            onOptionsChanged: if (opened) close()
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            visible: !!mobile.network && !networkPicker.visible
            text: mobile.network ? mobile.networkName(mobile.network) : ""
        }
        Plaque {
            anchors.verticalCenter: parent.verticalCenter
            visible: !mobile.network
            small: true
            kind: "line"
            text: I18n.tr("Refresh")
            enabled: !mobile.busy
            onClicked: mobile.refresh()
        }
    }

    SettingRow {
        width: parent.width
        visible: mobile.running && !!mobile.network && !mobile.link
        title: I18n.tr("Add a phone")
        detail: mobile.network && mobile.network.kind === "tailscale"
            ? I18n.tr("Connect your phone to the same tailnet.")
            : I18n.tr("Connect your phone to this local network.")

        Plaque {
            anchors.verticalCenter: parent.verticalCenter
            small: true
            text: I18n.tr("Pair phone")
            enabled: mobile.canPair
            busy: mobile.job === "pair"
            onClicked: mobile.pair()
        }
    }

    Loader {
        width: parent.width
        active: !!mobile.link
        visible: active
        sourceComponent: PairCode { store: mobile }
    }

    Repeater {
        model: mobile.devices
        delegate: SettingRow {
            id: phone
            required property var modelData
            width: root.width
            title: modelData.name
            detail: (modelData.active ? I18n.tr("Connected") : I18n.tr("Paired")) + " · " + modelData.id.slice(-6)

            Plaque {
                id: sendButton
                anchors.verticalCenter: parent.verticalCenter
                visible: mobile.running && mobile.state.files === true
                small: true
                kind: "line"
                text: mobile.state.controls ? I18n.tr("Send") : I18n.tr("Send file")
                glyph: mobile.state.controls ? "expand_more" : ""
                accessibleName: I18n.tr("Send to %1").arg(phone.title)
                enabled: root.editable
                busy: (mobile.job === "send" || mobile.job === "tune") && picker.target === phone.modelData.id
                onClicked: {
                    picker.target = phone.modelData.id;
                    picker.phone = phone.title;
                    if (mobile.state.controls) {
                        sendActions.anchorItem = sendButton;
                        sendActions.toggle();
                    } else {
                        picker.open();
                    }
                }
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                small: true
                kind: "dangerLine"
                text: I18n.tr("Unpair")
                accessibleName: I18n.tr("Unpair %1").arg(phone.title)
                enabled: root.editable
                onClicked: {
                    const id = phone.modelData.id;
                    root.hub.confirm({
                        title: I18n.tr("Unpair %1?").arg(phone.title),
                        text: I18n.tr("This phone will lose access until you pair it again."),
                        actionText: I18n.tr("Unpair")
                    }, function() { mobile.command(["revoke", id]); });
                }
            }
        }
    }

    Row {
        width: parent.width
        visible: mobile.error || mobile.note || (mobile.enabled && !mobile.running)
        spacing: LithicTokens.space.s2

        Label {
            width: parent.width - (retry.visible ? retry.width + parent.spacing : 0)
            anchors.verticalCenter: parent.verticalCenter
            text: mobile.error || mobile.note
            typeRole: "detail"
            ink: mobile.error ? Lithic.jasper : Lithic.fg2
            wrapMode: Text.Wrap
        }
        Plaque {
            id: retry
            anchors.verticalCenter: parent.verticalCenter
            visible: !mobile.ready || (mobile.enabled && !mobile.running)
            text: I18n.tr("Retry")
            small: true
            kind: "quiet"
            enabled: !mobile.busy
            onClicked: {
                mobile.error = "";
                if (mobile.ready)
                    mobile.activate(true);
                else
                    mobile.refresh();
            }
        }
    }

    Repeater {
        model: mobile.running ? mobile.devices : []
        delegate: SettingRow {
            id: lockedRow
            required property var modelData
            width: root.width
            readonly property bool allowed: modelData.lockedControls === true
            readonly property bool editable: root.editable && (allowed || mobile.state.controls === true)
            title: I18n.tr("Allow controls while locked: %1").arg(modelData.name + " · " + modelData.id.slice(-6))
            detail: mobile.state.controls !== true ? I18n.tr("Enable Desktop controls first.")
                : I18n.tr("Allow playback, volume and wallpaper controls and show what’s playing while locked. If RyoTunes library sharing is on, this phone can also browse shared music. It cannot unlock this computer.")
            activatable: editable
            onActivated: mobile.setLockedControls(modelData.id, !allowed)

            Toggle {
                anchors.verticalCenter: parent.verticalCenter
                enabled: lockedRow.editable
                checked: lockedRow.allowed
                Accessible.name: lockedRow.title
                onToggled: {
                    const on = checked;
                    checked = Qt.binding(() => lockedRow.allowed);
                    mobile.setLockedControls(lockedRow.modelData.id, on);
                }
            }
        }
    }

    Repeater {
        model: mobile.running ? [
            { key: "preview", title: I18n.tr("Desktop preview"), detail: I18n.tr("Show your wallpaper, CPU, memory and disk usage on paired phones.") },
            { key: "clipboard", title: I18n.tr("Clipboard"), detail: I18n.tr("Let paired phones read and replace copied text.") },
            { key: "files", title: I18n.tr("File sharing"), detail: I18n.tr("Incoming files go to Downloads/Ryoku Hub.") },
            { key: "music", title: I18n.tr("RyoTunes library"), detail: I18n.tr("Share liked songs, playlists, downloads and live audio levels. Turn on Desktop controls to play songs from your phone.") },
            { key: "controls", title: I18n.tr("Desktop controls"), detail: I18n.tr("Control music, adjust volume, change wallpaper and lock the screen.") }
        ] : []

        delegate: SettingRow {
            id: permission
            required property var modelData
            width: root.width
            title: modelData.title
            detail: modelData.detail
            activatable: root.editable
            onActivated: setAllowed(!allowed)
            readonly property bool allowed: mobile.state[modelData.key] === true
            function setAllowed(on) {
                mobile.command(["allow", modelData.key, on ? "on" : "off"]);
            }
            Toggle {
                anchors.verticalCenter: parent.verticalCenter
                enabled: root.editable
                checked: permission.allowed
                Accessible.name: permission.title
                onToggled: {
                    const on = checked;
                    checked = Qt.binding(() => permission.allowed);
                    permission.setAllowed(on);
                }
            }
        }
    }
}
