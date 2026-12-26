import QtQuick
import QtQuick.Window

Item {
    id: host
    width: Screen.width
    height: Screen.height

    FontLoader { source: Qt.resolvedUrl("fonts/OpenRunde-Regular.otf") }
    FontLoader { source: Qt.resolvedUrl("fonts/OpenRunde-Semibold.otf") }

    readonly property bool clock24h: {
        const value = typeof config !== "undefined" ? config.clock24h : undefined
        if (value === undefined || value === null || String(value).length === 0)
            return true
        return value === true || String(value).toLowerCase() === "true"
    }

    readonly property string configuredWallpaper: {
        const value = typeof config !== "undefined" ? config.wallpaper : undefined
        return value ? String(value) : "/var/cache/maclock-wallpaper/current"
    }

    QtObject {
        id: lockState

        property var now: new Date()
        property string wallpaper: host.configuredWallpaper
        property string userName: (typeof userModel !== "undefined" && userModel.lastUser) ? userModel.lastUser : "savi"
        property string avatar: ""
        property string pass: ""
        property bool busy: false
        property int fails: 0
        property string message: ""
        property bool engaged: false
        property bool unlocking: false
        property bool use24h: host.clock24h

        function poke() {
            engaged = true
            idleTimer.restart()
        }

        function submit() {
            if (busy || unlocking || pass.length === 0)
                return
            busy = true
            message = ""
            const idx = (typeof sessionModel !== "undefined" && sessionModel.lastIndex >= 0) ? sessionModel.lastIndex : 0
            sddm.login(userName, pass, idx)
        }

        function fail(msg) {
            busy = false
            pass = ""
            message = msg
            fails++
            msgTimer.restart()
        }

        function unlock() {
            busy = false
            unlocking = true
        }

        function reboot() {
            if (typeof sddm !== "undefined")
                sddm.reboot()
        }

        function powerOff() {
            if (typeof sddm !== "undefined")
                sddm.powerOff()
        }
    }

    Connections {
        target: typeof sddm !== "undefined" ? sddm : null
        ignoreUnknownSignals: true
        function onLoginFailed() {
            lockState.fail("Incorrect password")
        }
        function onLoginSucceeded() {
            lockState.unlock()
        }
    }

    Timer {
        interval: 1000
        running: host.visible
        repeat: true
        triggeredOnStart: true
        onTriggered: lockState.now = new Date()
    }
    Timer {
        id: idleTimer
        interval: 9000
        onTriggered: if (lockState.pass.length === 0 && !lockState.busy) lockState.engaged = false
    }
    Timer {
        id: msgTimer
        interval: 3500
        onTriggered: lockState.message = ""
    }

    LockScreen {
        id: macLock
        anchors.fill: parent
        st: lockState
        isPrimary: true
        focus: true
    }

    HoverHandler {
        cursorShape: Qt.ArrowCursor
    }
}
