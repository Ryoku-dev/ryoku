import QtQuick
import Quickshell
import "components/phone"

ShellRoot {
    id: probe
    property int step: 0

    MobileStore {
        id: store
        shown: true
    }

    Timer {
        interval: 80
        repeat: true
        running: true
        onTriggered: {
            if (store.error) {
                console.error("MOBILE-LINK-FAILED", store.error);
                Qt.quit();
                return;
            }
            if (store.busy || !store.ready)
                return;
            switch (probe.step) {
            case 0:
                if (store.running || store.link)
                    return;
                store.activate(true);
                break;
            case 1:
                if (!store.running || !store.state.clipboard)
                    return;
                store.command(["allow", "clipboard", "off"]);
                break;
            case 2:
                if (store.state.clipboard)
                    return;
                store.pair();
                break;
            case 3:
                if (!store.link || store.seconds <= 0)
                    return;
                store.shown = false;
                break;
            case 4:
                if (store.link)
                    return;
                store.shown = true;
                break;
            case 5:
                if (store.state.pairing)
                    return;
                store.activate(false);
                break;
            case 6:
                if (!store.running) {
                    console.log("MOBILE-LINK-PASS");
                    Qt.quit();
                }
                return;
            }
            ++probe.step;
        }
    }
}
