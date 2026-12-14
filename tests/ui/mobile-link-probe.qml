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
                if (!store.running || !store.state.clipboard || !store.state.preview || store.canPair)
                    return;
                store.command(["allow", "preview", "off"]);
                break;
            case 2:
                if (store.state.preview)
                    return;
                store.command(["allow", "clipboard", "off"]);
                break;
            case 3:
                if (store.state.clipboard || !store.canPair || store.network.kind !== "lan")
                    return;
                store.pair();
                break;
            case 4:
                if (store.link !== "192.168.1.22" || store.seconds <= 0 || !store.state.pairing)
                    return;
                store.shown = false;
                break;
            case 5:
                if (store.link)
                    return;
                store.shown = true;
                break;
            case 6:
                if (store.state.pairing || !store.canPair)
                    return;
                store.selectedHost = store.networks.find(n => n.kind === "tailscale").host;
                store.pair();
                break;
            case 7:
                if (store.networks.length !== 1 || !store.canPair || store.network.kind !== "lan" || !store.note)
                    return;
                store.pair();
                break;
            case 8:
                if (!store.link || store.seconds <= 0)
                    return;
                store.expires = Date.now() / 1000 - 1;
                break;
            case 9:
                if (store.link || store.seconds !== 0 || !store.note)
                    return;
                store.activate(false);
                break;
            case 10:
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
