import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui as RU
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/network"
import "../components/wifi"
import "../schema/vpn.js" as Schema

// the saved WireGuard tunnels and the VPN profiles NetworkManager holds, switched through the shell
// daemon (the same calls the bar's VPN menus make). A tunnel imports from a .conf and opens its
// settings under its row; other VPN types are added with their own plugin
Item {
    id: root

    required property var hub
    property string pendingRow: ""

    // the connection whose switch is running, "import" while a .conf loads
    property string busyUuid: ""
    property var errors: ({})
    // the tunnel or profile whose settings are open under its row
    property string openUuid: ""

    // rows by uuid: only a change in which connections exist rebuilds them, so an open panel survives
    // every frame NetworkManager sends
    property var wgIds: []
    property var vpnIds: []
    function syncIds() {
        var wg = NetworkLink.wireguard.map(c => c.uuid);
        if (wg.join("\n") !== root.wgIds.join("\n"))
            root.wgIds = wg;
        var vpn = NetworkLink.vpn.map(c => c.uuid);
        if (vpn.join("\n") !== root.vpnIds.join("\n"))
            root.vpnIds = vpn;
    }
    Component.onCompleted: {
        root.syncIds();
        warpRead.running = true;
        tailscaleRead.running = true;
    }
    Connections {
        target: NetworkLink
        function onWireguardChanged() { root.syncIds(); }
        function onVpnChanged() { root.syncIds(); }
    }

    // Cloudflare's client keeps its own tunnel outside NetworkManager; empty while it is not installed
    property string warpStatus: ""
    readonly property bool warpOn: /^Connect(ed|ing)/.test(root.warpStatus)

    function setWarp(on) {
        root.setError("warp", "");
        warpSwitch.command = ["warp-cli", on ? "connect" : "disconnect"];
        warpSwitch.running = true;
    }

    Process {
        id: warpRead
        command: ["sh", "-c", "command -v warp-cli >/dev/null && exec warp-cli status 2>&1"]
        stdout: StdioCollector {
            onStreamFinished: {
                var lines = this.text.trim().split("\n");
                root.warpStatus = (lines.find(l => l.indexOf("Status update:") === 0) || lines[0]).replace(/^Status update:\s*/, "");
            }
        }
    }

    Process {
        id: warpSwitch
        stderr: StdioCollector { id: warpProblem }
        onExited: code => {
            if (code !== 0)
                root.setError("warp", warpProblem.text.trim().split("\n").pop() || I18n.tr("The VPN change failed."));
            warpRead.running = true;
        }
    }

    Timer {
        interval: 3000
        repeat: true
        running: root.visible && root.warpStatus !== "" && !warpSwitch.running
        onTriggered: warpRead.running = true
    }

    onVisibleChanged: {
        if (!root.visible)
            return;
        warpRead.running = true;
        root.tailscaleRefused = false;
        root.setError("tailscale", "");
        tailscaleRead.running = true;
    }

    // Tailscale also runs outside NetworkManager: "" until the first read, Missing without its
    // program, Unavailable while its service is off, else the state it reports
    property string tailscaleState: ""
    // it only lets root or its operator switch it; set up makes this account the operator
    property bool tailscaleRefused: false
    readonly property bool tailscaleNeedsSetup: root.tailscaleRefused
        || ["Missing", "Unavailable", "NeedsLogin"].includes(root.tailscaleState)
    // switched on, connected or not: offline it stays Starting
    readonly property bool tailscaleOn: ["Running", "Starting", "NeedsMachineAuth"].includes(root.tailscaleState)
    readonly property bool tailscaleSignedIn: !root.tailscaleRefused && (root.tailscaleOn || root.tailscaleState === "Stopped")

    function tailscaleDetail() {
        switch (root.tailscaleState) {
        case "Missing": return I18n.tr("Connects your devices over a private network. Installing it opens a terminal and asks for your password.");
        case "Unavailable": return I18n.tr("The Tailscale service is not running. Starting it opens a terminal and asks for your password.");
        case "NeedsLogin": return I18n.tr("Not signed in. A terminal asks for your password, then shows the link to sign in.");
        case "NeedsMachineAuth": return I18n.tr("Waiting for an admin of your Tailscale network to approve this computer");
        case "Starting": return I18n.tr("Connecting…");
        case "Running": return I18n.tr("Connected");
        case "Stopped": return I18n.tr("Off");
        }
        return I18n.tr("Checking…");
    }

    function tailscaleStep() {
        switch (root.tailscaleState) {
        case "Missing": return I18n.tr("Install");
        case "Unavailable": return I18n.tr("Start service");
        case "NeedsLogin": return I18n.tr("Sign in");
        }
        return I18n.tr("Allow");
    }

    // every step is safe to repeat, so each button runs whichever of them are left. Signed in
    // already, it stays on or off as it was. Nothing waits for the terminal: then closing Settings
    // would end it, in the middle of an install too
    function setUpTailscale() {
        root.setError("tailscale", "");
        root.tailscaleRefused = false;
        tailscaleOpening.restart();
        root.hub.runInTerminal("{ command -v tailscale >/dev/null || sudo ryoku-host pkg install tailscale; }"
            + " && sudo ryoku-host svc --system enable --now tailscaled"
            + " && sudo tailscale set --operator=\"$(id -un)\""
            + " && { tailscale status --json | grep -qE '\"BackendState\": *\"(Running|Starting|Stopped)\"' || tailscale up; }",
            "dev.ryoku.tailscale");
    }

    // a second click would open a second terminal
    Timer {
        id: tailscaleOpening
        interval: 3000
    }

    function runTailscale(verb) {
        root.setError("tailscale", "");
        // `up` waits for ever while offline or once the sign-in expired; the read after it tells which
        tailscaleSwitch.command = ["timeout", "20", "tailscale", verb];
        tailscaleSwitch.running = true;
    }

    function signOutTailscale() {
        root.hub.confirm({
            title: I18n.tr("Sign out of Tailscale?"),
            text: I18n.tr("This computer leaves your Tailscale network until you sign in again."),
            actionText: I18n.tr("Sign out")
        }, () => {
            root.openUuid = "";
            root.runTailscale("logout");
        });
    }

    Process {
        id: tailscaleRead
        command: ["sh", "-c", "command -v tailscale >/dev/null || exit 127; exec tailscale status --json"]
        stdout: StdioCollector { id: tailscaleStatus }
        onExited: code => {
            if (code !== 0) {
                root.tailscaleState = code === 127 ? "Missing" : "Unavailable";
                return;
            }
            try {
                root.tailscaleState = JSON.parse(tailscaleStatus.text).BackendState || "";
            } catch (e) {
                root.tailscaleState = "Unavailable";
            }
        }
    }

    Process {
        id: tailscaleSwitch
        stderr: StdioCollector { id: tailscaleProblem }
        onExited: code => {
            if (code !== 0 && !(code === 124 && tailscaleSwitch.command[3] === "up")) {
                root.tailscaleRefused = /access denied|operator/i.test(tailscaleProblem.text);
                root.setError("tailscale", root.tailscaleRefused
                    ? I18n.tr("Your account is not allowed to control Tailscale yet. Allowing it asks for your password.")
                    : tailscaleProblem.text.trim().split("\n")[0] || I18n.tr("The VPN change failed."));
            }
            tailscaleRead.running = true;
        }
    }

    Timer {
        interval: 3000
        repeat: true
        running: root.visible && !tailscaleSwitch.running
        onTriggered: tailscaleRead.running = true
    }

    readonly property var schema: ({
        title: Schema.title,
        lead: Schema.lead,
        sections: Schema.sections,
        related: Schema.related,
        rows: []
    })

    readonly property string stateLine: {
        if (!NetworkLink.ready)
            return "";
        var all = NetworkLink.wireguard.concat(NetworkLink.vpn);
        if (all.length === 0)
            return I18n.tr("No tunnels or profiles yet");
        var live = all.filter(c => c.active === true);
        if (live.length === 0)
            return I18n.tr("No VPN is on");
        return live.length === 1 ? I18n.tr("%1 is on").arg(live[0].name) : I18n.tr("%1 connections are on").arg(live.length);
    }

    function wgOf(uuid) {
        return NetworkLink.wireguard.find(c => c.uuid === uuid) || null;
    }

    function vpnOf(uuid) {
        return NetworkLink.vpn.find(c => c.uuid === uuid) || null;
    }

    function setError(key, message) {
        var next = Object.assign({}, root.errors);
        if (message)
            next[key] = message;
        else
            delete next[key];
        root.errors = next;
    }

    function done(key, fallback) {
        return function (ok, error) {
            root.busyUuid = "";
            if (!ok)
                root.setError(key, error || fallback);
        };
    }

    function setWireguard(uuid, on) {
        root.busyUuid = uuid;
        root.setError(uuid, "");
        NetworkLink.wireguardSet(uuid, on, root.done(uuid, I18n.tr("The VPN change failed.")));
    }

    function setVpn(uuid, on) {
        root.busyUuid = uuid;
        root.setError(uuid, "");
        NetworkLink.vpnSet(uuid, on, root.done(uuid, I18n.tr("The VPN change failed.")));
    }

    function toggleOpen(uuid) {
        root.openUuid = root.openUuid === uuid ? "" : uuid;
    }

    function connectionDetail(c, kind) {
        var parts = [kind];
        if (c.connecting)
            parts.push(I18n.tr("Connecting…"));
        else if (c.active)
            parts.push(c.ip4 || I18n.tr("Connected"));
        else
            parts.push(I18n.tr("Off"));
        if (c.autoconnect)
            parts.push(I18n.tr("auto-connect"));
        return parts.filter(p => !!p).join(" \u00b7 ");
    }

    // a landing waits for its row, which needs the connections read
    function landable(rowId) {
        return page.layout.length > 0 && (!!page.rowItems[rowId] || root.isSectionLink(rowId))
            && (NetworkLink.ready || NetworkLink.unavailable !== "" && focusRetry.tries >= 5);
    }

    function isSectionLink(id) {
        return !Schema.rows.some(r => r.id === id) && Schema.sections.some(s => s.id === id);
    }

    function focusRow(rowId) {
        if (!rowId)
            return;
        if (rowId !== root.pendingRow)
            focusRetry.tries = 0;
        if (!root.landable(rowId) && focusRetry.tries < 30) {
            root.pendingRow = rowId;
            focusRetry.tries++;
            focusRetry.restart();
            return;
        }
        root.pendingRow = "";
        if (root.isSectionLink(rowId)) {
            page.focusRow(rowId);
            return;
        }
        if (page.rowItems[rowId])
            page.land(rowId);
        else
            page.chooseSection(0);
    }

    Timer {
        id: focusRetry
        property int tries: 0
        interval: 100
        onTriggered: root.focusRow(root.pendingRow)
    }

    RU.FileDialogHost {
        id: picker
        title: I18n.tr("Import a WireGuard tunnel")
        nameFilters: [I18n.tr("WireGuard configuration") + " (*.conf)", I18n.tr("All files") + " (*)"]
        onAccepted: {
            var path = decodeURIComponent(String(picker.selectedFile).replace(/^file:\/\//, ""));
            root.busyUuid = "import";
            root.setError("import", "");
            NetworkLink.wireguardImport(path, root.done("import", I18n.tr("The tunnel could not be imported.")));
        }
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "vpn"
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ wireguard: wireguardBody, profiles: profilesBody })
        onLayoutChanged: {
            if (root.pendingRow !== "") {
                var id = root.pendingRow;
                root.pendingRow = "";
                Qt.callLater(root.focusRow, id);
            }
        }
    }

    Component {
        id: wireguardBody

        Column {
            width: parent ? parent.width : 0
            spacing: LithicTokens.space.s4

            LinkNotice {
                host: page
            }

            Slab {
                width: parent.width

                Column {
                    width: parent.width

                    NetRow {
                        id: importRow
                        host: page
                        rowId: "wireguard-import"
                        first: true
                        title: I18n.tr("Add a tunnel")
                        detail: root.busyUuid === "import" ? I18n.tr("Importing…")
                              : I18n.tr("Import the .conf file your VPN provider gives you. It starts switched off.")
                        error: root.errors["import"] || ""
                        onRetry: root.setError("import", "")
                        canRetry: false

                        Pace { id: importPace; running: root.busyUuid === "import" }

                        Working {
                            anchors.verticalCenter: parent.verticalCenter
                            visible: importPace.slow
                            active: visible
                        }
                        Plaque {
                            anchors.verticalCenter: parent.verticalCenter
                            kind: "tonal"
                            small: true
                            glyph: "upload_file"
                            enabled: NetworkLink.usable && root.busyUuid === ""
                            text: I18n.tr("Import .conf")
                            onClicked: picker.open()
                        }
                    }

                    NetRow {
                        host: page
                        rowId: visible ? "wireguard-tunnels" : ""
                        visible: NetworkLink.ready && root.wgIds.length === 0
                        title: I18n.tr("No tunnels yet")
                        detail: I18n.tr("Imported tunnels show here and in the bar's VPN menu")
                    }

                    Repeater {
                        model: root.wgIds
                        delegate: ConnectionItem {
                            wireguard: true
                        }
                    }
                }
            }
        }
    }

    Component {
        id: profilesBody

        Slab {
            visible: NetworkLink.ready || NetworkLink.unavailable !== ""
            width: parent ? parent.width : 0

            Column {
                width: parent.width

                NetRow {
                    host: page
                    rowId: visible ? "vpn-profiles" : ""
                    first: true
                    visible: NetworkLink.ready && root.vpnIds.length === 0
                    title: I18n.tr("No VPN profiles")
                    detail: I18n.tr("OpenVPN and other profiles added through NetworkManager show here")
                }

                Repeater {
                    model: root.vpnIds
                    delegate: ConnectionItem {
                        wireguard: false
                    }
                }

                NetRow {
                    host: page
                    rowId: visible ? "warp" : ""
                    visible: root.warpStatus !== ""
                    title: "Cloudflare WARP"
                    detail: warpPace.slow ? I18n.tr("Working…") : root.warpStatus
                    error: root.errors["warp"] || ""
                    canRetry: false

                    Pace { id: warpPace; running: warpSwitch.running }

                    Toggle {
                        id: warpToggle
                        anchors.verticalCenter: parent.verticalCenter
                        enabled: !warpSwitch.running
                        checked: root.warpOn
                        Accessible.name: I18n.tr("Switch %1 on or off").arg("Cloudflare WARP")
                        onToggled: {
                            var want = warpToggle.checked;
                            warpToggle.checked = Qt.binding(() => root.warpOn);
                            root.setWarp(want);
                        }
                    }
                }

                NetRow {
                    host: page
                    rowId: "tailscale"
                    title: "Tailscale"
                    detail: tailscalePace.slow ? I18n.tr("Working…") : root.tailscaleDetail()
                    error: root.errors["tailscale"] || ""
                    canRetry: false

                    Pace { id: tailscalePace; running: tailscaleSwitch.running }

                    Plaque {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: root.tailscaleNeedsSetup
                        kind: "tonal"
                        small: true
                        enabled: !tailscaleOpening.running
                        text: root.tailscaleStep()
                        accessibleName: root.tailscaleStep() + ", Tailscale"
                        onClicked: root.setUpTailscale()
                    }
                    Plaque {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: root.tailscaleSignedIn
                        kind: root.openUuid === "tailscale" ? "line" : "tonal"
                        small: true
                        glyph: root.openUuid === "tailscale" ? "expand_less" : "tune"
                        text: I18n.tr("Settings")
                        accessibleName: I18n.tr("Settings of %1").arg("Tailscale")
                        onClicked: root.toggleOpen("tailscale")
                    }
                    Toggle {
                        id: tailscaleToggle
                        anchors.verticalCenter: parent.verticalCenter
                        visible: !root.tailscaleNeedsSetup
                        enabled: !tailscaleSwitch.running && root.tailscaleSignedIn
                        checked: root.tailscaleOn
                        Accessible.name: I18n.tr("Switch %1 on or off").arg("Tailscale")
                        onToggled: {
                            var want = tailscaleToggle.checked;
                            tailscaleToggle.checked = Qt.binding(() => root.tailscaleOn);
                            root.runTailscale(want ? "up" : "down");
                        }
                    }
                }

                SettingRow {
                    visible: root.tailscaleSignedIn && root.openUuid === "tailscale"
                    width: parent.width
                    title: I18n.tr("Sign out")
                    detail: I18n.tr("Takes this computer off your Tailscale network")

                    Plaque {
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "dangerLine"
                        small: true
                        glyph: "logout"
                        enabled: !tailscaleSwitch.running
                        text: I18n.tr("Sign out")
                        onClicked: root.signOutTailscale()
                    }
                }
            }
        }
    }

    // one tunnel or profile: its row with the settings switch and the on/off switch, and its settings under it
    component ConnectionItem: Column {
        id: entry

        required property string modelData
        required property int index
        property bool wireguard: true
        readonly property var conn: (entry.wireguard ? root.wgOf(entry.modelData) : root.vpnOf(entry.modelData)) || entry.last
        property var last: ({ uuid: entry.modelData, name: "", active: false, connecting: false, autoconnect: false, service: "", ip4: "" })
        onConnChanged: entry.last = entry.conn
        readonly property bool open: root.openUuid === entry.modelData
        readonly property bool mine: root.busyUuid === entry.modelData
        readonly property string error: root.errors[entry.modelData] || ""

        width: parent ? parent.width : 0

        Pace { id: entryPace; running: entry.mine }

        NetRow {
            host: page
            rowId: entry.index === 0 ? (entry.wireguard ? "wireguard-tunnels" : "vpn-profiles") : ""
            first: !entry.wireguard && entry.index === 0
            title: entry.conn.name
            detail: entryPace.slow ? I18n.tr("Working…") : root.connectionDetail(entry.conn, entry.wireguard ? "WireGuard" : (entry.conn.service || I18n.tr("VPN")))
            error: entry.error
            canRetry: false

            Working {
                anchors.verticalCenter: parent.verticalCenter
                visible: entryPace.slow
                active: visible
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                kind: entry.open ? "line" : "tonal"
                small: true
                glyph: entry.open ? "expand_less" : "tune"
                text: I18n.tr("Settings")
                accessibleName: I18n.tr("Settings of %1").arg(entry.conn.name)
                onClicked: root.toggleOpen(entry.modelData)
            }
            Toggle {
                id: onToggle
                anchors.verticalCenter: parent.verticalCenter
                enabled: NetworkLink.usable && (root.busyUuid === "" || entry.mine)
                checked: entry.conn.active === true
                Accessible.name: I18n.tr("Switch %1 on or off").arg(entry.conn.name)
                onToggled: {
                    var want = onToggle.checked;
                    onToggle.checked = Qt.binding(() => entry.conn.active === true);
                    if (entry.wireguard)
                        root.setWireguard(entry.modelData, want);
                    else
                        root.setVpn(entry.modelData, want);
                }
            }
        }

        LongWait {
            visible: entryPace.lagging
            cancellable: false
            text: I18n.tr("Still waiting for %1. A VPN plugin can take a while.").arg(entry.conn.name)
        }

        Loader {
            active: entry.open
            visible: active
            width: parent.width
            sourceComponent: VpnDetails {
                hub: root.hub
                uuid: entry.modelData
                onReplaced: fresh => root.openUuid = fresh
            }
        }
    }
}
