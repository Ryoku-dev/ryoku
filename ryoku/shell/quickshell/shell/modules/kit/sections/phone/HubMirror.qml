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
    readonly property var phone: panel.store.device
    readonly property string phoneId: phone?.id || ""
    readonly property var peer: tools.peer || ({})
    readonly property bool ready: !!tools.adb && !!tools.scrcpy
    readonly property bool desktop: direction.currentIndex === 1
    readonly property var session: panel.store.state.screenSession || ({})
    readonly property string phase: session.phase || ""
    readonly property bool fromPhone: phase === "invited" || phase === "casting"
    readonly property bool active: !!phase && phase !== "failed"
    readonly property bool streaming: phase === "casting" || phase === "streaming"
    readonly property bool allowed: desktop ? panel.store.state.screen === true : phone?.mirror === true
    readonly property string name: (panel.store.devices.find(d => d.id === session.phoneId) || phone)?.name || I18n.tr("your phone")
    property bool advanced: false
    readonly property bool controls: !desktop && (!phone || advanced) && !active
    readonly property bool authorized: peer.state === "ready"
    readonly property bool waiting: !!paired && paired === peer.pair && !authorized
    readonly property bool available: peer.state === "available"
    readonly property bool busy: !!job
    readonly property bool pairing: manual ? mode.currentIndex === 1 : asking || (!waiting && peer.state === "pairing")
    readonly property string endpoint: manual ? address.text.trim() : peer.pair || ""
    readonly property bool ownsText: !desktop && (address.activeFocus || code.activeFocus)
    readonly property bool canSubmit: ready && !busy && !!endpoint && (!pairing || code.acceptableInput)
    readonly property var others: (tools.devices || []).filter(d => d.serial !== peer.device?.serial)
    property var tools: ({})
    property string error: ""
    property string job: ""
    property string target: ""
    property string paired: ""
    property bool asking: false
    property bool manual: false
    spacing: LithicTokens.space.s4 * s

    function share() {
        if (active) {
            panel.store.command(["screen", "stop", session.phoneId]);
        } else if (desktop) {
            panel.store.run("screen", ["ryoku-hub", "mobile", "screen", "choose", phoneId],
                () => panel.closeRequested());
        } else {
            panel.store.command(["screen", "invite", phoneId]);
        }
    }
    function guidance() {
        if (waiting) return I18n.tr("Paired. Waiting for Android to connect…");
        if (authorized) return I18n.tr("Ready to mirror over Wi-Fi");
        if (available) return I18n.tr("Wireless debugging detected");
        if (peer.state === "pairing") return I18n.tr("Pairing code requested");
        if (peer.state === "unauthorized") return I18n.tr("Approve debugging on this phone to continue.");
        if (peer.state === "offline") return I18n.tr("Android is offline. Reconnect the phone to Wi-Fi.");
        if (peer.state === "ambiguous") return I18n.tr("Several debugging ports match. Choose Manual setup.");
        if (!peer.host) return I18n.tr("Open Ryoku Hub on the same Wi-Fi to find this phone.");
        return I18n.tr("Hub is connected. Android hasn’t announced its debugging port.");
    }
    function run(task, value) {
        if (busy || !visible) return;
        job = task;
        target = value;
        error = "";
        proc.command = ["ryoku-hub", "mobile", "mirror", task, value];
        proc.running = true;
    }
    function submit() {
        if (canSubmit) run(pairing ? "pair" : "connect", endpoint);
    }
    function changeMode() {
        code.clear();
        code.revealed = false;
        address.text = (pairing ? peer.pair : peer.connect) || (peer.host ? peer.host + ":" : "");
        if (manual && visible) address.forceActiveFocus();
    }
    function refresh() {
        if (!visible || !controls || busy || poll.running) return;
        poll.phone = phoneId;
        poll.command = ["ryoku-hub", "mobile", "mirror", "devices"].concat(phoneId ? [phoneId] : []);
        poll.running = true;
    }
    function clearForm() {
        asking = false;
        manual = false;
        address.clear();
        code.clear();
        code.revealed = false;
    }
    function reset() {
        error = "";
        advanced = false;
        clearForm();
        paired = "";
        tools = ({});
        if (visible) Qt.callLater(refresh);
    }
    onPhaseChanged: {
        if (!visible || !panel.store.ready) return;
        if (phase === "choosing" || phase === "casting") panel.closeRequested();
    }
    onControlsChanged: {
        if (controls) Qt.callLater(refresh);
        else clearForm();
    }
    onPhoneIdChanged: if (visible) reset()
    onVisibleChanged: {
        if (visible) {
            direction.currentIndex = active ? (fromPhone ? 0 : 1) : (phone && !phone.mirror && panel.store.state.screen ? 1 : 0);
            enter.play();
            refresh();
        } else {
            direction.currentIndex = 0;
            reset();
        }
    }
    Component.onCompleted: refresh()
    Reveal { id: enter; item: root }

    Timer {
        interval: 3000
        running: root.visible && root.controls && root.ready && !root.busy
        repeat: true
        onTriggered: root.refresh()
    }
    Process {
        id: poll
        property string phone
        environment: Spawn.env
        stdout: StdioCollector { id: result }
        stderr: StdioCollector { id: problem }
        onExited: status => {
            if (!root.visible || root.busy || !root.controls) return;
            if (phone !== root.phoneId) { Qt.callLater(root.refresh); return; }
            try {
                if (status !== 0) throw new Error();
                const next = JSON.parse(result.text);
                if (root.peer.pair !== next.peer?.pair && !root.manual) code.clear();
                if (JSON.stringify(next) !== JSON.stringify(root.tools)) root.tools = next;
                if (root.authorized) root.asking = false;
                if (root.paired !== root.peer.pair) root.paired = "";
            } catch (err) {
                root.error = root.panel.store.failure(problem.text);
                root.tools = ({});
            }
        }
    }
    Process {
        id: proc
        environment: Spawn.env
        stdinEnabled: true
        stderr: StdioCollector { id: errors }
        onStarted: {
            if (root.job === "pair") {
                write(code.text + "\n");
                code.clear();
                code.revealed = false;
            }
        }
        onExited: status => {
            const task = root.job;
            root.job = "";
            if (!root.visible) return;
            if (status !== 0) {
                root.error = root.panel.store.failure(errors.text);
                if (task === "open" && !root.authorized) root.asking = true;
            } else if (task === "start" || task === "open") {
                root.panel.closeRequested();
                return;
            } else {
                if (task === "pair") root.paired = root.target;
                root.clearForm();
                root.panel.hud(task === "pair" ? I18n.tr("Android paired") : I18n.tr("Android connected"));
            }
            Qt.callLater(root.refresh);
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
            visible: root.controls
            text: I18n.tr("Refresh")
            glyph: "refresh"
            kind: "line"
            enabled: !root.busy
            busy: poll.running && !root.ready
            onClicked: { root.error = ""; root.refresh(); }
        }
    }
    Segmented {
        id: direction
        width: parent.width
        model: [I18n.tr("Phone to desktop"), I18n.tr("Desktop to phone")]
        accessibleName: I18n.tr("Mirror direction")
        enabled: !root.busy
        onActivated: { root.clearForm(); root.refresh(); }
    }
    GridLayout {
        visible: !!root.phone || root.desktop
        width: parent.width
        columns: width < 730 * root.s ? 1 : 2
        uniformCellWidths: true
        columnSpacing: LithicTokens.space.s5 * root.s
        rowSpacing: columnSpacing
        Column {
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
            spacing: LithicTokens.space.s3 * root.s
            Label {
                typeRole: "section"
                text: root.active ? I18n.tr("Current session") : I18n.tr("Screen sharing")
            }
            Slab {
                width: parent.width
                tone: root.streaming ? "jade" : ""
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s3 * root.s
                    RowLayout {
                        width: parent.width
                        spacing: LithicTokens.space.s3 * root.s
                        Glyph {
                            name: root.streaming ? "cast_connected" : root.desktop ? "desktop_windows" : "smartphone"
                            ink: root.streaming ? Lithic.jade : Lithic.sel
                            size: 36
                        }
                        Label {
                            Layout.fillWidth: true
                            typeRole: "sentence"
                            wrapMode: Text.Wrap
                            text: {
                                if (!root.phone) return I18n.tr("Pair a phone first");
                                switch (root.phase) {
                                case "invited": return I18n.tr("Waiting for %1").arg(root.name);
                                case "casting": return I18n.tr("Viewing %1").arg(root.name);
                                case "choosing": return I18n.tr("Choose a display");
                                case "ready": return I18n.tr("Ready for %1").arg(root.name);
                                case "streaming": return I18n.tr("Sharing with %1").arg(root.name);
                                }
                                return root.desktop ? I18n.tr("Share with %1").arg(root.phone.name) : I18n.tr("View %1 here").arg(root.phone.name);
                            }
                        }
                    }
                    Label {
                        width: parent.width
                        wrapMode: Text.Wrap
                        ink: root.phase === "failed" && root.desktop ? Lithic.jasper : Lithic.fg2
                        text: {
                            if (!root.phone) return I18n.tr("Go back to Phone and scan the pairing code in Hub.");
                            switch (root.phase) {
                            case "invited": return I18n.tr("Open Hub on your phone and choose what to show. This request expires after a minute.");
                            case "casting": return I18n.tr("View only. Close the phone window to stop.");
                            case "choosing": return I18n.tr("Select a display in the window that opened on Ryoku.");
                            case "ready": return I18n.tr("Tap View desktop in Hub within one minute.");
                            case "streaming": return I18n.tr("Only the selected display is visible. Locking Ryoku ends the session.");
                            case "failed": if (root.desktop) return root.session.error;
                            }
                            if (!root.allowed) return root.desktop ? I18n.tr("Turn on Share desktop to choose a display.") : I18n.tr("Turn on Mirror phone to request a screen from this device.");
                            return root.desktop ? I18n.tr("Choose one display, then tap View desktop in Hub.") : I18n.tr("Open Hub on your phone to share an app or your screen. No debugging required.");
                        }
                    }
                    Plaque {
                        visible: root.active || (!!root.phone && root.allowed)
                        width: parent.width
                        glyph: root.active ? "close" : root.desktop ? "desktop_windows" : "cast"
                        text: root.streaming ? I18n.tr("Stop sharing") : root.active ? I18n.tr("Cancel")
                            : root.desktop ? I18n.tr("Choose display") : I18n.tr("Ask phone to share")
                        busy: root.panel.store.job === "screen"
                        enabled: root.panel.store.running && !root.panel.store.busy
                        onClicked: root.share()
                    }
                }
            }
        }
        HubAccess {
            visible: !!root.phone
            panel: root.panel
            screenOnly: root.desktop
            mirrorOnly: !root.desktop
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
        }
    }
    Plaque {
        visible: !root.desktop && !!root.phone && !root.active
        text: root.advanced ? I18n.tr("Hide control options") : I18n.tr("Control phone with scrcpy")
        glyph: root.advanced ? "expand_less" : "mouse"
        kind: "line"
        enabled: !root.busy
        onClicked: root.advanced = !root.advanced
    }
    Label {
        visible: !!root.panel.store.error
        width: parent.width
        wrapMode: Text.Wrap
        text: root.panel.store.error
        ink: Lithic.jasper
    }
    Label {
        visible: root.controls && !!root.error
        width: parent.width
        wrapMode: Text.Wrap
        text: root.error
        ink: Lithic.jasper
    }
    Slab {
        visible: root.controls && !root.ready && root.tools.adb !== undefined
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
        visible: root.controls && root.ready
        width: parent.width
        columns: root.phone && width > 765 * root.s ? 2 : 1
        uniformCellWidths: true
        columnSpacing: LithicTokens.space.s5 * root.s
        rowSpacing: columnSpacing
        Column {
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
            spacing: LithicTokens.space.s3 * root.s
            Label { typeRole: "section"; text: I18n.tr("Wireless debugging") }
            Slab {
                visible: !!root.phone
                width: parent.width
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s3 * root.s
                    RowLayout {
                        width: parent.width
                        spacing: LithicTokens.space.s3 * root.s
                        Glyph {
                            name: root.authorized ? "cast_connected" : "smartphone"
                            size: 34
                            ink: root.authorized ? Lithic.jade : Lithic.sel
                        }
                        Column {
                            Layout.fillWidth: true
                            spacing: LithicTokens.space.s1 * root.s
                            Label {
                                width: parent.width
                                typeRole: "sentence"
                                elide: Text.ElideRight
                                text: root.phone?.name || ""
                            }
                            Label {
                                width: parent.width
                                typeRole: "detail"
                                text: root.guidance()
                                wrapMode: Text.Wrap
                            }
                        }
                    }
                    Plaque {
                        visible: (root.authorized || root.available) && !root.manual && !root.asking
                        width: parent.width
                        glyph: "cast"
                        text: root.authorized ? I18n.tr("Mirror phone") : I18n.tr("Connect and mirror")
                        enabled: !root.busy
                        busy: root.job === "open"
                        onClicked: root.run("open", root.phoneId)
                    }
                }
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Plaque {
                    visible: !!root.peer.host && !root.authorized && !root.manual && root.peer.state !== "pairing"
                    glyph: "pin"
                    kind: "tonal"
                    enabled: !root.busy
                    text: root.asking ? I18n.tr("Cancel") : I18n.tr("Pair with code")
                    onClicked: {
                        root.asking = !root.asking;
                        root.error = "";
                        code.clear();
                        root.refresh();
                    }
                }
                Plaque {
                    glyph: root.manual ? "expand_less" : "tune"
                    kind: "line"
                    enabled: !root.busy
                    text: root.manual ? I18n.tr("Close setup") : I18n.tr("Manual setup")
                    onClicked: {
                        root.error = "";
                        if (root.manual) {
                            root.clearForm();
                        } else {
                            mode.currentIndex = root.pairing ? 1 : 0;
                            root.manual = true;
                            root.changeMode();
                        }
                    }
                }
            }
            Label {
                visible: !root.manual && !root.authorized && !root.pairing && !root.waiting
                width: parent.width
                typeRole: "detail"
                wrapMode: Text.Wrap
                text: root.available
                    ? I18n.tr("First time mirroring? Android needs a separate pairing code.")
                    : I18n.tr("Already paired with Android? Use Manual setup if this network blocks discovery.")
            }
            Slab {
                visible: root.manual || root.pairing
                width: parent.width
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s3 * root.s
                    Segmented {
                        id: mode
                        visible: root.manual
                        width: parent.width
                        model: [I18n.tr("Connect"), I18n.tr("Pair with code")]
                        accessibleName: I18n.tr("Wireless debugging step")
                        enabled: !root.busy
                        onActivated: root.changeMode()
                    }
                    Label {
                        width: parent.width
                        wrapMode: Text.Wrap
                        text: !root.pairing ? I18n.tr("Use the address and port on Android’s Wireless debugging screen.")
                            : root.manual ? I18n.tr("Use the pairing address and code from Pair device with pairing code.")
                            : root.peer.pair ? I18n.tr("Enter the six digits shown on %1.").arg(root.phone?.name || "")
                            : I18n.tr("On Android, open Wireless debugging → Pair device with pairing code. Waiting for the pairing screen…")
                    }
                    TextField {
                        id: address
                        visible: root.manual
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
                        visible: root.manual || !!root.peer.pair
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
        }
        Column {
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignTop
            spacing: LithicTokens.space.s3 * root.s
            Label { typeRole: "section"; text: I18n.tr("USB and other devices") }
            Slab {
                width: parent.width
                visible: root.others.length > 0
                Column {
                    width: parent.width
                    Repeater {
                        model: root.others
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
            Label {
                visible: !root.others.length
                width: parent.width
                wrapMode: Text.Wrap
                typeRole: "detail"
                text: I18n.tr("For a wired connection, plug in the phone and approve USB debugging. It will appear here.")
            }
        }
    }
}
