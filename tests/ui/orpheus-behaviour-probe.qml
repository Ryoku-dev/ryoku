import QtQuick
import QtTest
import Quickshell
import Lithic
import shell.services as Services
import "subshells/orpheus/qml/cards" as C
import "subshells/orpheus/qml/cards/controls" as SC
import "subshells/orpheus/qml/components" as B
import "subshells/orpheus/qml/kit" as K
import "subshells/orpheus/qml/launcher" as L
import "subshells/orpheus/qml/modules" as M
import "subshells/orpheus/qml/settings" as S
import "modules/launcher/shared/Singletons" as LS

// Small behaviours of the Orpheus bar that broke without any error: a button a
// list row covered, Escape closing the card under a text field, Enter running
// a result of the previous search, a launcher left without its providers, and
// empty slots for workspaces that live on another screen, and a launcher row
// that gave no answer to a press in Material, and a card that slid in from the
// last card's drop instead of opening under the one clicked, and a launcher
// row whose icon stayed hidden after its app was launched.
ShellRoot {
    FloatingWindow {
        id: window
        visible: true
        implicitWidth: 400
        implicitHeight: 640
        color: "black"

        Shortcut {
            id: cancel
            property int hits: 0
            sequences: [StandardKey.Cancel]
            onActivated: ++hits
        }

        Item {
            id: stage
            anchors.fill: parent

            K.ListRow {
                id: row
                property int hits: 0
                width: 380
                title: "Network"
                onClicked: ++hits
                K.Button {
                    id: button
                    property int hits: 0
                    text: "Disconnect"
                    onClicked: ++hits
                }
            }
            K.TextField { id: field; y: 120; width: 200 }
            M.Workspaces {
                id: workspaces
                y: 200
                lane: "left"
                scene: QtObject {
                    property string screenName: ""
                    function toggleOverview() { }
                }
            }
            L.Engine { id: engine }
            B.Body { id: body; prefs: S.Prefs; width: 400; height: 40; visible: false }
            Item {
                width: 32
                height: 32
                x: 360
                y: 560
                Services.TrayImage { anchors.fill: parent; entry: pointerArea.entry }
                Services.TrayPointer {
                    id: pointerArea
                    entry: ({ service: ":1.2/Item", title: "Probe" })
                    host: QtObject {
                        property string last: ""
                        function send(method, args) { last = method + " " + args.service; }
                        function scroll(service, delta, axis) { last = axis + " " + delta; }
                    }
                    onMenuRequested: context => host.last = context ? "context" : "primary"
                }
            }
            C.TrayCard {
                id: trayCard
                scene: QtObject {
                    property real cardMaxHeight: 300
                    function closeCard() { }
                }
            }
            DesignScope {
                lithicDesign: "material"
                y: 240
                width: 380
                height: 48
                L.TrackRow { id: materialTrack; key: "m"; index: 0; width: 380; row: ({ title: "Files" }) }
            }
            DesignScope {
                lithicDesign: "lithic"
                y: 300
                width: 380
                height: 48
                L.TrackRow { id: lithicTrack; key: "l"; index: 0; width: 380; row: ({ title: "Files" }) }
            }
            SC.SoundPage {
                id: soundPage
                y: 360
                width: 300
                scene: QtObject {}
                card: fakeCard
            }
            QtObject {
                id: fakeCard
                property bool scrollable: true
            }
            QtObject {
                id: fakeAudio
                property real volume: 0.5
                property bool muted: false
            }
        }

        QtObject {
            id: slotScene
            function toggleCard() { }
            function hoverCard() { }
        }
        Component {
            id: notificationSlot
            B.Slot {
                scene: slotScene
                lane: "right"
                moduleId: "notifications"
                file: "Notifications.qml"
            }
        }

        component Fake: QtObject {
            property string providerId: "probe"
            property string prefix: "~"
            property bool defaultProvider: false
            property var rows: []
            function query(text, prefix) { return rows; }
        }
        Fake { id: first }
        Fake { id: second }

        TestCase {
            id: tests
            name: "OrpheusBehaviour"
            // windowShown is set only by qmltestrunner
            when: ready
            property bool ready: false
            property Timer settle: Timer {
                running: true
                interval: 500
                onTriggered: tests.ready = true
            }

            function test_rowButton() {
                mouseClick(button);
                compare(button.hits, 1);
                compare(row.hits, 0);
                mouseClick(row, 20, 20);
                compare(row.hits, 1);
            }

            function test_escapeStaysInField() {
                mouseClick(field);
                keyClick(Qt.Key_Escape);
                compare(cancel.hits, 0);
                keyClick(Qt.Key_Escape);
                compare(cancel.hits, 1);
            }

            function test_providerFallback() {
                LS.Dispatcher.register(first);
                LS.Dispatcher.register(second);
                LS.Dispatcher.unregister(second);
                verify(LS.Dispatcher.registry["probe"] === first);
                compare(LS.Dispatcher.prefixes["~"], "probe");
                LS.Dispatcher.unregister(first);
                verify(LS.Dispatcher.registry["probe"] === undefined);
            }

            function test_staleRows() {
                LS.Dispatcher.register(first);
                first.rows = [{ id: "old", title: "old", actions: [] }];
                engine.active = true;
                engine.query = "~a";
                verify(engine.current());
                compare(engine.resultCount, 1);

                first.rows = [];
                LS.Dispatcher.setBusy("probe", true);
                engine.query = "~ab";
                verify(!engine.current());
                compare(engine.resultCount, 1);

                first.rows = [{ id: "new", title: "new", actions: [] }];
                LS.Dispatcher.setBusy("probe", false);
                verify(engine.current());
                compare(engine.selectedRow.id, "new");
                engine.active = false;
                LS.Dispatcher.unregister(first);
            }

            function test_workspaceOnAnotherScreen() {
                const used = label => ({ label: label, occupied: true });
                const labels = workspaces.padded([used("1"), used("4")], { "2": true, "5": true })
                    .map(slot => slot.label).join(" ");
                compare(labels, S.Prefs.workspaceSpare ? "1 3 4 6" : "1 3 4");
            }

            function ripple(item) {
                if (item._grown !== undefined)
                    return item;
                for (let i = 0; i < item.children.length; i++) {
                    const found = ripple(item.children[i]);
                    if (found)
                        return found;
                }
                return null;
            }

            // Material answers a press on a launcher row with its ripple; Lithic does not ripple
            function test_launcherRowRipples() {
                verify(!ripple(materialTrack));
                mousePress(materialTrack, 60, 20);
                tryVerify(() => ripple(materialTrack) !== null, 1000);
                mouseRelease(materialTrack, 60, 20);
                mousePress(lithicTrack, 60, 20);
                wait(50);
                verify(lithicTrack.children[lithicTrack.children.length - 1].pressed);
                verify(!ripple(lithicTrack));
                mouseRelease(lithicTrack, 60, 20);
            }

            // The icon of a row that ran fades out while the launcher closes. The
            // list keeps the row, so the next open has to bring the icon back.
            function test_ranRowShowsItsIconAgain() {
                if (!K.Look.microMotion || K.Style.still)
                    skip("reduced motion has no icon pinch");
                lithicTrack.live = true;
                lithicTrack.pinchNow();
                tryCompare(lithicTrack, "pinch", 1);
                lithicTrack.live = false;
                compare(lithicTrack.pinch, 1);
                lithicTrack.live = true;
                compare(lithicTrack.pinch, 0);
                lithicTrack.live = false;
            }

            // A card opening from closed starts under its own drop; an open card
            // still slides across to the next one.
            function test_cardOpensUnderItsDrop() {
                if (K.Style.still)
                    skip("motion is reduced, so no card slides at all");
                body.originW = 40;
                body.originX = 300;
                body.cardKey = "wifi";
                tryCompare(body, "cardAnchor", 320, 2000);
                body.cardKey = "";
                tryVerify(() => body.cardProgress <= 0.001, 2000);
                body.originX = 20;
                body.cardKey = "sound";
                compare(body.cardAnchor, 40);
                tryVerify(() => body.cardProgress >= 0.999, 2000);
                body.originX = 200;
                verify(body.cardAnchor < 200);
                tryCompare(body, "cardAnchor", 220, 2000);
                body.cardKey = "";
            }

            function test_newerWriteReplacesOlder() {
                S.Prefs._send("orpheus.probe", 1, "probe");
                S.Prefs._send("orpheus.probe", 2, "probe");
                const held = Object.values(S.Prefs._inflight).filter(entry => entry.key === "probe");
                compare(held.length, 1);
                compare(held[0].value, 2);
            }

            function test_logoCanOpenQuickSettings() {
                compare(S.Prefs.clean("logoAction", "quicksettings"), "quicksettings");
                compare(S.Prefs.clean("actions", ["quicksettings"]).join(), "quicksettings");
            }

            function test_trayPointer() {
                const host = pointerArea.host;
                mouseClick(pointerArea, 10, 10, Qt.LeftButton);
                compare(host.last, "tray.activate :1.2/Item");
                mouseClick(pointerArea, 10, 10, Qt.RightButton);
                compare(host.last, "tray.contextMenu :1.2/Item");
                mouseClick(pointerArea, 10, 10, Qt.MiddleButton);
                compare(host.last, "tray.secondaryActivate :1.2/Item");
                mouseWheel(pointerArea, 10, 10, 120, 0, Qt.NoButton);
                compare(host.last, "horizontal 120");
                mouseWheel(pointerArea, 10, 10, 0, -120, Qt.NoButton);
                compare(host.last, "vertical -120");
                pointerArea.entry = { service: ":1.2/Item", itemIsMenu: true, menu: { id: 0 } };
                mouseClick(pointerArea, 10, 10, Qt.LeftButton);
                compare(host.last, "primary");
                mouseClick(pointerArea, 10, 10, Qt.RightButton);
                compare(host.last, "context");
            }

            function test_trayPinsKeepEveryChosenApp() {
                const pins = [];
                for (let i = 0; i < 25; ++i)
                    pins.push("app-" + i);
                compare(S.Prefs.clean("trayPinned", pins).length, 25);
            }

            // The collapsed tray is opt-in: an update keeps the inline icons, and
            // pinning from the card never switches the collapse on by itself.
            function test_trayStaysInlineByDefault() {
                compare(S.Prefs.defaults().trayCollapse, false);
                compare(S.Prefs.clean("trayCollapse", undefined), false);
                compare(S.Prefs.trayCollapse, false);
                trayCard.togglePinned({ id: "nm-applet", service: ":1.7/StatusNotifierItem" });
                compare(S.Prefs.trayPinned.indexOf("nm-applet") >= 0, true);
                verify(!Object.prototype.hasOwnProperty.call(S.Prefs._pending, "trayCollapse"));
                compare(S.Prefs.trayCollapse, false);
            }

            function descendants(item) {
                const found = [item];
                for (let i = 0; i < item.children.length; ++i)
                    found.push(...descendants(item.children[i]));
                return found;
            }

            // Each volume row keeps one clickable speaker/mic icon on the left,
            // toggling mute, and the slider fills the rest without clipping.
            function test_soundRowsConsolidateMute() {
                const controls = descendants(soundPage).filter(item =>
                    item.iconOn !== undefined && item.audio !== undefined);
                compare(controls.length, 2);
                for (const control of controls) {
                    const kids = control.children;
                    const buttons = kids.filter(child => child.toggled !== undefined);
                    const sliders = kids.filter(child => child.valueText !== undefined);
                    compare(buttons.length, 1);
                    compare(sliders.length, 1);
                    const icon = buttons[0];
                    const slider = sliders[0];
                    compare(icon.x, 0);
                    verify(icon.x + icon.width <= slider.x);
                    compare(slider.icon, "");
                    verify(Math.abs(icon.width + control.spacing + slider.width - control.width) < 0.01);
                    compare(control.parent.width, soundPage.width - K.Style.s3);
                    verify(control.width <= control.parent.width + 0.01);
                    verify(control.implicitWidth <= control.width + 0.01);
                    verify(slider.x + slider.width <= control.width + 0.01);
                }
                const control = controls[0];
                compare(control.parent.width, soundPage.width - K.Style.s3);
                fakeCard.scrollable = false;
                tryCompare(control.parent, "width", soundPage.width);
                fakeCard.scrollable = true;
                tryCompare(control.parent, "width", soundPage.width - K.Style.s3);
                const icon = control.children.find(child => child.toggled !== undefined);
                control.audio = fakeAudio;
                fakeAudio.muted = false;
                compare(icon.icon, "volume_up");
                compare(icon.toggled, false);
                mouseClick(icon);
                compare(fakeAudio.muted, true);
                compare(icon.icon, "volume_off");
                compare(icon.toggled, true);
                mouseClick(icon);
                compare(fakeAudio.muted, false);
            }

            function test_notificationWidthFollowsLoadedCount() {
                const saved = Services.Notifs.kept;
                Services.Notifs.kept = Array.from({ length: 42 }, (_, i) => ({ id: -(9000 + i) }));
                const slot = notificationSlot.createObject(stage);
                tryCompare(slot, "ready", true, 2000);
                compare(slot.naturalWidth, slot.moduleItem.implicitWidth);
                verify(slot.naturalWidth > K.Style.barIcon + 2 * K.Style.hitPad);
                tryVerify(() => Math.abs(slot.width - slot.moduleItem.implicitWidth) <= 0.5, 2000);
                slot.destroy();
                Services.Notifs.kept = saved;
            }

            function cleanup() {
                if (qtest_results.failed)
                    console.log("failed: " + qtest_results.functionName);
            }

            function cleanupTestCase() {
                console.log(qtest_results.failCount === 0 ? "ORPHEUS-BEHAVIOUR-PROBE-PASS"
                    : "ORPHEUS-BEHAVIOUR-PROBE-FAIL");
            }
        }
    }
}
