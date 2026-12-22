import QtQuick
import Quickshell
import Ryoku.Ui.Singletons
import shell.services
import "subshells/kairos/qml/kit" as Kit

// What AgentHold and a password field tell the daemon, as the Bus stand-in heard it.
ShellRoot {
    id: root
    property int phase: 0

    function check(want: string): void {
        const got = JSON.stringify(Bus.heard);
        if (got !== want) {
            console.log("AGENT-HOLD-PROBE-FAIL phase " + root.phase + ": heard " + got + ", not " + want);
            Qt.quit();
        }
        Bus.heard = [];
    }

    AgentHold { id: hold; name: "launcher" }
    FloatingWindow {
        visible: true
        Kit.TextField { id: field; password: true }
    }
    Timer {
        interval: 200
        repeat: true
        running: true
        onTriggered: {
            root.phase++;
            if (root.phase === 1) {
                root.check('[{"on":false,"name":"launcher"}]');
                hold.held = true;
            } else if (root.phase === 2) {
                root.check('[{"on":true,"name":"launcher"}]');
                Bus.connected = false;
                Bus.connected = true;
            } else if (root.phase === 3) {
                root.check('[{"on":true,"name":"launcher"}]');
                hold.held = false;
            } else if (root.phase === 4) {
                root.check('[{"on":false,"name":"launcher"}]');
                field.field.forceActiveFocus();
            } else {
                root.check('[{"on":true}]');
                console.log("AGENT-HOLD-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
