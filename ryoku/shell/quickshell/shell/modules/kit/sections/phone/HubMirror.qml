pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root

    required property var panel
    readonly property real s: panel.s
    property var tools: ({})
    property string error: ""
    property string job: ""
    property string target: ""
    property bool paired: false
    readonly property bool desktop: direction.currentIndex === 1
    readonly property bool ready: !!tools.adb && !!tools.scrcpy
    readonly property bool busy: !!job
    readonly property bool pairing: mode.currentIndex === 0
    readonly property bool ownsText: !desktop && (address.activeFocus || code.activeFocus)
    readonly property bool canSubmit: ready && !busy && address.text.trim().length > 0 && (!pairing || code.acceptableInput)
    spacing: LithicTokens.space.s4 * s

    function run(task, value) {
        if (busy || !visible) return;
        job = task;
        target = value || "";
        error = "";
        proc.command = ["ryoku-hub", "mobile", "mirror", task].concat(target ? [target] : []);
        proc.running = true;
    }
    function submit() {
        if (canSubmit) run(pairing ? "pair" : "connect", address.text.trim());
    }
    function changeMode() {
        code.clear();
        code.revealed = false;
        address.clear();
        if (visible) address.forceActiveFocus();
    }
    function refresh() {
        if (visible && !busy) run("devices");
    }
    function reset() {
        error = "";
        code.clear();
        code.revealed = false;
        address.clear();
        direction.currentIndex = 0
        mode.currentIndex = 0;
        paired = false;
        tools = ({});
    }
    onVisibleChanged: {
        if (visible) {
            enter.play();
            run("status");
        } else reset();
    }
    Component.onCompleted: if (visible) run("status")
    Reveal { id: enter; item: root }

    Process {
        id: proc
        environment: Spawn.env
        stdinEnabled: true
        stdout: StdioCollector { id: output }
        stderr: StdioCollector { id: errors }
        onStarted: {
            if (root.job === "pair") {
                write(code.text + "\n");
                code.clear();
                code.revealed = false;
            }
        }
        onExited: result => {
            const task = root.job;
            root.job = "";
            if (!root.visible) return;
            try {
                if (result !== 0) throw new Error();
                const data = JSON.parse(output.text);
                if (task === "start") {
                    root.panel.closeRequested();
                } else if (task === "status" || task === "devices") {
                    root.tools = data;
                    if (task === "status" && root.ready) Qt.callLater(root.refresh);
                } else {
                    if (task === "pair") {
                        root.paired = true;
                        mode.currentIndex = 1;
                        root.changeMode();
                    } else root.panel.hud(I18n.tr("Android connected"));
                    Qt.callLater(root.refresh);
                }
            } catch (err) {
                root.error = root.panel.store.failure(errors.text);
            }
        }
    }

    RowLayout {
        width: parent.width
        IconPlaque {
            kind: "quiet"
            glyph: "arrow_back"
            accessibleName: I18n.tr("Back to Phone")
            onClicked: root.panel.act("back")
        }
        Label { Layout.fillWidth: true; text: I18n.tr("Mirror screen"); typeRole: "sentence" }
        Plaque {
            visible: !root.desktop
            text: I18n.tr("Refresh")
            glyph: "refresh"
            kind: "line"
            enabled: !root.busy
            busy: root.job === "devices" || root.job === "status"
            onClicked: root.run("status")
        }
    }
    Segmented {
        id: direction
        width: parent.width
        model: [I18n.tr("Phone to desktop"), I18n.tr("Desktop to phone")]
        accessibleName: I18n.tr("Mirror direction")
        enabled: !root.busy
        onActivated: code.clear()
    }
    GridLayout {
        visible: root.desktop
        width: parent.width
        columns: width < 730 * root.s ? 1 : 2
        uniformCellWidths: true
        columnSpacing: LithicTokens.space.s6 * root.s
        rowSpacing: columnSpacing
        Column {
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
            spacing: LithicTokens.space.s3 * root.s
            Glyph { name: "desktop_windows"; size: 42; ink: Lithic.sel }
            Label {
                width: parent.width
                typeRole: "sentence"
                wrapMode: Text.Wrap
                text: I18n.tr("Use Ryoku on your phone")
            }
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                text: I18n.tr("Open Remote → Mirror screen in Ryoku Hub. Choose Desktop to phone and start a session. Pick a display here to start sharing.")
            }
            Label {
                width: parent.width
                typeRole: "detail"
                wrapMode: Text.Wrap
                text: I18n.tr("Pair over LAN or Tailscale. Lock the desktop or turn off Share desktop to stop the video.")
            }
        }
        HubAccess {
            panel: root.panel
            screenOnly: true
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
        }
    }
    Label {
        visible: !root.desktop
        width: parent.width
        wrapMode: Text.Wrap
        text: I18n.tr("Choose the Android device you want to control with scrcpy. Android asks for debugging access separately from Hub pairing.")
    }
    Label {
        visible: !root.desktop && !!root.error
        width: parent.width
        wrapMode: Text.Wrap
        text: root.error
        ink: Lithic.jasper
    }
    Slab {
        visible: !root.desktop && !root.ready && root.tools.adb !== undefined
        width: parent.width
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                text: !root.tools.adb ? I18n.tr("Install Android Platform Tools and scrcpy, then refresh this page.") : I18n.tr("Install scrcpy on this computer, then refresh this page.")
            }
            Plaque {
                text: I18n.tr("Installation guide")
                glyph: "open_in_new"
                onClicked: {
                    Spawn.run(["xdg-open", "https://github.com/Genymobile/scrcpy/blob/master/doc/linux.md"]);
                    root.panel.closeRequested();
                }
            }
        }
    }
    GridLayout {
        id: split
        width: parent.width
        visible: !root.desktop && root.ready
        columns: width > 765 * root.s ? 2 : 1
        uniformCellWidths: true
        columnSpacing: LithicTokens.space.s5 * root.s
        rowSpacing: columnSpacing
        Column {
            Layout.alignment: Qt.AlignTop
            Layout.fillWidth: true
            spacing: LithicTokens.space.s3 * root.s
            Label { typeRole: "section"; text: I18n.tr("Android devices") }
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                typeRole: "detail"
                text: I18n.tr("For USB, turn on USB debugging in Developer options, plug in the phone and approve this computer. Then refresh.")
            }
            Slab {
                width: parent.width
                visible: (root.tools.devices || []).length > 0
                Column {
                    width: parent.width
                    Repeater {
                        model: root.tools.devices || []
                        delegate: SettingRow {
                            id: row
                            required property var modelData
                            required property int index
                            width: parent.width
                            first: index === 0
                            title: modelData.model || I18n.tr("Android")
                            detail: modelData.serial
                            unavailable: modelData.state === "device" ? ""
                                : modelData.state === "unauthorized" ? I18n.tr("Approve debugging on the phone and refresh.")
                                : modelData.state === "offline" ? I18n.tr("Reconnect this device and refresh.")
                                : I18n.tr("Check your USB device permissions.")
                            Plaque {
                                anchors.verticalCenter: parent.verticalCenter
                                small: true
                                text: I18n.tr("Mirror")
                                glyph: "cast"
                                accessibleName: I18n.tr("Mirror %1").arg(row.title)
                                enabled: !root.busy && row.modelData.state === "device"
                                busy: root.job === "start" && root.target === row.modelData.serial
                                onClicked: root.run("start", row.modelData.serial)
                            }
                        }
                    }
                }
            }
            Empty {
                visible: !(root.tools.devices || []).length && !root.busy
                width: parent.width
                glyph: "usb"
                title: I18n.tr("No Android device yet")
                body: I18n.tr("Connect by USB or set up wireless debugging.")
            }
        }
        Column {
            Layout.alignment: Qt.AlignTop
            Layout.fillWidth: true
            spacing: LithicTokens.space.s3 * root.s
            Label { typeRole: "section"; text: I18n.tr("Wireless debugging") }
            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s3 * root.s
                    Segmented {
                        id: mode
                        width: parent.width
                        model: [I18n.tr("Pair"), I18n.tr("Connect")]
                        accessibleName: I18n.tr("Wireless debugging step")
                        enabled: !root.busy
                        onActivated: root.changeMode()
                    }
                    Label {
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: root.pairing
                            ? I18n.tr("On the same Wi-Fi, open Developer options → Wireless debugging → Pair device with pairing code on Android 11 or later.")
                            : root.paired ? I18n.tr("Paired. If your phone is missing from the list, enter the IP address and port on the main Wireless debugging screen. The pairing port is different.")
                            : I18n.tr("Already paired? Use the IP address and port on the main Wireless debugging screen.")
                    }
                    TextField {
                        id: address
                        width: parent.width
                        label: root.pairing ? I18n.tr("Pairing address") : I18n.tr("Connection address")
                        placeholderText: I18n.tr("IP address:port")
                        enabled: !root.busy
                        maximumLength: 21
                        onAccepted: {
                            if (root.pairing) code.forceActiveFocus();
                            else root.submit();
                        }
                    }
                    RowLayout {
                        width: parent.width
                        spacing: LithicTokens.space.s3 * root.s
                        TextField {
                            id: code
                            visible: root.pairing
                            Layout.fillWidth: true
                            enabled: !root.busy
                            secret: true
                            label: I18n.tr("Six-digit code")
                            maximumLength: 6
                            validator: RegularExpressionValidator { regularExpression: /[0-9]{6}/ }
                            inputMethodHints: Qt.ImhDigitsOnly | Qt.ImhSensitiveData
                            onAccepted: root.submit()
                        }
                        Plaque {
                            Layout.alignment: Qt.AlignBottom
                            text: root.pairing ? I18n.tr("Pair") : I18n.tr("Connect")
                            busy: root.job === "pair" || root.job === "connect"
                            enabled: root.canSubmit
                            onClicked: root.submit()
                        }
                    }
                }
            }
            Label {
                width: parent.width
                typeRole: "detail"
                wrapMode: Text.Wrap
                text: I18n.tr("Use a trusted Wi-Fi network. Turn off debugging when you finish. Shizuku is optional for clipboard sync.")
            }
        }
    }
}
