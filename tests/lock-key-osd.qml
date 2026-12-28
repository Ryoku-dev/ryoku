import QtQuick
import Quickshell
import Quickshell.Io
import shell.services

ShellRoot {
    id: probe
    readonly property string mode: Quickshell.env("LOCK_TEST_MODE")
    property var notices: []
    property int step: 0
    readonly property var fallback: [
        ["printf '1\n' > board/caps/brightness; printf '1\n' > headset/caps/brightness", "", ["caps-lock:Caps Lock On"]],
        ["printf '0\n' > board/caps/brightness", "", []],
        ["printf '0\n' > headset/caps/brightness", "", ["caps-lock:Caps Lock Off"]],
        ["printf '0\n' > board/num/brightness", "", []],
        ["printf '0\n' > headset/num/brightness", "", ["num-lock:Num Lock Off"]],
        ["printf '1\n' > board/num/brightness", "", ["num-lock:Num Lock On"]],
        ["printf '1\n' > board/scroll/brightness", "", ["scroll-lock:Scroll Lock On"]],
        ["printf '0\n' > board/scroll/brightness", "", ["scroll-lock:Scroll Lock Off"]],
        ["printf '1\n' > board/fn/brightness", "", ["fn-lock:Fn Lock On"]],
        ["printf '1\n' > board/win/brightness", "", ["win-lock:Win Lock On"]],
        ["printf '1\n' > board/caps/brightness", "", ["caps-lock:Caps Lock On"]],
        ["mkdir hotplug; printf '1\n' > hotplug/brightness; ln -s ../hotplug leds/input10::capslock; sleep 0.4; printf '0\n' > board/caps/brightness", "", [], 800],
        ["printf '0\n' > hotplug/brightness", "", ["caps-lock:Caps Lock Off"]],
        ["mkdir replacement; printf '1\n' > replacement/brightness; ln -sfn ../replacement leds/input10::capslock; rm hotplug/brightness", "", [], 3500],
        ["mkdir unlit; printf '0\n' > unlit/brightness; printf '0\n' > replacement/brightness; ln -s ../unlit leds/input11::capslock", "", [], 800],
        ["printf '1\n' > replacement/brightness", "", ["caps-lock:Caps Lock On"]],
        ["printf '0\n' > replacement/brightness", "", ["caps-lock:Caps Lock Off"]],
    ]
    readonly property var nativeSteps: [
        ["printf '1\n' > board/scroll/brightness", "scroll", ["scroll-lock:Scroll Lock On"], 1200],
        ["printf '1\n' > board/caps/brightness; printf '0\n' > board/scroll/brightness", "", [], 1200],
        ["printf '%s\n' '{\"keyboards\":[{\"name\":\"headset\",\"main\":true,\"capsLock\":false,\"numLock\":true},{\"name\":\"board\",\"capsLock\":true,\"numLock\":false}]}' > boards.json", "caps", ["caps-lock:Caps Lock On"]],
        [":", "num", ["num-lock:Num Lock Off"]],
        [":", "scroll", ["scroll-lock:Scroll Lock Off"]],
    ]
    readonly property var recoverSteps: [
        ["printf '1\n' > board/caps/brightness", "", ["caps-lock:Caps Lock On"]],
        ["printf '%s\n' '{\"keyboards\":[{\"name\":\"board\",\"capsLock\":true}]}' > boards.json", "caps", []],
        ["printf '%s\n' '{\"keyboards\":[{\"name\":\"board\",\"capsLock\":false}]}' > boards.json", "caps", ["caps-lock:Caps Lock Off"]],
    ]
    readonly property var steps: mode === "native" ? nativeSteps : mode === "recover" ? recoverSteps : fallback

    Component.onCompleted: {
        // Force the singleton to start, just as ShellBody's warmup does.
        LockKeys.request("");
    }
    Connections {
        target: OsdFeed
        function onLockRequested() {
            probe.notices.push(OsdFeed.lockIcon + ":" + OsdFeed.lockText);
        }
    }
    Process {
        id: fixture
        workingDirectory: Quickshell.env("LOCK_TEST_DIR")
        onExited: code => {
            if (code !== 0) {
                console.error("FAIL: could not update lock-key fixture");
                Qt.quit();
                return;
            }
            const key = probe.steps[probe.step - 1][1];
            if (key !== "")
                LockKeys.request(key);
            check.restart();
        }
    }
    Timer {
        id: check
        running: true
        interval: probe.step === 0 ? (probe.mode === "native" ? 250 : 1000)
            : (probe.steps[probe.step - 1][3] ?? 500)
        onTriggered: {
            const expected = probe.step === 0 ? [] : probe.steps[probe.step - 1][2];
            if (JSON.stringify(probe.notices) !== JSON.stringify(expected)) {
                console.error("FAIL: " + probe.mode + " step " + probe.step + " wanted "
                    + JSON.stringify(expected) + ", got " + JSON.stringify(probe.notices));
                Qt.quit();
            } else if (probe.step === probe.steps.length) {
                console.log("PASS: " + probe.mode + " lock-key OSD");
                Qt.quit();
            } else {
                probe.notices = [];
                fixture.command = ["sh", "-ec", probe.steps[probe.step++][0]];
                fixture.running = true;
            }
        }
    }
}
