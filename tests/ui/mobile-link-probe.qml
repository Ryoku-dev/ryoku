import QtQuick
import QtTest
import Quickshell
import "components/phone"

ShellRoot {
    id: probe
    property int step: 0

    MobileStore {
        id: store
        shown: true
    }

    FloatingWindow {
        id: window
        visible: probe.step === 12
        implicitWidth: 420
        implicitHeight: 760

        Loader {
            id: panel
            width: parent.width
            active: window.visible
            sourceComponent: MobileLink { hub: ({ overlayItem: panel }) }
        }

        TestCase {
            name: "LockedPhoneSettings"
            when: window.visible
            property string phase: "load"

            function cleanup() {
                if (qtest_results.failed) {
                    console.error("MOBILE-LINK-FAILED", phase);
                    Qt.quit();
                }
            }

            function row(id) {
                return panel.item?.children.find(child => child.allowed !== undefined && child.modelData?.id === id);
            }

            function toggle(id) {
                return row(id)?.control[0];
            }

            function showsError(item) {
                return item.visible && (item.text === "Unlock the desktop first" || item.children.some(showsError));
            }

            function test_switchReadback() {
                tryVerify(() => toggle("phone-a")?.enabled === true);
                const first = toggle("phone-a");
                phase = "accessible name and row bounds";
                compare(first.Accessible.name, row("phone-a").title);
                verify(first.mapToItem(panel, first.width, 0).x <= panel.width);
                verify(!first.checked && !toggle("phone-b").checked);
                phase = "mouse enable";
                mouseClick(first);
                tryVerify(() => toggle("phone-a")?.checked === true);

                phase = "reopen and verify both phones";
                panel.active = false;
                panel.active = true;
                tryVerify(() => toggle("phone-a")?.checked === true);
                verify(!toggle("phone-b").checked);
                phase = "keyboard disable";
                toggle("phone-a").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Space);
                tryVerify(() => toggle("phone-a")?.checked === false && toggle("phone-a")?.enabled === true);

                phase = "rejected enable";
                mouseClick(toggle("phone-b"));
                tryVerify(() => showsError(panel.item));
                verify(!toggle("phone-a").checked && !toggle("phone-b").checked);

                phase = "stop sharing";
                store.activate(false);
                tryVerify(() => !store.running);
                console.log("MOBILE-LINK-PASS");
            }
        }
    }

    Timer {
        interval: 80
        repeat: true
        running: probe.step < 12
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
                if (store.devices.length !== 2 || store.devices[0].lockedControls)
                    return;
                store.setLockedControls(store.devices[0].id, true);
                break;
            case 10:
                if (!store.devices[0].lockedControls || store.devices[1].lockedControls)
                    return;
                store.setLockedControls(store.devices[0].id, false);
                break;
            case 11:
                if (store.devices[0].lockedControls)
                    return;
                break;
            }
            ++probe.step;
        }
    }
}
