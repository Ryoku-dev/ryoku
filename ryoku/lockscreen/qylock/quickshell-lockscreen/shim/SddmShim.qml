// SddmShim.qml - Quickshell shim for Ryoku in-session lock
//
// Exposes the same API as a real SDDM greeter (login, reboot, powerOff,
// suspend, userModel, sessionModel, keyboard) so themes work unchanged,
// plus fingerprint state properties the theme reads for the sensor hint.
//
// Auth flow — TWO parallel PAM conversations (pam_fprintd's man page is
// explicit: PAM stacks are serialised by design, so parallel methods need
// separate conversations — "the way multiple authentication methods are
// made available to users of gdm"):
//   1. lock_shell.qml publishes proof after WlSessionLock becomes secure
//   2. Both PAM conversations are armed only while this login1 session is active
//   3. The shim probes fprintd-list + ~/.config/qylock/fingerprint
//   4. Stale fprintd-verify processes are cleared, then pamFp (fingerprint)
//      runs beside pamPw (typed password)
//   5. First conversation to succeed asks the root lock state machine to unlock
//   6. Leaving the foreground aborts both conversations and cancels any pending
//      authenticated reveal
//   7. A failed scan re-arms after 1s; a wrong password re-prompts immediately
//      without starving the other method; a password stack that fails before
//      it ever prompts re-arms on a doubling delay instead of looping
//   8. With a security key enabled (`ryoku security-key set lock on`), a third
//      conversation (pamKey) runs from the user's own PAM file. It arms when
//      the lock secures and when a key is plugged in. A touch-only key unlocks
//      beside the password; a key that asks for a PIN takes the field until
//      the user picks the password (sddm.usePassword), a PIN misses, or the
//      touch times out. Only a skin that draws sddm.keyState (sddm.keyPrompts)
//      gets the PIN; under any other skin the request is dropped unseen

import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Services.Pam

Item {
    id: shim

    // ── theme configuration ────────────────────────────────────────────────
    property string themePath: ""
    property var config: ({})
    property bool configReady: false
    property string hostName: "localhost"

    // ── fingerprint unlock state ────────────────────────────────────────────
    // These properties are read at lock start and updated live. The theme
    // binds to sddm.fingerprintHint, sddm.fingerprintReady,
    // sddm.fingerprintState, and sddm.fingerprintUnlock to show the sensor
    // hint and play the reveal flourish.
    property bool fpEnabled: true            // from ~/.config/qylock/fingerprint
    property bool fpHasFingers: false        // fprintd-list reports >= 1 finger
    property bool loginSessionActive: false  // only the foreground VT may authenticate
    property bool fpCancelled: false         // a store lockscreen stopped the sensor until the next reset
    readonly property bool fingerprintReady: fpEnabled && fpHasFingers && loginSessionActive && !fpCancelled
    property string fingerprintState: "idle" // idle | scanning | success | fail | unavailable
    property bool fingerprintUnlock: false   // true if sensor won (not typed)
    property bool armWhenReady: false        // secure proof is published; active session may arm
    property bool armPending: false          // an armPrep run is in flight
    property bool fpTyped: false             // a key was fed to the conversation
    property bool unlocked: false            // a conversation already unlocked; guards double-fire

    // Held-sensor backoff (#243). A scan that dies almost as soon as it started
    // cannot be a misread — three real touches take seconds — it is fprintd
    // refusing the Claim (a ghost claim after suspend/resume). Timing the
    // failure is the only signal available without root, so it is the one used:
    // instant failures accumulate toward an "unavailable" state that stops the
    // per-second red loop and lets a backing-off probe wait for recovery.
    property real fpArmTs: 0                 // ms epoch the last scan was armed
    property int fpFastFails: 0              // consecutive instant (claim-held) failures
    property bool fpUnavailable: false       // sensor paused: held/busy, password still works
    property int fpBackoffMs: 5000           // re-probe gap while unavailable, doubling to a cap
    readonly property real fpInstantFailMs: 1500  // a failure faster than this cannot be a touch

    // Suspend. A scan left running into suspend dies there ("Cannot run while
    // suspended"), fprintd keeps the claim, and the sensor resets on resume,
    // so the first scans after opening the lid fail instantly and three of
    // them parked the sensor before a finger could reach it. The scan is
    // stopped when logind announces sleep and armed again after a short
    // settle on wake; for a grace window after that, an instant failure is
    // the sensor still waking and is retried quietly instead of counted.
    property bool fpAsleep: false            // between PrepareForSleep and the wake settle
    property real fpWakeTs: 0                // ms epoch the sensor was re-armed after wake
    readonly property int fpWakeSettleMs: 1000
    readonly property int fpWakeGraceMs: 8000

    // Password re-arm gap after a conversation that ended before any prompt:
    // the stack itself cannot run, so nothing typed can fix it. Doubles to a
    // 30s cap and drops back once the stack reaches a prompt again.
    property int pwBackoffMs: 1000
    // Doubles each time a check is given up on, so a stack that is only slow
    // still gets to answer. Back to the start once one does.
    readonly property int pwStuckFirstMs: 5000
    property int pwStuckMs: pwStuckFirstMs
    property int keyStuckMs: pwStuckFirstMs
    readonly property string authRetryPath: (Quickshell.env("XDG_CONFIG_HOME") ||
        (Quickshell.env("HOME") + "/.config")) + "/qylock/auth-retry"
    property bool authRetryEnabled: authRetryConfig.enabled
    readonly property bool authRetryInputAllowed: authRetryEnabled && armWhenReady &&
        loginSessionActive && !unlocked && !(pamKey.active || keyState !== "off" ||
        (keyEnabled && !keyPasswordMode))

    // ── security key state ──────────────────────────────────────────────────
    readonly property string keyConfigDir: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/qylock/pam"
    property bool keyEnabled: false          // the user's ryoku-lock-key file exists
    property bool keyTyped: false            // a PIN was fed to the key conversation
    property bool keyPasswordMode: false     // the user, a miss, or a timeout chose the password
    property string keyState: "off"          // off | pin | verifying | touch
    property real keyArmTs: 0                // ms epoch the key conversation started

    AuthRetryConfig {
        id: authRetryConfig
        path: shim.authRetryPath
    }

    AuthRetryController {
        id: authRetryController
        conversation: pamPw
        restartConversation: shim.restartPasswordForAuthRetry
        enabled: shim.authRetryEnabled
        armed: shim.armWhenReady
        foreground: shim.loginSessionActive
        unlocking: shim.unlocked
        passwordSubmitted: shim.fpTyped
        keyInputOwned: pamKey.active || shim.keyState !== "off" ||
            (shim.keyEnabled && !shim.keyPasswordMode)
    }

    // arm the moment the lock secures; probes alone race and lose it.
    onArmWhenReadyChanged: {
        if (shim.armWhenReady)
            shim.maybeArm();
    }

    function applySessionActivity(value) {
        var active = String(value).trim() === "yes";
        if (shim.loginSessionActive === active)
            return;
        shim.loginSessionActive = active;
        if (active) {
            shim.maybeArm();
            return;
        }
        shim.armPending = false;
        armPrepProc.running = false;
        rearmTimer.stop();
        fpProbeTimer.stop();
        pwRetryTimer.stop();
        pamFp.abort();
        pamPw.pendingPassword = "";
        pamPw.abort();
        keyHotplugDelay.stop();
        keyRearmTimer.stop();
        shim.keyTyped = false;
        pamKey.abort();
        shim.keyState = "off";
        shim.unlocked = false;
        shim.fingerprintState = "idle";
    }

    Process {
        id: sessionActivityProc
        running: true
        // Only the direct child dies with the lock, so neither watcher here may
        // start one that waits: it kept the lock's scope alive for good (#1201).
        command: [
            "bash", "-c",
            "while :; do v=$(loginctl show-session \"$XDG_SESSION_ID\" -p Active --value 2>/dev/null); " +
            "case \"$v\" in yes|no) ;; *) v=unknown;; esac; printf '%s\\n' \"$v\" || exit; sleep 0.5; done"
        ]
        stdout: SplitParser {
            onRead: (line) => shim.applySessionActivity(line)
        }
        onExited: () => {
            shim.applySessionActivity("no");
            sessionActivityRestart.restart();
        }
    }

    Timer {
        id: sessionActivityRestart
        interval: 1000
        onTriggered: sessionActivityProc.running = true
    }

    // Going to sleep: stop the scan so it is not mid-verify when the device
    // suspends. Waking: stop whatever survived, let the sensor settle, then
    // arm. A wake with no sleep before it (the lock started as the machine
    // went down) takes the same path.
    function applySleep(going) {
        shim.fpAsleep = true;
        fpWakeSettle.stop();
        rearmTimer.stop();
        fpProbeTimer.stop();
        shim.armPending = false;
        armPrepProc.running = false;
        shim.fpArmTs = 0;
        pamFp.abort();
        if (!shim.unlocked)
            shim.fingerprintState = "idle";
        if (!going)
            fpWakeSettle.restart();
    }

    Timer {
        id: fpWakeSettle
        interval: shim.fpWakeSettleMs
        onTriggered: {
            shim.fpAsleep = false;
            shim.fpFastFails = 0;
            shim.fpUnavailable = false;
            shim.fpBackoffMs = 5000;
            shim.fpWakeTs = Date.now();
            if (shim.armWhenReady && shim.loginSessionActive && !shim.unlocked && shim.fingerprintReady)
                shim.armFingerprint();
        }
    }

    Process {
        id: sleepWatchProc
        running: true
        command: [
            "dbus-monitor", "--system", "type='signal',sender='org.freedesktop.login1'," +
            "path='/org/freedesktop/login1',interface='org.freedesktop.login1.Manager'," +
            "member='PrepareForSleep'"
        ]
        stdout: SplitParser {
            onRead: (line) => {
                if (line.indexOf("boolean true") >= 0)
                    shim.applySleep(true);
                else if (line.indexOf("boolean false") >= 0)
                    shim.applySleep(false);
            }
        }
        onExited: () => sleepWatchRestart.restart()
    }

    Timer {
        id: sleepWatchRestart
        interval: 1000
        onTriggered: sleepWatchProc.running = true
    }

    // orphaned verifiers hold the sensor claim; clear them before arming.
    Process {
        id: armPrepProc
        command: ["bash", "-c", "pkill -u \"$USER\" -x fprintd-verify 2>/dev/null; sleep 0.2"]
        onExited: () => {
            if (!shim.armPending)
                return;
            shim.armPending = false;
            if (shim.loginSessionActive)
                shim.armFingerprintNow();
        }
    }

    // ── theme config loader ─────────────────────────────────────────────────
    // Parses theme.conf (key=value format) from the theme directory.
    function loadConfig(path) {
        if (!path) {
            config = { background: "bg.png" };
            configReady = true;
            return;
        }
        var url = "file://" + path + "/theme.conf";
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function() {
            if (xhr.readyState === XMLHttpRequest.DONE) {
                var newConfig = {};
                if ((xhr.status === 200 || xhr.status === 0) && xhr.responseText) {
                    var lines = xhr.responseText.split("\n");
                    for (var i = 0; i < lines.length; i++) {
                        var line = lines[i].trim();
                        if (line.startsWith("[") || line === "" || line.startsWith("#")) continue;
                        var parts = line.split("=");
                        if (parts.length === 2) {
                            newConfig[parts[0].trim()] = parts[1].trim();
                        }
                    }
                }
                if (!newConfig.background) {
                    newConfig.background = "bg.png";
                }
                config = newConfig;
                configReady = true;
            }
        };
        try {
            xhr.open("GET", url, true);
            xhr.send();
        } catch (e) {
            console.warn("SddmShim: failed to load theme.conf:", e);
            config = { background: "bg.png" };
            configReady = true;
        }
    }

    // ── user model ──────────────────────────────────────────────────────────
    // Single-user model for the lock screen. The real SDDM greeter enumerates
    // all system users; the in-session lock only needs the current user.
    property var userModel: ListModel {
        id: internalUserModel
        property string lastUser: Quickshell.env("USER") || "traveler"
        property int lastIndex: 0
        function rowCount() { return count; }
        function index(row, col) { return row; }
        function data(row, role) {
            var item = get(row);
            if (!item) return "";
            if (role === (Qt.UserRole + 1)) return item.name;
            if (role === (Qt.UserRole + 2)) return item.realName;
            return item.name;
        }
        Component.onCompleted: {
            append({
                name: Quickshell.env("USER") || "traveler",
                realName: Quickshell.env("USER") || "Traveler",
                icon: "",
                homeDir: "/home/" + (Quickshell.env("USER") || "traveler")
            })
        }
    }

    // ── session model ───────────────────────────────────────────────────────
    // Enumerates available desktop sessions from /usr/share/*-sessions/.
    property var sessionModel: ListModel {
        id: internalSessionModel
        property int lastIndex: 0
        // Running compositor's session id from the environment; the theme
        // prefers the installed session that matches this, by data not by name.
        property string desktopName: (Quickshell.env("XDG_SESSION_DESKTOP")
            || Quickshell.env("DESKTOP_SESSION")
            || Quickshell.env("XDG_CURRENT_DESKTOP") || "").split(":")[0].toLowerCase()
        function rowCount() { return count; }
        function index(row, col) { return row; }
        function data(row, role) {
            var item = get(row);
            if (!item) return "";
            return item.name;
        }
        Component.onCompleted: {
            append({ name: "Session", file: "" });
        }
    }

    Process {
        id: sessionEnumerator
        command: [
            "bash", "-c",
            "for f in /usr/share/wayland-sessions/*.desktop /usr/share/xsessions/*.desktop; do " +
            "if [ -f \"$f\" ]; then " +
            "NAME=$(grep -m1 '^Name=' \"$f\" | cut -d'=' -f2); " +
            "FILE=$(basename \"$f\"); " +
            "echo \"$NAME|||$FILE\"; " +
            "fi; done"
        ]
        stdout: StdioCollector {
            onStreamFinished: { shim.parseSessions(this.text); }
        }
        onExited: (exitCode, exitStatus) => {
            if (internalSessionModel.count === 0) {
                internalSessionModel.append({ name: "Unknown", file: "unknown.desktop" });
            }
        }
    }

    function parseSessions(output) {
        if (!output || output.trim() === "") {
            internalSessionModel.clear();
            internalSessionModel.append({ name: "Session", file: "unknown.desktop" });
            return;
        }
        internalSessionModel.clear();
        var lines = output.trim().split("\n");
        var currentDesktop = (Quickshell.env("XDG_SESSION_DESKTOP") || Quickshell.env("DESKTOP_SESSION") || "").toLowerCase();
        var bestIndex = 0;
        var added = 0;
        for (var i = 0; i < lines.length; i++) {
            var line = lines[i].trim();
            if (line === "") continue;
            var parts = line.split("|||");
            if (parts.length === 2 && parts[0] !== "" && parts[1] !== "") {
                internalSessionModel.append({ name: parts[0], file: parts[1] });
                var fileName = parts[1].toLowerCase();
                if (currentDesktop !== "" && (fileName.indexOf(currentDesktop) !== -1 || currentDesktop.indexOf(fileName.replace(".desktop", "")) !== -1)) {
                    bestIndex = added;
                }
                added++;
            }
        }
        if (added === 0) {
            internalSessionModel.append({ name: "Unknown", file: "unknown.desktop" });
        } else {
            internalSessionModel.lastIndex = bestIndex;
        }
    }

    // ── SDDM-compatible interface ───────────────────────────────────────────
    // Themes bind to sddm.login(), sddm.hostName, sddm.loginSucceeded,
    // sddm.loginFailed, etc. Under a real SDDM greeter these are provided by
    // the greeter; under the lock screen this shim provides them.
    property var sddm: QtObject {
        property string hostName: shim.hostName
        signal loginFailed()
        signal loginSucceeded()
        signal keyTimedOut()
        // A skin that draws keyState sets this; until one does, the key may
        // unlock by touch but never takes typed input.
        property bool keyPrompts: false
        readonly property bool keyReady: shim.keyEnabled
        readonly property string keyState: shim.keyState
        readonly property bool keyPasswordMode: shim.keyPasswordMode

        function usePassword() {
            shim.keyPasswordMode = true;
            shim.keyTyped = false;
            keyRearmTimer.stop();
            pamKey.abort();
            shim.keyState = "off";
        }
        function useKey() {
            shim.keyPasswordMode = false;
            shim.armKey();
        }
        // lock_shell emits this once the secure surface is shown
        signal surfaceRevealed()

        // Fingerprint properties exposed to the theme. Under a real SDDM
        // greeter these are undefined, so theme gates on them evaluate false
        // and the greeter is visually untouched. Under this shim they drive
        // the sensor hint.
        readonly property bool fingerprintHint: true
        property bool fingerprintReady: shim.fingerprintReady
        property string fingerprintState: shim.fingerprintState
        property bool fingerprintUnlock: shim.fingerprintUnlock

        // login() is only the password channel. Security-key PINs use the
        // explicit loginKeyPin() path below, so a typed password can never be
        // forwarded to pam_u2f.
        function login(user, password, sessionIndex) {
            if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked) {
                pamPw.pendingPassword = "";
                shim.sddm.loginFailed();
                return;
            }
            if (password === "" && shim.requestAuthRetry())
                return;
            if (password === "" && shim.keyEnabled)
                return;
            pamPw.user = user;
            if (pamPw.active) {
                if (pamPw.responseRequired) {
                    shim.fpTyped = true;
                    pamPw.respond(password);
                    pamPw.pendingPassword = "";
                } else {
                    pamPw.pendingPassword = password;
                }
                return;
            }
            shim.fpTyped = false;
            pamPw.pendingPassword = password;
            if (password === "" && !shim.fingerprintReady)
                return;
            pwRetryTimer.stop();
            shim.startPw();
        }

        function loginKeyPin(user, pin) {
            if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked
                    || !keyPrompts || shim.keyState !== "pin" || pin === ""
                    || !pamKey.active || !pamKey.responseRequired) {
                shim.sddm.loginFailed();
                return;
            }
            pamKey.user = user;
            shim.keyTyped = true;
            shim.keyState = "verifying";
            pamKey.respond(pin);
        }

        // ryoku-host picks systemctl or loginctl for the running init, like
        // the shell's power menus; systemd's loginctl has no power verbs.
        function reboot() { Quickshell.execDetached(["ryoku-host", "power", "reboot"]); }
        function powerOff() { Quickshell.execDetached(["ryoku-host", "power", "poweroff"]); }
        function suspend() { Quickshell.execDetached(["ryoku-shell", "suspend"]); }
    }

    // SDDM exposes a writable `keyboard` carrying the lock-key state; skins
    // set `keyboard.numLock = true` so the numpad works. Provide it so the
    // assignment resolves instead of raising a ReferenceError.
    property var keyboard: QtObject {
        property bool numLock: false
        property bool capsLock: false
    }

    // ── hostname resolver ───────────────────────────────────────────────────
    // Resolve the real hostname for sddm.hostName; the "localhost" default
    // above keeps the isQuickshell test correct until this returns.
    Process {
        id: hostnameProc
        command: ["cat", "/etc/hostname"]
        stdout: StdioCollector {
            onStreamFinished: {
                var h = this.text.trim();
                if (h !== "") shim.hostName = h;
            }
        }
    }

    // ── fingerprint readiness probes ────────────────────────────────────────
    // Two independent probes determine if the sensor is available:
    //   1. fpToggleProc reads ~/.config/qylock/fingerprint (the Settings toggle)
    //   2. fpListProc runs fprintd-list to check for enrolled fingers
    // Both call maybeArm() when done, which starts the PAM conversation if
    // all conditions are met.

    // Read the Settings toggle (missing file = enabled).
    Process {
        id: fpToggleProc
        command: [
            "bash", "-c",
            "if [ -f \"$HOME/.config/qylock/fingerprint\" ]; then cat \"$HOME/.config/qylock/fingerprint\"; else printf 'on'; fi"
        ]
        stdout: StdioCollector {
            onStreamFinished: {
                var v = this.text.trim().toLowerCase();
                shim.fpEnabled = !(v === "off" || v === "0" || v === "false");
                shim.maybeArm();
            }
        }
    }

    // Probe enrolled fingers; the lock only offers the sensor when this user
    // actually has one stored. fprintd itself is D-Bus activated, so right at
    // lock time the daemon (and the device) may not be up yet -- a failed or
       // finger-less probe is retried a few times while the lock is held.
    Process {
        id: fpListProc
        command: ["fprintd-list", Quickshell.env("USER") || "traveler"]
        stdout: StdioCollector {
            onStreamFinished: {
                var txt = this.text || "";
                var hasDev = txt.indexOf("Using device") !== -1 || txt.indexOf("Device at") !== -1 || txt.indexOf("found ") !== -1;
                var n = 0;
                var lines = txt.split("\n");
                for (var i = 0; i < lines.length; i++) {
                    if (lines[i].trim().indexOf("- #") === 0)
                        n++;
                }
                shim.fpHasFingers = hasDev && n > 0;
                shim.maybeArm();
            }
        }
        onExited: (code) => {
            if (code !== 0) {
                shim.fpHasFingers = false;
                shim.maybeArm();
            }
            listRetry.restart();
        }
    }

    // bounded re-probe: three tries, two and a half seconds apart, only while
    // the lock is actually held and we still have no fingers on record.
    Timer {
        id: listRetry
        interval: 2500
        property int tries: 0
        onTriggered: {
            if (shim.fpHasFingers || !shim.armWhenReady || tries >= 3)
                return;
            tries++;
            fpListProc.running = true;
        }
    }

    // ── PAM conversations ────────────────────────────────────────────────────
    // THREE independent conversations race for the unlock. pam_fprintd's man
    // page requires separate conversations for parallel methods, and pam_u2f
    // must never receive the password conversation's responses.
    PamContext {
        id: pamFp
        config: "ryoku-lock"
        configDirectory: Quickshell.shellDir + "/assets/pam"

        // Fingerprint conversation. timeout=-1 (in the service file) keeps
        // it scanning for the whole lock; only 3 misreads or an error end it.
        // A genuine misread re-arms after 1s; a scan that dies instantly is a
        // held claim (#243) and backs off instead of looping. It never prompts,
        // so it can never leave a pending response blocking the result.
        onCompleted: (result) => {
            if (shim.unlocked || shim.fpAsleep || shim.fpCancelled)
                return;
            if (result === PamResult.Success && shim.armWhenReady && shim.loginSessionActive) {
                shim.unlocked = true;
                // This conversation never prompts, so a key can never reach
                // it: a success here is the sensor winning, whatever the
                // password field holds.
                shim.fingerprintUnlock = true;
                shim.fingerprintState = "success";
                pamPw.abort();
                pamKey.abort();
                shim.sddm.loginSucceeded();
            } else if (result === PamResult.Success) {
                shim.unlocked = false;
                shim.fingerprintState = "idle";
            } else {
                shim.noteFpFailure();
            }
        }
        onError: (error) => {
            if (!shim.armWhenReady || shim.unlocked)
                return;
            shim.noteFpFailure();
        }
    }

    PamContext {
        id: pamPw
        property string pendingPassword: ""
        config: Quickshell.env("RYOKU_QYLOCK_FACELOCK") === "on"
            ? "ryoku-lock-pw-facelock" : "ryoku-lock-pw"
        configDirectory: Quickshell.shellDir + "/assets/pam"

        // Once the secure proof starts this conversation, feed a stashed key
        // the moment PAM asks. Usually PAM is already asking by the time
        // login() stashes it, so the response goes out on the same tick.
        onResponseRequiredChanged: {
            if (responseRequired)
                shim.pwBackoffMs = 1000;
            if (responseRequired && pendingPassword !== "") {
                shim.fpTyped = true;
                respond(pendingPassword);
                pendingPassword = "";
                // the check gets the whole wait, not what the prompt left of it
                pwStuckTimer.restart();
            }
        }

        onCompleted: (result) => {
            // Quickshell follows error() with completed(Error) for the same
            // conversation; onError already handled it, and a second pass
            // would read the failure as untyped.
            if (shim.unlocked || result === PamResult.Error)
                return;
            shim.pwStuckMs = shim.pwStuckFirstMs;
            if (result === PamResult.Success && shim.armWhenReady && shim.loginSessionActive) {
                shim.unlocked = true;
                shim.fingerprintUnlock = false;
                shim.fingerprintState = "success";
                pamFp.abort();
                pamKey.abort();
                shim.sddm.loginSucceeded();
            } else if (result === PamResult.Success) {
                shim.unlocked = false;
                shim.fingerprintState = "idle";
            } else {
                shim.notePwFailure();
            }
        }
        onError: (error) => {
            if (!shim.armWhenReady || shim.unlocked)
                return;
            shim.notePwFailure();
        }
    }

    // Quickshell forks the PAM helper from a threaded shell. It can inherit
    // glibc's time zone lock and then hang in its next syslog call, before it
    // asks or after a wrong password, and the lock would take nothing more.
    // A new one takes over: a waiting password goes to its prompt, one already
    // sent is never sent again.
    Timer {
        id: pwStuckTimer
        interval: shim.pwStuckMs
        repeat: true
        running: pamPw.active && !shim.unlocked &&
            (shim.fpTyped || (!pamPw.responseRequired && pamPw.pendingPassword !== ""))
        onTriggered: {
            var sent = shim.fpTyped;
            shim.fpTyped = false;
            shim.pwStuckMs = Math.min(60000, shim.pwStuckMs * 2);
            console.warn("[pw] the password check stopped answering; starting a new one");
            pamPw.abort();
            if (sent)
                shim.sddm.loginFailed();
            shim.startPw();
        }
    }

    // Security key conversation, from the file `ryoku security-key set lock`
    // writes: pam_u2f, then deny. It starts from armKey() only: the secure
    // lock, a plug-in, sddm.useKey(), or a touch-only wait re-arming itself.
    PamContext {
        id: pamKey
        config: "ryoku-lock-key"
        configDirectory: shim.keyConfigDir

        onPamMessage: {
            shim.keyStuckMs = shim.pwStuckFirstMs;
            if (responseRequired) {
                if (!shim.sddm.keyPrompts) {
                    console.warn("[key] the lock skin does not draw key prompts; dropping the PIN request");
                    abort();
                    shim.keyState = "off";
                    return;
                }
                shim.keyState = "pin";
            } else if (!messageIsError && shim.keyState !== "verifying") {
                // pam_u2f's touch cue with no PIN asked first: a touch-only
                // key, which unlocks beside the password.
                shim.keyState = "touch";
            }
        }

        onCompleted: (result) => {
            if (shim.unlocked || result === PamResult.Error)
                return;
            shim.keyStuckMs = shim.pwStuckFirstMs;
            if (result === PamResult.Success && shim.armWhenReady && shim.loginSessionActive) {
                shim.unlocked = true;
                // Skins that take the PIN hand it over without the wind-up,
                // so a key win always plays the sensor reveal.
                shim.fingerprintUnlock = true;
                shim.fingerprintState = "success";
                shim.keyTyped = false;
                shim.keyState = "off";
                pamFp.abort();
                pamPw.abort();
                shim.sddm.loginSucceeded();
                return;
            }
            shim.parkKey();
        }
        onError: (error) => {
            if (!shim.armWhenReady || shim.unlocked)
                return;
            shim.parkKey();
        }
    }

    // The same hang as the password's, before pam_u2f says anything: no cue and
    // no PIN prompt ever comes, and the key would stay dead for this lock.
    Timer {
        id: keyStuckTimer
        interval: shim.keyStuckMs
        repeat: true
        running: pamKey.active && shim.keyState === "off" && !shim.unlocked
        onTriggered: {
            shim.keyStuckMs = Math.min(60000, shim.keyStuckMs * 2);
            console.warn("[key] the key check never asked; starting a new one");
            pamKey.abort();
            shim.armKey();
        }
    }

    // pam_u2f's own wait can outlast the user; the lock gives up first and
    // hands the field back to the password.
    Timer {
        id: keyTouchTimer
        interval: 10000
        running: shim.keyState === "verifying"
        onTriggered: {
            console.warn("[key] no touch within", interval, "ms; back to the password");
            shim.keyTyped = false;
            shim.keyPasswordMode = true;
            pamKey.abort();
            shim.keyState = "off";
            shim.sddm.keyTimedOut();
        }
    }

    // A wrong PIN shakes the field like a wrong password and hands it to the
    // password. A touch-only wait that ran its course re-arms; one that died at
    // once had no key to talk to, so it waits for the next plug-in instead.
    function parkKey() {
        var typed = shim.keyTyped;
        var waited = shim.keyState === "touch" && Date.now() - shim.keyArmTs > 1500;
        shim.keyTyped = false;
        shim.keyState = "off";
        if (typed) {
            shim.keyPasswordMode = true;
            shim.sddm.loginFailed();
        } else if (waited) {
            keyRearmTimer.restart();
        }
    }

    Timer {
        id: keyRearmTimer
        interval: 1000
        onTriggered: shim.armKey()
    }

    // The CLI validates ownership, mode, type and exact contents at every arm.
    // Turning the key on or off therefore applies to the next lock without a
    // shell restart, while an altered or unsafe file fails closed.
    Process {
        id: keyProbeProc
        command: ["ryoku", "security-key", "check-lock"]
        stderr: StdioCollector {}
        onExited: (code) => {
            shim.keyEnabled = code === 0;
            if (!shim.keyEnabled || !shim.armWhenReady || !shim.loginSessionActive || shim.unlocked || pamKey.active)
                return;
            pamKey.user = Quickshell.env("USER") || "traveler";
            shim.keyArmTs = Date.now();
            if (!pamKey.start())
                console.warn("[key] pamKey.start() failed: config=", pamKey.config,
                    "dir=", pamKey.configDirectory, "user=", pamKey.user);
        }
    }

    // A key plugged in while locked arms the conversation, so its PIN prompt
    // appears without a keypress. udev reports the node after its ACL is set.
    Process {
        id: keyHotplugProc
        running: shim.keyEnabled && shim.armWhenReady && shim.loginSessionActive
        command: ["udevadm", "monitor", "--udev", "--subsystem-match=hidraw"]
        stdout: SplitParser {
            onRead: (line) => {
                if (line.indexOf(" add ") !== -1)
                    keyHotplugDelay.restart();
            }
        }
    }

    Timer {
        id: keyHotplugDelay
        interval: 500
        onTriggered: shim.armKey()
    }

    function armKey() {
        if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked || shim.keyPasswordMode || pamKey.active || keyProbeProc.running)
            return;
        keyProbeProc.running = true;
    }

    // A key that reached PAM and failed is a wrong password: shake the field
    // (the sensor conversation is untouched and keeps scanning), then
    // re-prompt right away so the retry answers instantly. A conversation that
    // ended before any key reached it is the stack failing on its own, such as
    // a module that will not load or a service that denies outright. Starting
    // it again at once forks a PAM child per event-loop turn and shakes the
    // field with nothing typed, so it re-arms on a doubling delay instead.
    function notePwFailure() {
        var typed = shim.fpTyped;
        shim.fpTyped = false;
        if (typed || pamPw.pendingPassword !== "")
            shim.sddm.loginFailed();
        if (typed) {
            if (shim.armWhenReady)
                shim.startPw();
            return;
        }
        pamPw.pendingPassword = "";
        if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked)
            return;
        console.warn("[pw] password conversation ended before any prompt; retrying in", shim.pwBackoffMs, "ms");
        pwRetryTimer.restart();
    }

    function requestAuthRetry() {
        return authRetryController.request();
    }

    function restartPasswordForAuthRetry() {
        if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked ||
                pamPw.active || pwRetryTimer.running)
            return false;
        shim.startPw();
        return pamPw.active;
    }

    Timer {
        id: pwRetryTimer
        interval: shim.pwBackoffMs
        onTriggered: {
            shim.pwBackoffMs = Math.min(30000, shim.pwBackoffMs * 2);
            shim.startPw();
        }
    }

    // A genuine misread (three touches) is re-armed after a short settle; a
    // scan that dies almost instantly is fprintd refusing the Claim, so it is
    // counted and, after three, the sensor is parked as "unavailable" with an
    // exponential re-probe. While this session owns the foreground, the
    // independent password conversation remains available.
    function noteFpFailure() {
        if (!shim.armWhenReady || shim.unlocked || shim.fpCancelled || shim.fpAsleep)
            return;
        var instant = shim.fpArmTs > 0 && (Date.now() - shim.fpArmTs) < shim.fpInstantFailMs;
        if (instant && shim.fpWakeTs > 0 && (Date.now() - shim.fpWakeTs) < shim.fpWakeGraceMs) {
            // the sensor is still waking: retry without a red scan or a count
            rearmTimer.restart();
            return;
        }
        if (!instant) {
            shim.fpFastFails = 0;
            shim.fingerprintState = "fail";
            rearmTimer.restart();
            return;
        }
        shim.fpFastFails++;
        if (shim.fpFastFails < 3) {
            // A couple of instant refusals can be a device still settling after
            // resume; give it the normal 1s before concluding it is held.
            shim.fingerprintState = "fail";
            rearmTimer.restart();
            return;
        }
        shim.fpUnavailable = true;
        shim.fingerprintState = "unavailable";
        console.warn("[fp] sensor claim held; parking fingerprint, backing off", shim.fpBackoffMs, "ms");
        fpProbeTimer.restart();
    }

    // settle before rescanning so the old verifier releases the claim.
    Timer {
        id: rearmTimer
        interval: 1000
        onTriggered: {
            if (!shim.armWhenReady || !shim.loginSessionActive || pamFp.active)
                return;
            shim.startPw();
            if (shim.fingerprintReady)
                shim.armFingerprint();
        }
    }

    // While the sensor is parked, re-probe on a doubling backoff (5s → 10s →
    // 20s, capped at 60s) so a device that recovers on its own comes back
    // without a per-second D-Bus/journal storm.
    Timer {
        id: fpProbeTimer
        interval: shim.fpBackoffMs
        onTriggered: {
            if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked || pamFp.active)
                return;
            shim.fpBackoffMs = Math.min(60000, shim.fpBackoffMs * 2);
            // One instant failure re-parks (threshold is 3); a real touch resets
            // the count in noteFpFailure, so a recovered device is not punished.
            shim.fpFastFails = 2;
            shim.fingerprintState = "idle";
            if (shim.fingerprintReady)
                shim.armFingerprint();
        }
    }

    // ── fingerprint control functions ───────────────────────────────────────

    // Clear any orphaned verifier first (armPrepProc), then arm on its exit.
    function armFingerprint() {
        if (shim.fpAsleep || !shim.fingerprintReady || !shim.loginSessionActive || pamFp.active || shim.armPending)
            return;
        shim.armPending = true;
        armPrepProc.running = true;
    }

    function armFingerprintNow() {
        if (shim.fpAsleep || !shim.fingerprintReady || !shim.loginSessionActive || pamFp.active)
            return;
        pamFp.user = Quickshell.env("USER") || "traveler";
        shim.fingerprintUnlock = false;
        shim.fingerprintState = "scanning";
        shim.fpArmTs = Date.now();
        // start() returns false when the config dir/file or user cannot be
        // resolved; surface that instead of failing silently.
        var started = pamFp.start();
        if (!started)
            console.warn("[fp] pamFp.start() failed: config=", pamFp.config,
                "dir=", pamFp.configDirectory, "user=", pamFp.user);
        shim.startPw();
    }

    // A store lockscreen's lock.cancelFingerprint(): stop scanning and keep the
    // sensor parked until resetAuth (a relock or a new lock), password intact.
    function cancelFingerprint() {
        shim.fpCancelled = true;
        shim.armPending = false;
        fpProbeTimer.stop();
        pamFp.abort();
        if (shim.fingerprintState !== "idle")
            shim.fingerprintState = "idle";
    }

    // resetAuth: aborts any active PAM conversation and resets state.
    // Called when the lock surface is unlocked.
    function resetAuth() {
        shim.unlocked = false;
        shim.fingerprintUnlock = false;
        shim.fpTyped = false;
        shim.fpFastFails = 0;
        shim.fpUnavailable = false;
        shim.fpBackoffMs = 5000;
        shim.fpArmTs = 0;
        shim.fpCancelled = false;
        shim.pwBackoffMs = 1000;
        fpProbeTimer.stop();
        rearmTimer.stop();
        pwRetryTimer.stop();
        authRetryController.cancel();
        keyHotplugDelay.stop();
        keyRearmTimer.stop();
        shim.keyTyped = false;
        shim.keyPasswordMode = false;
        pamFp.abort();
        pamPw.abort();
        pamKey.abort();
        shim.keyState = "off";
        if (shim.fingerprintState !== "idle")
            shim.fingerprintState = "idle";
    }

    function maybeArm() {
        if (!shim.armWhenReady || !shim.loginSessionActive)
            return;
        shim.startPw();
        if (shim.fingerprintReady && !pamFp.active)
            shim.armFingerprint();
        shim.armKey();
    }

    // Once the secure proof is published and this login1 session owns the
    // foreground, keep the password conversation alive so a typed key is
    // answered instantly. Idempotent: safe from every probe and re-arm, and
    // a pending backoff holds them off until it fires.
    function startPw() {
        if (!shim.armWhenReady || !shim.loginSessionActive || shim.unlocked || pamPw.active || pwRetryTimer.running)
            return;
        shim.fpTyped = false;
        pamPw.user = Quickshell.env("USER") || "traveler";
        var started = pamPw.start();
        if (!started)
            console.warn("[fp] pamPw.start() failed: config=", pamPw.config,
                "dir=", pamPw.configDirectory, "user=", pamPw.user);
    }

    // ── initialization ──────────────────────────────────────────────────────
    onThemePathChanged: loadConfig(themePath)
    Component.onCompleted: {
        sessionEnumerator.running = true;
        hostnameProc.running = true;
        fpToggleProc.running = true;
        fpListProc.running = true;
    }
}
