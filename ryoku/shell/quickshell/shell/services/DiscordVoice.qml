pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Discord voice for the Game Bar. One JSON-line bridge process owns the Discord
// RPC socket or the Vesktop companion socket; this singleton folds its frames
// into a stable participant model so avatars are not rebuilt when someone speaks.
Singleton {
    id: root

    property string status: "idle"
    property string backend: ""
    readonly property string backendLabel: root.backend === "vesktop" ? "Vesktop"
        : (root.backend === "discord" ? "Discord" : "")
    property string errorMessage: ""
    property var channel: null
    readonly property alias participantModel: participantsModel
    readonly property int participantCount: participantsModel.count
    // Bumped whenever the model changes, so a delegate reading one row through
    // get() refreshes: get() alone does not establish a binding dependency.
    property int participantRevision: 0
    property bool muted: false
    property bool deafened: false

    property int restartAttempts: 0
    property int reconnectAttempts: 0
    property var pendingMessages: []
    property bool authHold: false
    property var avatarCache: ({})
    property var avatarFileCache: ({})
    property var nameCache: ({})

    readonly property bool authenticated: root.status === "authenticated" || root.channel !== null
    readonly property bool inVoice: root.channel !== null

    // keep bridge alive during oauth so tabbing to discord doesn't kill it
    readonly property bool wanted: Config.gamebar.enabled
        && (GameBarStore.visibleCards.indexOf("voice") !== -1
            || root.authHold
            || root.status === "authorizing")
    onWantedChanged: {
        if (root.wanted) {
            stopGraceTimer.stop();
            root.start(false);
        } else if (!Config.gamebar.enabled) {
            stopGraceTimer.stop();
            root.authHold = false;
            root.stop();
        } else {
            // Brief grace window prevents losing RPC state & avatars when
            // quickly toggling the bar closed/open.
            stopGraceTimer.restart();
        }
    }
    Component.onCompleted: if (root.wanted) root.start(false)

    readonly property bool companionNeeded: {
        const text = root.errorMessage.toLowerCase();
        return text.includes("companion") || text.includes("vesktop");
    }
    readonly property int maxRestartAttempts: 5

    property string installerState: "idle"
    property string installerLine: ""
    readonly property bool installerBusy: root.installerState === "running"

    ListModel {
        id: participantsModel
        dynamicRoles: true
    }

    function updateParticipants(users) {
        const incoming = users || [];
        const ids = new Set(incoming.map(user => String(user.id || "")));
        let changed = false;

        for (let index = participantsModel.count - 1; index >= 0; --index) {
            const current = participantsModel.get(index).participant;
            if (!ids.has(String(current && current.id ? current.id : ""))) {
                participantsModel.remove(index);
                changed = true;
            }
        }

        for (let i = 0; i < incoming.length; i++) {
            const raw = incoming[i];
            const id = String(raw.id || "");
            if (!id)
                continue;
            let found = -1;
            let prev = null;
            for (let index = 0; index < participantsModel.count; index++) {
                const current = participantsModel.get(index).participant;
                if (String(current && current.id ? current.id : "") === id) {
                    found = index;
                    prev = current;
                    break;
                }
            }

            // discord loves sending VOICE_STATE_UPDATE with avatar: null, keep whatever we had
            const avatar = String(raw.avatar || "")
                || String(prev && prev.avatar ? prev.avatar : "")
                || String(root.avatarCache[id] || "");
            const avatarFile = String(raw.avatar_file || "")
                || String(prev && prev.avatar_file ? prev.avatar_file : "")
                || String(root.avatarFileCache[id] || "");
            const username = String(raw.username || "")
                || String(prev && prev.username ? prev.username : "")
                || String(root.nameCache[id] ? root.nameCache[id].username : "");
            const nick = String(raw.nick || "")
                || String(prev && prev.nick ? prev.nick : "")
                || String(root.nameCache[id] ? root.nameCache[id].nick : "")
                || username;

            if (avatar.length > 0 && root.avatarCache[id] !== avatar)
                root.avatarCache[id] = avatar;
            if (avatarFile.length > 0 && root.avatarFileCache[id] !== avatarFile)
                root.avatarFileCache[id] = avatarFile;
            if (username.length > 0 || nick.length > 0)
                root.nameCache[id] = { username: username, nick: nick };

            const user = {
                id: id,
                username: username,
                nick: nick,
                avatar: avatar,
                avatar_file: avatarFile,
                mute: raw.mute === true,
                deaf: raw.deaf === true,
                speaking: raw.speaking === true
            };

            if (found >= 0) {
                if (!prev
                    || prev.avatar !== user.avatar
                    || prev.avatar_file !== user.avatar_file
                    || prev.nick !== user.nick
                    || prev.username !== user.username
                    || prev.mute !== user.mute
                    || prev.deaf !== user.deaf
                    || prev.speaking !== user.speaking) {
                    participantsModel.setProperty(found, "participant", user);
                    changed = true;
                }
            } else {
                participantsModel.append({ participant: user });
                changed = true;
            }
        }
        if (changed) {
            root.participantRevision++;
            root.publishBusSnapshot();
        }
    }

    Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected && root.channel !== null)
                root.publishBusSnapshot();
        }
    }

    function publishBusSnapshot() {
        const users = [];
        for (let i = 0; i < participantsModel.count; i++) {
            const p = participantsModel.get(i).participant;
            if (!p)
                continue;
            users.push({
                id: String(p.id || ""),
                username: String(p.username || ""),
                nick: String(p.nick || ""),
                avatar: String(p.avatar || ""),
                avatar_file: String(p.avatar_file || ""),
                mute: p.mute === true,
                deaf: p.deaf === true,
                speaking: p.speaking === true
            });
        }
        Bus.call("discordvoice.publish", {
            inVoice: root.channel !== null,
            channel: root.channel ? {
                id: String(root.channel.id || ""),
                name: String(root.channel.name || ""),
                guild_id: String(root.channel.guild_id || "")
            } : null,
            users: users,
            mute: root.muted,
            deaf: root.deafened
        });
    }

    function participantAt(index) {
        const entry = participantsModel.get(index);
        return entry ? entry.participant : null;
    }

    function defaultAvatarIndex(userId) {
        // divide decimal snowflake by 2^22 by hand so it stays in plain JS numbers
        const s = String(userId || "");
        if (!/^\d+$/.test(s))
            return 0;
        let rem = 0;
        const div = 4194304;
        let quotMod6 = 0;
        for (let i = 0; i < s.length; i++) {
            const cur = rem * 10 + (s.charCodeAt(i) - 48);
            const q = Math.floor(cur / div);
            rem = cur % div;
            quotMod6 = (quotMod6 * 10 + q) % 6;
        }
        return quotMod6;
    }

    function avatarUrl(user, size) {
        if (!user || !user.id)
            return "";
        const id = String(user.id);
        const localFile = String(user.avatar_file || "") || String(root.avatarFileCache[id] || "");
        if (localFile.startsWith("file://"))
            return localFile;
        const hash = String(user.avatar || "") || String(root.avatarCache[id] || "");
        if (hash.startsWith("http://") || hash.startsWith("https://") || hash.startsWith("file://"))
            return hash;
        if (hash.length > 0)
            return "https://cdn.discordapp.com/avatars/" + id + "/" + hash
                + ".png?size=" + (size || 128);
        if (/^\d+$/.test(id))
            return "https://cdn.discordapp.com/embed/avatars/" + root.defaultAvatarIndex(id) + ".png";
        return "";
    }

    function send(message) {
        if (!bridge.running) {
            root.pendingMessages = root.pendingMessages.concat([message]);
            root.start(true);
            return;
        }
        bridge.write(JSON.stringify(message) + "\n");
    }

    function connect() {
        root.disarmReconnect();
        root.issueConnect();
    }

    function issueConnect() {
        root.errorMessage = "";
        // A bridge that is not running already connects on its own and emits
        // ready; queueing a connect here would ask it a second time.
        if (!bridge.running) {
            root.start(true);
            return;
        }
        root.send({ cmd: "connect" });
    }

    function backoffDelay(attempt) {
        return Math.min(30000, 1000 * Math.pow(2, Math.max(0, attempt - 1)));
    }

    function armReconnect() {
        if (!root.wanted)
            return;
        root.reconnectAttempts++;
        reconnectTimer.interval = root.backoffDelay(root.reconnectAttempts);
        reconnectTimer.restart();
    }

    function disarmReconnect() {
        reconnectTimer.stop();
        root.reconnectAttempts = 0;
    }

    function authorize() {
        root.authHold = true;
        stopGraceTimer.stop();
        root.errorMessage = "";
        root.send({ cmd: "authorize" });
    }

    function cancelAuthorize() {
        root.authHold = false;
        if (bridge.running)
            root.send({ cmd: "cancel_authorize" });
        if (root.status === "authorizing")
            root.status = "auth_required";
    }

    function setMuted(value) {
        root.send({ cmd: "set_voice_settings", mute: value });
    }

    function setDeafened(value) {
        root.send({ cmd: "set_voice_settings", deaf: value });
    }

    function start(manual) {
        // A queued restart would start a second bridge after this one exits.
        restartTimer.stop();
        if (bridge.running)
            return;
        if (manual) {
            root.restartAttempts = 0;
            root.errorMessage = "";
        }
        root.status = "starting";
        bridge.running = true;
    }

    function stop() {
        stopGraceTimer.stop();
        restartTimer.stop();
        root.disarmReconnect();
        root.authHold = false;
        if (bridge.running)
            bridge.running = false;
        root.status = "idle";
        root.backend = "";
        root.errorMessage = "";
        root.pendingMessages = [];
        root.restartAttempts = 0;
        root.muted = false;
        root.deafened = false;
        root.channel = null;
        root.updateParticipants([]);
        root.publishBusSnapshot();
    }

    function flushPendingMessages() {
        const queued = root.pendingMessages;
        root.pendingMessages = [];
        for (let i = 0; i < queued.length; i++)
            bridge.write(JSON.stringify(queued[i]) + "\n");
    }

    function handleLine(line) {
        let message;
        try {
            message = JSON.parse(line);
        } catch (error) {
            return;
        }
        switch (message.type) {
        case "ready":
            root.issueConnect();
            break;
        case "backend":
            root.backend = message.backend || "";
            break;
        case "connected":
            root.status = "connected";
            root.restartAttempts = 0;
            root.disarmReconnect();
            break;
        case "auth_required":
            root.authHold = false;
            root.status = "auth_required";
            break;
        case "authorizing":
            root.authHold = true;
            root.status = "authorizing";
            break;
        case "authenticated":
            root.authHold = false;
            root.status = "authenticated";
            root.restartAttempts = 0;
            root.disarmReconnect();
            break;
        case "voice_channel":
            root.channel = message.channel || null;
            root.updateParticipants(message.users);
            root.publishBusSnapshot();
            break;
        case "voice_state":
            root.updateParticipants(message.users);
            break;
        case "voice_settings":
            root.muted = message.mute === true;
            root.deafened = message.deaf === true;
            root.publishBusSnapshot();
            break;
        case "unavailable":
            root.authHold = false;
            root.status = "unavailable";
            root.errorMessage = message.message || "";
            root.channel = null;
            root.updateParticipants([]);
            root.publishBusSnapshot();
            root.armReconnect();
            break;
        case "companion_error":
            root.errorMessage = message.message || "";
            break;
        case "disconnected":
            root.authHold = false;
            root.status = "disconnected";
            root.backend = "";
            root.channel = null;
            root.updateParticipants([]);
            root.publishBusSnapshot();
            if (message.reason)
                root.errorMessage = message.reason;
            root.armReconnect();
            break;
        case "error":
            root.authHold = false;
            root.status = "auth_required";
            root.errorMessage = message.message || "Discord RPC error";
            break;
        }
    }

    function installCompanion() {
        if (installer.running)
            return;
        root.installerState = "running";
        root.installerLine = "";
        installer.running = true;
    }

    // q7v2k grace window so quick bar toggles don't churn the rpc socket
    Timer {
        id: stopGraceTimer
        interval: 4000
        onTriggered: if (!root.wanted) root.stop()
    }

    Timer {
        id: restartTimer
        onTriggered: root.start(false)
    }

    Timer {
        id: reconnectTimer
        onTriggered: root.issueConnect()
    }

    Process {
        id: bridge
        command: ["python3", Quickshell.shellPath("modules/gamebar/discordVoice/bridge.py")]
        stdinEnabled: true
        onStarted: root.flushPendingMessages()
        stdout: SplitParser { onRead: data => root.handleLine(data) }
        stderr: SplitParser { onRead: data => console.warn("[DiscordVoice]", data) }
        onExited: (code, status) => {
            root.disarmReconnect();
            root.channel = null;
            root.updateParticipants([]);
            root.publishBusSnapshot();
            if (!root.wanted) {
                root.status = "idle";
                root.backend = "";
                return;
            }
            if (root.restartAttempts >= root.maxRestartAttempts) {
                root.status = "stopped";
                root.errorMessage = "The Discord bridge stopped after repeated failures";
                return;
            }
            root.restartAttempts++;
            root.status = "restarting";
            restartTimer.interval = root.backoffDelay(root.restartAttempts);
            restartTimer.restart();
        }
    }

    Process {
        id: installer
        command: ["bash", Quickshell.shellPath("modules/gamebar/discordVoice/install_companion.sh")]
        stdout: SplitParser {
            onRead: data => {
                const line = data.trim();
                if (line)
                    root.installerLine = line;
            }
        }
        stderr: SplitParser {
            onRead: data => {
                const line = data.trim();
                if (line)
                    root.installerLine = line;
            }
        }
        onExited: (code, status) => {
            root.installerState = code === 0 ? "done" : "failed";
        }
    }
}
